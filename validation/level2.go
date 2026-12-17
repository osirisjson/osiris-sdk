// OSIRIS JSON SDK - Level 2 semantic validation.
//
// OSIRIS JSON validation Level 2 checks relationships within one
// document. It runs only after Level 1 found no errors, so every
// resource, connection and group is an object with a string "id" and
// "type", and members and children are arrays of strings. The code
// still type-checks each value and skips anything unexpected rather
// than panic.
//
// Rules run in this order, each in document order:
//
//  1. ID uniqueness per scope: resources (V-ID-001), connections
//     (V-ID-002) and groups (V-ID-003). The second and later
//     occurrences are reported, each related to the first. The three
//     scopes are separate namespaces, so one string may name a
//     resource, a connection and a group.
//  2. Connection endpoints: source (V-REF-001) and target (V-REF-002)
//     must name a resource.
//  3. Groups: a group listing its own id in children (V-REF-005),
//     members that name no resource (V-REF-003) and children that name
//     no group (V-REF-004).
//  4. Group hierarchy cycles (V-REF-005), found by an iterative
//     depth-first search with three colors. A group may have several
//     parents; only a path that returns to a group is a cycle. Self
//     references were reported in step 3 and are not reported again.
//  5. Custom type naming (V-TYPE-007): a type with the "osiris."
//     prefix needs at least three segments, osiris.<namespace>.<type>.
//
// When an id occurs more than once, references resolve to its first
// occurrence. Messages never quote ids or types; related locations
// point at the values involved instead.

package validation

import (
	"context"
	"fmt"
	"strings"
)

// level2Codes lists every code Level 2 can emit.
var level2Codes = []string{
	codeDuplicateResource, codeDuplicateConnection, codeDuplicateGroup,
	codeRefSource, codeRefTarget, codeRefMember, codeRefChild, codeGroupCycle,
	codeCustomType,
}

// A scope is one topology array: its JSON Pointer, the objects it
// holds and the index of the first occurrence of each id.
type scope struct {
	pointer string
	items   []map[string]any
	first   map[string]int
}

// newScope collects the topology array called name. An entry that is
// not an object becomes a nil map, which reads as empty, so indices
// stay aligned with the document. The first map is filled by uniqueIDs.
func newScope(topology map[string]any, name string) *scope {
	s := &scope{pointer: "/topology/" + name, first: make(map[string]int)}
	arr, _ := topology[name].([]any)
	for _, v := range arr {
		obj, _ := v.(map[string]any)
		s.items = append(s.items, obj)
	}
	return s
}

// id returns the id of item i, if it is a string.
func (s *scope) id(i int) (string, bool) {
	id, ok := s.items[i]["id"].(string)
	return id, ok
}

// has reports whether v is a string naming an item of the scope.
func (s *scope) has(v any) bool {
	id, ok := v.(string)
	if !ok {
		return false
	}
	_, ok = s.first[id]
	return ok
}

// at returns the JSON Pointer of item i followed by tokens, such as
// at(2, "members", 0) for "/topology/groups/2/members/0". Tokens are
// fixed property names and array indices, so no RFC 6901 escaping is
// needed.
func (s *scope) at(i int, tokens ...any) string {
	p := fmt.Sprintf("%s/%d", s.pointer, i)
	for _, t := range tokens {
		p += fmt.Sprintf("/%v", t)
	}
	return p
}

// level2 runs the Level 2 rules on doc, which passed Level 1.
func (e *Engine) level2(ctx context.Context, doc any) ([]Diagnostic, error) {
	root, _ := doc.(map[string]any)
	topology, _ := root["topology"].(map[string]any)
	resources := newScope(topology, "resources")
	connections := newScope(topology, "connections")
	groups := newScope(topology, "groups")

	// The steps run in rule order, which is the order diagnostics are
	// listed in. Cancellation is checked between steps; each step is
	// linear in the size of the document.
	var diags []Diagnostic
	steps := []func(){
		func() {
			diags = append(diags, e.uniqueIDs(resources, codeDuplicateResource, "resource")...)
			diags = append(diags, e.uniqueIDs(connections, codeDuplicateConnection, "connection")...)
			diags = append(diags, e.uniqueIDs(groups, codeDuplicateGroup, "group")...)
		},
		func() { diags = append(diags, e.connectionRefs(connections, resources)...) },
		func() { diags = append(diags, e.groupRefs(groups, resources)...) },
		func() { diags = append(diags, e.groupCycles(groups)...) },
		func() {
			for _, s := range []*scope{resources, connections, groups} {
				diags = append(diags, e.customTypes(s)...)
			}
		},
	}
	for _, step := range steps {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		step()
	}
	return diags, nil
}

// uniqueIDs reports repeated ids within s and records the first
// occurrence of every id for later reference resolution.
func (e *Engine) uniqueIDs(s *scope, code, kind string) []Diagnostic {
	var diags []Diagnostic
	for i := range s.items {
		id, ok := s.id(i)
		if !ok {
			continue
		}
		first, seen := s.first[id]
		if !seen {
			s.first[id] = i
			continue
		}
		firstPtr := s.at(first, "id")
		d := e.diagnostic(code, s.at(i, "id"), fmt.Sprintf(
			"duplicate %s id; first used at %s", kind, firstPtr))
		d.Related = []Related{{Pointer: firstPtr, Message: "first occurrence"}}
		diags = append(diags, d)
	}
	return diags
}

// connectionRefs reports connection endpoints that name no resource.
func (e *Engine) connectionRefs(connections, resources *scope) []Diagnostic {
	var diags []Diagnostic
	for i, c := range connections.items {
		if !resources.has(c["source"]) {
			diags = append(diags, e.diagnostic(codeRefSource,
				connections.at(i, "source"),
				"connection source does not reference an existing resource id"))
		}
		if !resources.has(c["target"]) {
			diags = append(diags, e.diagnostic(codeRefTarget,
				connections.at(i, "target"),
				"connection target does not reference an existing resource id"))
		}
	}
	return diags
}

