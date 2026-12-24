// OSIRIS JSON SDK - property declaration compatibility.
//
// checkDeclaration compares the declaration of one top-level profile
// property with the naming checks of its category, without relying on
// examples. Two facts are derived statically from each schema:
//
//   - the JSON types a value may have, from "type", following "$ref"
//     (within a file or to a sibling naming file), intersecting
//     "allOf" and joining "anyOf" and "oneOf"; "integer" is a subset
//     of "number", and a schema without type information allows every
//     type
//   - the unit, from "x_osiris_unit" on the definition or on the
//     schema its "$ref" names
//
// For a naming check, the definition of a key is every "properties"
// entry for that key reachable from the check's root through "$ref" and
// "allOf" (all apply), "anyOf" and "oneOf" (any one applies). The
// declaration is compatible when each of its type constraints, every
// "type" reached through "$ref" and "allOf" and every "anyOf" or
// "oneOf", allows only types the naming check allows, and when it
// records the same unit as a naming definition that records one. A
// declaration without type constraints allows every type. The
// comparison continues into "items" and into the nested "properties"
// the declaration defines, wherever the naming definition has them.

package lexicon

import (
	"fmt"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
)

// jsonTypes are the JSON Schema type names.
var jsonTypes = []string{"array", "boolean", "integer", "null", "number",
	"object", "string"}

// A typeSet is a set of JSON Schema type names. nil allows every type.
type typeSet map[string]bool

// has reports whether s allows type t.
func (s typeSet) has(t string) bool {
	return s == nil || s[t] || t == "integer" && s["number"]
}

// intersect returns the types both a and b allow.
func intersect(a, b typeSet) typeSet {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	out := typeSet{}
	for _, t := range jsonTypes {
		if a.has(t) && b.has(t) {
			out[t] = true
		}
	}
	return out
}

// union returns the types a or b allows.
func union(a, b typeSet) typeSet {
	if a == nil || b == nil {
		return nil
	}
	out := typeSet{}
	for t := range a {
		out[t] = true
	}
	for t := range b {
		out[t] = true
	}
	return out
}

// subset reports whether every type a allows is allowed by b.
func subset(a, b typeSet) bool {
	if b == nil {
		return true
	}
	if a == nil {
		return false
	}
	for t := range a {
		if !b.has(t) {
			return false
		}
	}
	return true
}

// String lists the types of s.
func (s typeSet) String() string {
	if s == nil {
		return "any type"
	}
	if len(s) == 0 {
		return "no type"
	}
	var out []string
	for t := range s {
		out = append(out, t)
	}
	sort.Strings(out)
	return strings.Join(out, " or ")
}

// A resolver reads schemas from decoded documents by path. Its walks
// take steps from w, which may be nil.
type resolver struct {
	docs map[string]any
	w    *walk
}

// node returns the schema at ref, or nil.
func (rv resolver) node(ref schemaRef) any {
	cur, ok := rv.docs[ref.file]
	if !ok {
		return nil
	}
	if ref.ptr == "" {
		return cur
	}
	for _, tok := range strings.Split(ref.ptr[1:], "/") {
		tok = strings.NewReplacer("~1", "/", "~0", "~").Replace(tok)
		switch v := cur.(type) {
		case map[string]any:
			cur = v[tok]
		case []any:
			i, err := strconv.Atoi(tok)
			if err != nil || i < 0 || i >= len(v) {
				return nil
			}
			cur = v[i]
		default:
			return nil
		}
	}
	return cur
}

// resolve returns the location a "$ref" value names from ref.
func (rv resolver) resolve(ref schemaRef, target string) (schemaRef, bool) {
	file, frag, _ := strings.Cut(target, "#")
	frag, err := url.PathUnescape(frag)
	if err != nil || frag != "" && frag[0] != '/' {
		return schemaRef{}, false // anchors are not followed
	}
	if file == "" {
		return schemaRef{ref.file, frag}, true
	}
	return schemaRef{path.Join(path.Dir(ref.file), file), frag}, true
}

// A constraint is what a schema requires of a value.
type constraint struct {
	types typeSet
	unit  string
}

// value derives the constraint of the value schema at ref.
func (rv resolver) value(ref schemaRef, seen map[schemaRef]bool) constraint {
	m := object(rv.node(ref))
	if m == nil || seen[ref] || !rv.w.step(len(seen)) {
		return constraint{}
	}
	seen[ref] = true
	defer delete(seen, ref)
	c := constraint{}
	if u, ok := str(m["x_osiris_unit"]); ok {
		c.unit = u
	}
	switch t := m["type"].(type) {
	case string:
		c.types = typeSet{t: true}
	case []any:
		c.types = typeSet{}
		for _, v := range t {
			if s, ok := v.(string); ok {
				c.types[s] = true
			}
		}
	}
	if s, ok := m["$ref"].(string); ok {
		if target, ok := rv.resolve(ref, s); ok {
			c = c.and(rv.value(target, seen))
		}
	}
	for i := range listLen(m["allOf"]) {
		c = c.and(rv.value(ref.child("allOf", i), seen))
	}
	for _, k := range []string{"anyOf", "oneOf"} {
		if n := listLen(m[k]); n > 0 {
			alt := rv.value(ref.child(k, 0), seen)
			for i := 1; i < n; i++ {
				alt.types = union(alt.types, rv.value(ref.child(k, i), seen).types)
			}
			c = c.and(constraint{types: alt.types})
		}
	}
	return c
}

