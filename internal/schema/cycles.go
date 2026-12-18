// OSIRIS JSON SDK - compile-time detection of reference cycles that
// make no progress through the instance.
//
// In-place applications ($ref, $dynamicRef, allOf, anyOf, oneOf, not,
// if, then, else) evaluate the same instance value; keywords that
// descend into the instance (properties, additionalProperties, items,
// propertyNames) break a cycle. then and else are not applied without
// if, then is not applied after "if": false and else is not applied
// after "if": true.
//
// The check runs in two passes:
//
//  1. Static: every schema of every registered resource, including
//     unused $defs, over $ref, $dynamicRef with a JSON Pointer
//     fragment and the in-place applicators. These edges do not depend
//     on how the schema was reached.
//  2. Dynamic, only when some $dynamicRef names a $dynamicAnchor: the
//     states (schema, dynamic scope) reachable from the entry, where
//     such a $dynamicRef follows the one anchor evaluation would pick,
//     Draft 2020-12 section 8.2.3.2. Along one evaluation path the
//     scope only grows, so the outermost resource defining an anchor
//     never changes and a revisited state is a real cycle. Anchors that
//     no reachable scope selects never create a cycle.
//
// The scope of a state keeps only the resources that define a
// $dynamicAnchor named by a dynamic reference, in first-entry order;
// other resources and re-entries cannot change which anchor is
// picked. Every cycle passes through a reference; the error names the
// last reference on the cycle, the one that closes it.

package schema

import "sort"

// maxCycleStates bounds the dynamic pass. A schema whose dynamic
// scopes exceed it is rejected as unsupported instead of analyzed.
const maxCycleStates = 1 << 20

// maxScopeResources keeps resource indexes below the surrogate range,
// so each encodes as one valid rune in a scope string.
const maxScopeResources = 0xD800

// edge is an in-place application of to; kw is "$ref" or "$dynamicRef"
// for a reference and "" for an applicator.
type edge struct {
	to *node
	kw string
}

// staticEdges returns the in-place applications of n that do not
// depend on the dynamic scope.
func (n *node) staticEdges() []edge {
	out := make([]edge, 0, 4)
	if n.target != nil {
		out = append(out, edge{n.target, "$ref"})
	}
	if n.dynTarget != nil && n.dynName == "" {
		out = append(out, edge{n.dynTarget, "$dynamicRef"})
	}
	for _, list := range [][]*node{n.allOf, n.anyOf, n.oneOf} {
		for _, sub := range list {
			out = append(out, edge{sub, ""})
		}
	}
	if n.not != nil {
		out = append(out, edge{n.not, ""})
	}
	if n.ifN == nil {
		return out // then and else are ignored without if
	}
	out = append(out, edge{n.ifN, ""})
	if n.thenN != nil && !isBool(n.ifN, false) {
		out = append(out, edge{n.thenN, ""})
	}
	if n.elseN != nil && !isBool(n.ifN, true) {
		out = append(out, edge{n.elseN, ""})
	}
	return out
}

// descending returns the subschemas n applies to values inside the
// instance or to its property names.
func (n *node) descending() []*node {
	out := make([]*node, 0, len(n.propNames)+3)
	for _, name := range n.propNames {
		out = append(out, n.properties[name])
	}
	for _, sub := range []*node{n.additional, n.items, n.propertyNames} {
		if sub != nil {
			out = append(out, sub)
		}
	}
	return out
}

// isBool reports whether n is the boolean schema b.
func isBool(n *node, b bool) bool {
	return n.boolean != nil && *n.boolean == b
}

// cycleState is a schema with the dynamic scope it is evaluated in,
// encoded as one rune per relevant resource index, outermost first.
// The static pass uses the empty scope.
type cycleState struct {
	n     *node
	scope string
}

// frame is a state on the search stack and the keyword of the edge
// that reached it.
type frame struct {
	s  cycleState
	in string
}

// cycleSearch holds one pass of the cycle check.
type cycleSearch struct {
	dynamic  bool
	relevant map[*resource]rune // resources defining a dynamic anchor
	byIndex  []*resource
	done     map[cycleState]bool // fully searched states
	onStack  map[cycleState]int  // index in stack
	stack    []frame
	pending  []cycleState // dynamic pass: states reached by descending
}