// groupRefs reports, per group, a self reference in children and
// members or children that do not resolve.
func (e *Engine) groupRefs(groups, resources *scope) []Diagnostic {
	var diags []Diagnostic
	for i, g := range groups.items {
		children, _ := g["children"].([]any)
		if id, ok := groups.id(i); ok && containsValue(children, id) {
			diags = append(diags, e.diagnostic(codeGroupCycle,
				groups.at(i, "children"),
				"group lists its own id in children"))
		}
		members, _ := g["members"].([]any)
		diags = e.unresolved(diags, members, resources, groups, i, "members",
			codeRefMember, "group member does not reference an existing resource id")
		diags = e.unresolved(diags, children, groups, groups, i, "children",
			codeRefChild, "group child does not reference an existing group id")
	}
	return diags
}

// unresolved appends one diagnostic per entry of refs, the member
// called field of group i, that names nothing in target.
func (e *Engine) unresolved(diags []Diagnostic, refs []any, target, groups *scope,
	i int, field, code, message string) []Diagnostic {
	for j, r := range refs {
		if !target.has(r) {
			diags = append(diags, e.diagnostic(code, groups.at(i, field, j), message))
		}
	}
	return diags
}

// containsValue reports whether list holds v.
func containsValue(list []any, v any) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Group states during the cycle search in groupCycles. The search
// follows children links depth first and marks each group with one
// of three colors. Reaching a grey child means the path has returned
// to one of its own ancestors: a cycle. Reaching a black child is
// not a cycle; that group was already explored through another parent,
// which the OSIRIS JSON specification allows.
//
//	a -> b -> c -> a    c finds a grey: cycle
//	a -> b -> d
//	a -> c -> d         c finds d black: shared child, no cycle
const (
	white = iota // not visited yet; the zero value of the color map
	grey         // on the current search path, descendants pending
	black        // it and all its descendants are fully explored
)

// A dfsFrame is one group on the current search path. The path
// slice replaces recursion, so a deep hierarchy cannot exhaust the
// goroutine stack. index locates the group in the scope and next is
// the position of the next child to visit; when next reaches the
// number of children the group turns black and leaves the path.
type dfsFrame struct {
	index int
	next  int
}

// groupCycles reports group hierarchy cycles. It starts a depth-first
// search from each still white group in document order, so results
// are deterministic. Every child link that reaches a grey group (a
// back edge) closes one cycle and yields one V-REF-005 diagnostic.
// The diagnostic points at the children of the group where the
// cycle starts; its related locations list the ids of the groups on
// the cycle in path order. Each group is entered once and each child
// link is checked once, so the cost is linear in groups plus links.
func (e *Engine) groupCycles(groups *scope) []Diagnostic {
	color := make(map[string]int, len(groups.first))

	var diags []Diagnostic
	for i := range groups.items {
		rootID, ok := groups.id(i)
		if !ok || color[rootID] != white {
			continue
		}
		// Duplicates of rootID were skipped above, so the search
		// always uses the first occurrence, as references do.
		path := []dfsFrame{{index: groups.first[rootID]}}
		color[rootID] = grey
		for len(path) > 0 {
			top := &path[len(path)-1]
			children, _ := groups.items[top.index]["children"].([]any)
			if top.next == len(children) {
				// All children visited: the group is done.
				id, _ := groups.id(top.index)
				color[id] = black
				path = path[:len(path)-1]
				continue
			}
			child, _ := children[top.next].(string)
			top.next++
			parentID, _ := groups.id(top.index)
			first, known := groups.first[child]
			switch {
			case !known || child == parentID:
				// Dangling children are V-REF-004 and self
				// references were reported by groupRefs.
			case color[child] == grey:
				// Back edge: child is an ancestor on the path.
				diags = append(diags, e.cycleDiagnostic(groups, path, first))
			case color[child] == white:
				// Descend, the child becomes the new top.
				color[child] = grey
				path = append(path, dfsFrame{index: first})
			}
			// A black child needs no work: it was explored through
			// another parent and is not on the current path.
		}
	}
	return diags
}

// cycleDiagnostic builds the V-REF-005 diagnostic for the back edge
// from the last group on path to the group at index start. The cycle
// is the part of path from start to its end groups before start are
// ancestors that lead into the cycle but are not part of it.
func (e *Engine) cycleDiagnostic(groups *scope, path []dfsFrame, start int) Diagnostic {
	from := 0
	for k, f := range path {
		if f.index == start {
			from = k
			break
		}
	}
	cycle := path[from:]
	d := e.diagnostic(codeGroupCycle, groups.at(start, "children"), fmt.Sprintf(
		"group hierarchy cycle through %d groups; related locations "+
			"list them in path order", len(cycle)))
	for k, f := range cycle {
		d.Related = append(d.Related, Related{
			Pointer: groups.at(f.index, "id"),
			Message: fmt.Sprintf("cycle group %d of %d", k+1, len(cycle)),
		})
	}
	return d
}

// customTypes reports "osiris." types with fewer than three segments.
func (e *Engine) customTypes(s *scope) []Diagnostic {
	var diags []Diagnostic
	for i, item := range s.items {
		t, _ := item["type"].(string)
		if strings.HasPrefix(t, "osiris.") && strings.Count(t, ".") < 2 {
			diags = append(diags, e.diagnostic(codeCustomType, s.at(i, "type"),
				"custom type uses the osiris. prefix with fewer than three "+
					"segments; use osiris.<namespace>.<type>"))
		}
	}
	return diags
}