// key derives the constraint the object schema at ref places on its
// property key, and whether any definition of key was found.
func (rv resolver) key(ref schemaRef, key string, seen map[schemaRef]bool) (constraint, bool) {
	m := object(rv.node(ref))
	if m == nil || seen[ref] || !rv.w.step(len(seen)) {
		return constraint{}, false
	}
	seen[ref] = true
	defer delete(seen, ref)
	c, found := constraint{}, false
	if _, ok := object(m["properties"])[key]; ok {
		c = rv.value(ref.child("properties", key), map[schemaRef]bool{})
		found = true
	}
	add := func(d constraint, ok bool) {
		if ok {
			c, found = c.and(d), true
		}
	}
	if s, ok := m["$ref"].(string); ok {
		if target, ok := rv.resolve(ref, s); ok {
			add(rv.key(target, key, seen))
		}
	}
	for i := range listLen(m["allOf"]) {
		add(rv.key(ref.child("allOf", i), key, seen))
	}
	for _, k := range []string{"anyOf", "oneOf"} {
		n := listLen(m[k])
		var alt typeSet
		anyFound := false
		for i := 0; i < n; i++ {
			d, ok := rv.key(ref.child(k, i), key, seen)
			if !ok {
				d = constraint{} // a branch without the key allows any value
			}
			if i == 0 {
				alt = d.types
			} else {
				alt = union(alt, d.types)
			}
			anyFound = anyFound || ok
		}
		if anyFound {
			add(constraint{types: alt}, true)
		}
	}
	return c, found
}

// and combines two constraints that both apply.
func (c constraint) and(d constraint) constraint {
	c.types = intersect(c.types, d.types)
	if c.unit == "" {
		c.unit = d.unit
	}
	return c
}

// child returns the location of a subschema of ref.
func (ref schemaRef) child(tokens ...any) schemaRef {
	return schemaRef{ref.file, ref.ptr + ptr(tokens...)}
}

// listLen returns the length of v if it is an array.
func listLen(v any) int {
	a, _ := v.([]any)
	return len(a)
}

// applying returns locs and every location that applies with them
// through "$ref" and "allOf", each once.
func (rv resolver) applying(locs []schemaRef) []schemaRef {
	var out []schemaRef
	seen := make(map[schemaRef]bool)
	var visit func(ref schemaRef, depth int)
	visit = func(ref schemaRef, depth int) {
		m := object(rv.node(ref))
		if m == nil || seen[ref] || !rv.w.step(depth) {
			return
		}
		seen[ref] = true
		out = append(out, ref)
		if s, ok := m["$ref"].(string); ok {
			if target, ok := rv.resolve(ref, s); ok {
				visit(target, depth+1)
			}
		}
		for i := range listLen(m["allOf"]) {
			visit(ref.child("allOf", i), depth+1)
		}
	}
	for _, l := range locs {
		visit(l, 0)
	}
	return out
}

// typeParts returns each type constraint that applies at locs: every
// "type" keyword, and the joined types of every "anyOf" and "oneOf".
// A value must satisfy all of them, so each must fit on its own.
func (rv resolver) typeParts(locs []schemaRef) []typeSet {
	var parts []typeSet
	for _, ref := range rv.applying(locs) {
		m := object(rv.node(ref))
		if _, ok := m["type"]; ok {
			c := constraint{}
			switch t := m["type"].(type) {
			case string:
				c.types = typeSet{t: true}
			case []any:
				c.types = typeSet{}
				for _, v := range t {
					if s, ok := v.(string); ok {
						c.types[s] = true
					}
				}
			}
			parts = append(parts, c.types)
		}
		for _, k := range []string{"anyOf", "oneOf"} {
			n := listLen(m[k])
			if n == 0 {
				continue
			}
			alt := rv.value(ref.child(k, 0), map[schemaRef]bool{}).types
			for i := 1; i < n; i++ {
				alt = union(alt, rv.value(ref.child(k, i), map[schemaRef]bool{}).types)
			}
			parts = append(parts, alt)
		}
	}
	return parts
}

// all returns the combined constraint of locs.
func (rv resolver) all(locs []schemaRef) constraint {
	c := constraint{}
	for _, l := range locs {
		c = c.and(rv.value(l, map[schemaRef]bool{}))
	}
	return c
}

// items returns the "items" schemas that apply at locs.
func (rv resolver) items(locs []schemaRef) []schemaRef {
	var out []schemaRef
	for _, ref := range rv.applying(locs) {
		if object(object(rv.node(ref))["items"]) != nil {
			out = append(out, ref.child("items"))
		}
	}
	return out
}

// keyDefs returns the definitions of property key that apply at locs.
func (rv resolver) keyDefs(locs []schemaRef, key string) []schemaRef {
	var out []schemaRef
	for _, ref := range rv.applying(locs) {
		if _, ok := object(object(rv.node(ref))["properties"])[key]; ok {
			out = append(out, ref.child("properties", key))
		}
	}
	return out
}