// checkCycles rejects a reference cycle without progress that entry
// can reach, or that any registered schema has statically.
func (st *compileState) checkCycles(entry *node, res []*resource) error {
	all := make([]*node, 0, len(st.nodes))
	for _, n := range st.nodes {
		all = append(all, n)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].res.uri != all[j].res.uri {
			return all[i].res.uri < all[j].res.uri
		}
		return all[i].loc < all[j].loc
	})
	static := newCycleSearch(false)
	for _, n := range all {
		if err := static.run(cycleState{n: n}); err != nil {
			return err
		}
	}
	names := make(map[string]bool)
	for _, n := range st.dynRefs {
		if n.dynName != "" {
			names[n.dynName] = true
		}
	}
	if len(names) == 0 {
		return nil
	}
	dyn := newCycleSearch(true)
	for _, r := range res {
		for name := range r.dynAnchors {
			if names[name] {
				dyn.relevant[r] = rune(len(dyn.byIndex))
				dyn.byIndex = append(dyn.byIndex, r)
				break
			}
		}
	}
	if len(dyn.byIndex) >= maxScopeResources {
		return entry.errorf(ErrUnsupported, "$dynamicRef",
			"too many resources define dynamic anchors")
	}
	return dyn.run(cycleState{n: entry, scope: dyn.enter("", entry.res)})
}

func newCycleSearch(dynamic bool) *cycleSearch {
	return &cycleSearch{dynamic: dynamic,
		relevant: make(map[*resource]rune),
		done:     make(map[cycleState]bool),
		onStack:  make(map[cycleState]int)}
}

// enter returns scope after entering resource r.
func (cs *cycleSearch) enter(scope string, r *resource) string {
	idx, ok := cs.relevant[r]
	if !ok {
		return scope
	}
	for _, c := range scope {
		if c == idx {
			return scope
		}
	}
	return scope + string(idx)
}

// resolve returns the anchor named name that evaluation in scope picks:
// the one of the outermost resource defining it, else def.
func (cs *cycleSearch) resolve(scope, name string, def *node) *node {
	for _, c := range scope {
		if a, ok := cs.byIndex[c].dynAnchors[name]; ok {
			return a
		}
	}
	return def
}

// run searches from start and, in the dynamic pass, from every state
// reached through a descending keyword.
func (cs *cycleSearch) run(start cycleState) error {
	cs.pending = append(cs.pending[:0], start)
	for len(cs.pending) > 0 {
		s := cs.pending[len(cs.pending)-1]
		cs.pending = cs.pending[:len(cs.pending)-1]
		if cs.done[s] {
			continue
		}
		if err := cs.visit(s, ""); err != nil {
			return err
		}
	}
	return nil
}

// visit searches the in-place applications from s, reached by an edge
// with keyword in.
func (cs *cycleSearch) visit(s cycleState, in string) error {
	if len(cs.done)+len(cs.onStack) >= maxCycleStates {
		return s.n.errorf(ErrUnsupported, "$dynamicRef",
			"dynamic scopes too numerous to check for reference cycles")
	}
	cs.onStack[s] = len(cs.stack)
	cs.stack = append(cs.stack, frame{s, in})
	for _, e := range cs.edges(s.n, s.scope) {
		next := cycleState{e.to, cs.enter(s.scope, e.to.res)}
		if i, grey := cs.onStack[next]; grey {
			return cs.cycleError(i, e)
		}
		if cs.done[next] {
			continue
		}
		if err := cs.visit(next, e.kw); err != nil {
			return err
		}
	}
	cs.stack = cs.stack[:len(cs.stack)-1]
	delete(cs.onStack, s)
	cs.done[s] = true
	if cs.dynamic {
		for _, d := range s.n.descending() {
			cs.pending = append(cs.pending,
				cycleState{d, cs.enter(s.scope, d.res)})
		}
	}
	return nil
}

// edges returns the in-place applications of n in scope. The static
// pass leaves out $dynamicRef to an anchor; the dynamic pass follows
// it to the anchor evaluation picks.
func (cs *cycleSearch) edges(n *node, scope string) []edge {
	out := n.staticEdges()
	if cs.dynamic && n.dynName != "" {
		out = append(out, edge{cs.resolve(scope, n.dynName, n.dynTarget),
			"$dynamicRef"})
	}
	return out
}

// cycleError reports the cycle closed by edge e from the top of the
// stack back to stack[start]: it names the last reference on the
// cycle.
func (cs *cycleSearch) cycleError(start int, e edge) error {
	from, kw := cs.stack[len(cs.stack)-1].s.n, e.kw
	for i := len(cs.stack) - 1; kw == "" && i > start; i-- {
		from, kw = cs.stack[i-1].s.n, cs.stack[i].in
	}
	if kw == "" {
		// Unreachable: a cycle of applicators alone would need a
		// schema to contain itself.
		from, kw = e.to, "$ref"
	}
	ref := from.ref
	if kw == "$dynamicRef" {
		ref = from.dynRef
	}
	return from.errorf(ErrRefCycle, kw,
		"%s %q is part of a cycle that makes no progress through the instance",
		kw, ref)
}
