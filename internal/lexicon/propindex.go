// OSIRIS JSON SDK - property index of the OSIRIS JSON Lexicon.
//
// propertyIndex builds the "properties" object of properties.json. For
// each property name it lists:
//
//   - definitions: the naming definitions of the name, at the locations
//     described in redundancy.go. scope is "shared" for
//     naming/properties.json or the resource category of the schema,
//     and status tells a documented definition from a proposed one
//   - declarations: every place a property profile declares the name,
// 	   at any depth. path is the position in the resource's properties
//     object: "routes[].next_hop" is next_hop in the items of routes,
//     and "labels.*.value" is value in any member of labels
//
// json_types and x_osiris_unit are derived as for the declaration check
// (declarations.go). json_types is left out where any type is allowed,
// and x_osiris_unit where no unit is recorded.

package lexicon

import "sort"

// Statuses of a naming definition in the index.
const (
	statusDocumented = "documented"
	statusProposed   = "proposed"
)

// sharedScope is the scope of definitions in naming/properties.json.
const sharedScope = "shared"

// An indexedProperty is the index entry of one property name.
type indexedProperty struct {
	Definitions  []indexedDefinition  `json:"definitions"`
	Declarations []indexedDeclaration `json:"declarations"`
}

type indexedDefinition struct {
	Scope  string    `json:"scope"`
	Status string    `json:"status"`
	Types  []string  `json:"json_types,omitempty"`
	Unit   string    `json:"x_osiris_unit,omitempty"`
	Source sourceRef `json:"source"`
}

type indexedDeclaration struct {
	ResourceType string    `json:"resource_type"`
	Path         string    `json:"path"`
	Types        []string  `json:"json_types,omitempty"`
	Unit         string    `json:"x_osiris_unit,omitempty"`
	Source       sourceRef `json:"source"`
}

// propertyIndex returns the index by property name. Its walks take
// steps from r.walk; the result is incomplete when r has stopped.
func (r *run) propertyIndex(src *source) map[string]*indexedProperty {
	index := make(map[string]*indexedProperty)
	get := func(name string) *indexedProperty {
		p := index[name]
		if p == nil {
			p = &indexedProperty{Definitions: []indexedDefinition{},
				Declarations: []indexedDeclaration{}}
			index[name] = p
		}
		return p
	}
	names := resolver{docs: r.names.docs, w: r.walk}
	define := func(file, at, scope, status string) {
		for name, d := range r.propDefs(file, at) {
			c := names.value(d.ref, map[schemaRef]bool{})
			p := get(name)
			p.Definitions = append(p.Definitions, indexedDefinition{
				Scope: scope, Status: status, Types: c.types.list(),
				Unit: c.unit, Source: sourceRef{d.ref.file, d.ref.ptr}})
		}
	}
	define(sharedNaming, "", sharedScope, statusDocumented)
	define(sharedNaming, proposalsPtr, sharedScope, statusProposed)
	for _, cat := range src.categories {
		p := "naming/resources.properties." + cat.name + ".json"
		define(p, "", cat.name, statusDocumented)
		define(p, ptr("$defs", cat.name), cat.name, statusDocumented)
		define(p, proposalsPtr, cat.name, statusProposed)
	}
	for _, e := range r.entries {
		ps := object(e.obj["properties_schema"])
		if ps == nil {
			continue
		}
		w := &declWalk{prof: resolver{docs: map[string]any{"": ps}, w: r.walk},
			following: make(map[string]bool), seen: make(map[[2]string]bool)}
		w.visit = func(name, path, at string, c constraint) {
			p := get(name)
			p.Declarations = append(p.Declarations, indexedDeclaration{
				ResourceType: e.typ, Path: path, Types: c.types.list(),
				Unit: c.unit, Source: sourceRef{e.file,
					e.ptr + "/properties_schema" + at}})
		}
		w.walk("", "", 0)
	}
	for _, p := range index {
		d := p.Declarations
		sort.Slice(d, func(i, j int) bool {
			a, b := d[i], d[j]
			if a.ResourceType != b.ResourceType {
				return a.ResourceType < b.ResourceType
			}
			if a.Path != b.Path {
				return a.Path < b.Path
			}
			return a.Source.Pointer < b.Source.Pointer
		})
	}
	return index
}

// list returns the types of s in sorted order, or nil when s allows
// every type.
func (s typeSet) list() []string {
	var out []string
	for t := range s {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// A declWalk finds the property declarations of one profile.
type declWalk struct {
	prof      resolver // the profile, as its only document
	visit     func(name, path, at string, c constraint)
	following map[string]bool    // "$ref" targets on the current path
	seen      map[[2]string]bool // path and pointer pairs visited
}

// walk visits every property declared by the schema at the JSON
// Pointer at of the profile and by its subschemas. path is the position
// of the schema in a properties object, "" for that object itself. The
// subschemas of "not" and "if" declare nothing and are skipped. A
// "$ref" is followed once on each path, keyed by its target alone, so a
// recursive schema ends.
func (w *declWalk) walk(at, path string, depth int) {
	ref := schemaRef{"", at}
	m := object(w.prof.node(ref))
	if m == nil || !w.prof.w.step(depth) {
		return
	}
	if s, ok := m["$ref"].(string); ok {
		t, ok := w.prof.resolve(ref, s)
		if ok && t.file == "" && !w.following[t.ptr] {
			w.following[t.ptr] = true
			w.walk(t.ptr, path, depth+1)
			delete(w.following, t.ptr)
		}
	}
	for _, name := range sortedKeys(object(m["properties"])) {
		child, sub := at+ptr("properties", name), name
		if path != "" {
			sub = path + "." + name
		}
		if key := [2]string{sub, child}; !w.seen[key] {
			w.seen[key] = true
			w.visit(name, sub, child,
				w.prof.value(schemaRef{"", child}, map[schemaRef]bool{}))
		}
		w.walk(child, sub, depth+1)
	}
	w.walk(at+"/items", path+"[]", depth+1)
	member := "*"
	if path != "" {
		member = path + ".*"
	}
	w.walk(at+"/additionalProperties", member, depth+1)
	for _, k := range []string{"allOf", "anyOf", "oneOf"} {
		for i := range listLen(m[k]) {
			w.walk(at+ptr(k, i), path, depth+1)
		}
	}
	for _, k := range []string{"then", "else"} {
		w.walk(at+ptr(k), path, depth+1)
	}
}