// propKeys returns the sorted property names defined at locs.
func (rv resolver) propKeys(locs []schemaRef) []string {
	set := make(map[string]any)
	for _, ref := range rv.applying(locs) {
		for k := range object(object(rv.node(ref))["properties"]) {
			set[k] = true
		}
	}
	return sortedKeys(set)
}

// A declCheck compares one profile declaration with one naming check.
type declCheck struct {
	prof, names resolver
	psAt        string // pointer of the profile in its file
	file        string // naming file of the check, for messages
	seen        map[string]bool
	add         func(problem)
}

// compare reports how the declaration at decl, locations in the
// profile, disagrees with the naming definition at want, locations in
// the naming documents whose combined constraint is wc. at is the file
// pointer reported. The comparison continues into "items" and into
// the nested properties the declaration defines. depth is the nesting
// of the comparison, which takes steps from the profile resolver.
func (dc *declCheck) compare(decl, want []schemaRef, wc constraint, at string, depth int) {
	k := fmt.Sprint(decl, want)
	if dc.seen[k] || !dc.prof.w.step(depth) {
		return // a recursive schema, or the walk budget is spent
	}
	dc.seen[k] = true
	parts := dc.prof.typeParts(decl)
	if len(parts) == 0 {
		parts = []typeSet{nil} // an untyped declaration allows any type
	}
	allowed := typeSet(nil)
	for _, p := range parts {
		allowed = intersect(allowed, p)
	}
	for _, p := range parts {
		if !subset(p, wc.types) {
			dc.add(problem{"T-NAM-004", at, fmt.Sprintf(
				"declared as %s, the naming definition in %s allows %s",
				p, dc.file, wc.types)})
			break
		}
	}
	if unit := dc.prof.all(decl).unit; wc.unit != "" && unit != wc.unit {
		dc.add(problem{"T-NAM-005", at, fmt.Sprintf(
			"x_osiris_unit is %s, the naming definition in %s records %s",
			quote(unit), dc.file, quote(wc.unit))})
	}
	if wi := dc.names.items(want); len(wi) > 0 && allowed.has("array") {
		di := dc.prof.items(decl)
		sub := at + "/items"
		if len(di) > 0 {
			sub = dc.psAt + di[0].ptr
		}
		dc.compare(di, wi, dc.names.all(wi), sub, depth+1)
	}
	for _, key := range dc.prof.propKeys(decl) {
		wk := dc.names.keyDefs(want, key)
		if len(wk) == 0 {
			continue
		}
		// propKeys found key, but the budget can run out before
		// keyDefs reaches its definition again.
		dk := dc.prof.keyDefs(decl, key)
		if len(dk) == 0 {
			return
		}
		dc.compare(dk, wk, dc.names.all(wk), dc.psAt+dk[0].ptr, depth+1)
	}
}

// checkDeclaration checks the declaration of property key, at pointer
// at of the profile ps in file, against the naming checks of fn.
func (r *run) checkDeclaration(fn *categoryNames, file, at, key string, ps map[string]any) {
	if fn == nil || fn.documented == nil {
		return
	}
	prof := resolver{docs: map[string]any{"": ps}, w: r.walk}
	names := resolver{docs: r.names.docs, w: r.walk}
	decl := []schemaRef{{"", ptr("properties", key)}}
	psAt := strings.TrimSuffix(at, ptr("properties", key))
	// problems lists the first incompatibility of each kind at each
	// location; another naming check repeating it adds nothing for the
	// contributor.
	problems := func(refs []schemaRef) []problem {
		var out []problem
		seen := make(map[string]bool)
		dc := &declCheck{prof: prof, names: names, psAt: psAt,
			seen: make(map[string]bool), add: func(p problem) {
				if !seen[p.code+p.at] {
					seen[p.code+p.at] = true
					out = append(out, p)
				}
			}}
		for _, ref := range refs {
			wc, found := names.key(ref, key, map[schemaRef]bool{})
			if !found {
				continue
			}
			dc.file = ref.file
			clear(dc.seen)
			dc.compare(decl, names.keyDefs([]schemaRef{ref}, key), wc, at, 0)
		}
		return out
	}
	// A comparison cut short by the walk budget reports nothing: Check
	// returns the budget error instead of findings.
	var found []problem
	if r.opts.Mode == Draft && fn.draftRefs != nil {
		found = problems(fn.draftRefs)
	} else {
		found = problems([]schemaRef{fn.docRef})
		if len(found) > 0 && r.opts.Mode == Documented && fn.draftRefs != nil &&
			!r.stopped() && len(problems(fn.draftRefs)) == 0 && !r.stopped() {
			r.report("T-NAM-002", file, at,
				"declaration matches only the proposed naming definition")
			return
		}
	}
	if r.stopped() {
		return
	}
	for _, p := range found {
		r.report(p.code, file, p.at, p.msg)
	}
}

// A problem is a finding not yet reported.
type problem struct{ code, at, msg string }
