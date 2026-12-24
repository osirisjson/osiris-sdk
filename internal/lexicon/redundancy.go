// OSIRIS JSON SDK - repeated and conflicting naming definitions.
//
// checkRedundancy compares the property definitions of the naming
// schemas with each other, without relying on resource modules, so a
// contributor learns of a repeated or conflicting definition when it is
// written, not when a later module first uses the property.
//
// A property is defined at these locations:
//
//   - shared: "properties" of naming/properties.json
//   - shared proposal: "$defs"/proposals/"properties" of
//     naming/properties.json
//   - category: "properties" and "$defs"/<category>/"properties" of
//     naming/resources.properties.<category>.json
//   - category proposal: "$defs"/proposals/"properties" of that file
//
// The documented definitions of one category are its shared and
// category definitions, in that order. When a property has more than one, each
// later definition is reported against the first:
//
//   - T-NAM-007 when the category check applies both, through "$ref" and
//     "allOf", and no value can satisfy both: their JSON types do not
//     intersect, or they record different x_osiris_unit values
//   - T-NAM-006 otherwise, identical or not, since one definition is
//     enough and the category schema applies the shared one through its
//     "$ref"
//
// A proposal may change a documented definition, so it is reported,
// as T-NAM-006, only when it is identical to a documented definition
// or to a shared proposal and therefore proposes nothing. A property
// defined identically in two categories, and not shared, is reported as
// T-NAM-006 on the second category, as a candidate for
// naming/properties.json. Different definitions in two categories are
// left alone: a name can mean different things in different categories.

package lexicon

import (
	"fmt"
	"reflect"
)

// A namingDef is one definition of a property in a naming schema.
type namingDef struct {
	ref schemaRef
	val any
}

// String returns the location of d for messages.
func (d namingDef) String() string { return d.ref.file + "#" + d.ref.ptr }

// propDefs returns the definitions of the "properties" object at ptr
// in naming file p, by property name.
func (r *run) propDefs(p, ptr string) map[string]namingDef {
	rv := resolver{docs: r.names.docs}
	base := schemaRef{p, ptr}
	props := object(rv.node(base.child("properties")))
	if props == nil {
		return nil
	}
	out := make(map[string]namingDef, len(props))
	for k, v := range props {
		out[k] = namingDef{base.child("properties", k), v}
	}
	return out
}

// checkRedundancy reports repeated and conflicting definitions among
// the usable naming schemas recorded in r.names.docs.
func (r *run) checkRedundancy(src *source) {
	if _, ok := r.names.docs[sharedNaming]; !ok {
		return
	}
	shared := r.propDefs(sharedNaming, "")
	sharedProps := r.propDefs(sharedNaming, proposalsPtr)
	for _, k := range sortedKeys(anyMap(sharedProps)) {
		if d, ok := shared[k]; ok && reflect.DeepEqual(d.val, sharedProps[k].val) {
			r.repeatedProposal(k, sharedProps[k], d)
		}
	}
	type categoryDefs struct {
		name string
		docs map[string]namingDef // category definitions, first location wins
	}
	var seen []categoryDefs
	for _, cat := range src.categories {
		p := "naming/resources.properties." + cat.name + ".json"
		if _, ok := r.names.docs[p]; !ok {
			continue
		}
		root := r.propDefs(p, "")
		def := r.propDefs(p, ptr("$defs", cat.name))
		props := r.propDefs(p, proposalsPtr)
		names := resolver{docs: r.names.docs, w: r.walk}
		keys := make(map[string]any)
		for _, m := range []map[string]namingDef{shared, root, def} {
			for k := range m {
				keys[k] = true
			}
		}
		fd := categoryDefs{name: cat.name, docs: make(map[string]namingDef)}
		for _, k := range sortedKeys(keys) {
			var defs []namingDef
			for _, m := range []map[string]namingDef{shared, root, def} {
				if d, ok := m[k]; ok {
					defs = append(defs, d)
				}
			}
			applied := make(map[schemaRef]bool)
			if len(defs) > 1 {
				for _, ref := range names.keyDefs([]schemaRef{{p, ""}}, k) {
					applied[ref] = true
				}
			}
			for _, d := range defs[1:] {
				if r.stopped() {
					return
				}
				both := applied[defs[0].ref] && applied[d.ref]
				r.repeated(k, d, defs[0], both)
			}
			if _, ok := shared[k]; !ok {
				fd.docs[k] = defs[0]
			}
		}
		for _, k := range sortedKeys(anyMap(props)) {
			for _, d := range []namingDef{shared[k], root[k], def[k], sharedProps[k]} {
				if d.val != nil && reflect.DeepEqual(d.val, props[k].val) {
					r.repeatedProposal(k, props[k], d)
					break
				}
			}
		}
		for _, k := range sortedKeys(anyMap(fd.docs)) {
			for _, other := range seen {
				if o, ok := other.docs[k]; ok && reflect.DeepEqual(o.val, fd.docs[k].val) {
					r.report("T-NAM-006", p, fd.docs[k].ref.ptr, fmt.Sprintf(
						"property %s repeats the definition in %s; move it to %s",
						quote(k), o, sharedNaming))
					break
				}
			}
		}
		seen = append(seen, fd)
	}
}

// repeated reports definition d of property k, which repeats first.
// both reports whether the category check applies both definitions.
func (r *run) repeated(k string, d, first namingDef, both bool) {
	if both {
		rv := resolver{docs: r.names.docs, w: r.walk}
		dc := rv.value(d.ref, map[schemaRef]bool{})
		fc := rv.value(first.ref, map[schemaRef]bool{})
		if r.stopped() {
			return
		}
		if t := intersect(dc.types, fc.types); t != nil && len(t) == 0 {
			r.report("T-NAM-007", d.ref.file, d.ref.ptr, fmt.Sprintf(
				"property %s allows %s, the definition in %s allows %s; "+
					"no value can satisfy both", quote(k), dc.types, first,
				fc.types))
			return
		}
		if dc.unit != "" && fc.unit != "" && dc.unit != fc.unit {
			r.report("T-NAM-007", d.ref.file, d.ref.ptr, fmt.Sprintf(
				"property %s records x_osiris_unit %s, the definition in %s "+
					"records %s", quote(k), quote(dc.unit), first,
				quote(fc.unit)))
			return
		}
	}
	if reflect.DeepEqual(d.val, first.val) {
		r.report("T-NAM-006", d.ref.file, d.ref.ptr, fmt.Sprintf(
			"property %s repeats the definition in %s; remove this copy",
			quote(k), first))
		return
	}
	r.report("T-NAM-006", d.ref.file, d.ref.ptr, fmt.Sprintf(
		"property %s is also defined in %s; keep one definition",
		quote(k), first))
}

// repeatedProposal reports proposal d of property k, identical to the
// definition orig.
func (r *run) repeatedProposal(k string, d, orig namingDef) {
	r.report("T-NAM-006", d.ref.file, d.ref.ptr, fmt.Sprintf(
		"proposal for %s repeats the definition in %s; it proposes no change",
		quote(k), orig))
}

// anyMap returns the keys of m as a map for sortedKeys.
func anyMap(m map[string]namingDef) map[string]any {
	out := make(map[string]any, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}
