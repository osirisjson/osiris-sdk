// OSIRIS JSON SDK - property profile and example resource checks.
//
// checkProfiles checks each entry collected by checkModules:
//
//   - osiris_example_resource passes #/$defs/resource of the core
//     schema and has the entry type
//   - properties_schema, when present, declares its dialect and
//     compiles on its own; every top-level property has a naming
//     definition and a declaration compatible with it, and each
//     examples value, at any depth, passes the definition it belongs
//     to and the naming schema of the category
//   - the properties of the example resource pass the entry profile,
//     and each passes the naming schema of the category on its own
//
// A profile is self-contained, so it is compiled as one document and
// its locations are reported relative to the module file.

package lexicon

import (
	"encoding/json"
	"fmt"

	"go.osirisjson.org/sdk/internal/schema"
)

// checkProfiles checks the profile and example of every entry.
func (r *run) checkProfiles(*source) {
	for _, e := range r.entries {
		if r.stopped() {
			return
		}
		fn := r.names.categories[e.category]
		ex := object(e.obj["osiris_example_resource"])
		exAt := e.ptr + "/osiris_example_resource"
		if ex != nil {
			for _, se := range r.validate(r.c.resource, ex) {
				r.schemaError("T-EXM-001", e.file, exAt+se.InstanceLocation,
					"", se)
			}
			if t, ok := ex["type"].(string); ok && e.typ != "" && t != e.typ {
				r.report("T-EXM-002", e.file, exAt+"/type", fmt.Sprintf(
					"example type %s differs from entry type %s",
					quote(t), quote(e.typ)))
			}
		}
		exProps := object(ex["properties"])
		// Each property is checked on its own, as for profile
		// examples, so a finding names the property it is about.
		for _, k := range sortedKeys(exProps) {
			r.checkValue(fn, e.file, exAt+ptr("properties", k), ptr(k),
				map[string]any{k: exProps[k]})
		}
		ps := object(e.obj["properties_schema"])
		if ps == nil {
			continue
		}
		psAt := e.ptr + "/properties_schema"
		if ps["$schema"] == nil {
			r.report("T-SCH-006", e.file, psAt, "properties_schema has no $schema")
		}
		profile := r.compileProfile(e.file, psAt, ps)
		if profile != nil && exProps != nil {
			for _, se := range r.validate(profile.root, exProps) {
				r.schemaError("T-EXM-003", e.file,
					exAt+"/properties"+se.InstanceLocation, psAt, se)
			}
		}
		props := object(ps["properties"])
		for _, key := range sortedKeys(props) {
			if r.stopped() {
				return
			}
			at := psAt + ptr("properties", key)
			if fn != nil && fn.defined != nil && !fn.defined[key] {
				r.report("T-NAM-001", e.file, at, "property "+quote(key)+
					" has no definition in the naming schemas")
			}
			r.checkDeclaration(fn, e.file, at, key, ps)
			wrap := func(v any) any { return map[string]any{key: v} }
			ew := r.exampleWalk(ps, r.visit(fn, e, psAt, profile))
			ew.walk(props[key], ptr("properties", key), wrap, ptr(key), 0)
		}
		defs := object(ps["$defs"])
		for _, k := range sortedKeys(defs) {
			if r.stopped() {
				return
			}
			ew := r.exampleWalk(ps, r.visit(fn, e, psAt, profile))
			ew.walk(defs[k], ptr("$defs", k), nil, "", 0)
		}
	}
}

// visit returns the examples visitor for the profile at pointer psAt of
// entry e: each examples value must pass the definition it belongs to
// and, where it has a position in a properties object, the naming
// checks of fn.
func (r *run) visit(fn *categoryNames, e *entry, psAt string, profile *profile) exampleVisitor {
	return func(rel string, examples []any, wrap func(any) any, inst string) {
		for i, v := range examples {
			if r.stopped() {
				return
			}
			vAt := psAt + rel + ptr("examples", i)
			if s := profile.sub(r, e.file, psAt, rel); s != nil {
				for _, se := range r.validate(s, v) {
					r.schemaError("T-EXM-004", e.file,
						vAt+se.InstanceLocation, psAt, se)
				}
			}
			if wrap != nil {
				r.checkValue(fn, e.file, vAt, inst, wrap(v))
			}
		}
	}
}

// An exampleVisitor receives the examples array at rel, a JSON Pointer
// in the profile, with the wrap and inst of [exampleWalk.walk].
type exampleVisitor func(rel string, examples []any, wrap func(any) any, inst string)

// An exampleWalk finds the examples arrays of one property profile.
type exampleWalk struct {
	prof  resolver // the profile, as its only document
	visit exampleVisitor
	seen  map[string]bool // references followed on the current path
}

// exampleWalk returns a walk of the profile ps that calls visit and
// takes its steps from the walk budget of r.
func (r *run) exampleWalk(ps map[string]any, visit exampleVisitor) *exampleWalk {
	return &exampleWalk{prof: resolver{docs: map[string]any{"": ps}, w: r.walk},
		visit: visit, seen: make(map[string]bool)}
}

// walk calls visit for every examples array in node, the definition at
// rel, a JSON Pointer in the profile, and in its subschemas, following
// a "$ref" within the profile. wrap places an example value at its
// position in a properties object, and inst is that position as a JSON
// Pointer, so the value can be checked against the naming schemas; wrap
// is nil where no position exists, such as under additionalProperties
// or in $defs reached without a "$ref". The subschemas of "not" and
// "if" are skipped: their examples need not be valid values. A
// reference is followed once on each path, so a recursive schema is
// walked once around its cycle and ends; a definition referenced from
// several places is still walked once for each. depth is the nesting
// of node, bounded by the walk budget.
func (x *exampleWalk) walk(node any, rel string, wrap func(any) any, inst string, depth int) {
	m := object(node)
	if m == nil || !x.prof.w.step(depth) {
		return
	}
	if ref, ok := m["$ref"].(string); ok {
		target, ok := x.prof.resolve(schemaRef{}, ref)
		if ok && target.file == "" && !x.seen[target.ptr] {
			x.seen[target.ptr] = true
			x.walk(x.prof.node(target), target.ptr, wrap, inst, depth+1)
			delete(x.seen, target.ptr)
		}
	}
	if ex, ok := m["examples"].([]any); ok {
		x.visit(rel, ex, wrap, inst)
	}
	props := object(m["properties"])
	for _, k := range sortedKeys(props) {
		var w func(any) any
		if wrap != nil {
			w = func(v any) any { return wrap(map[string]any{k: v}) }
		}
		x.walk(props[k], rel+ptr("properties", k), w, inst+ptr(k), depth+1)
	}
	if items := object(m["items"]); items != nil {
		var w func(any) any
		if wrap != nil {
			w = func(v any) any { return wrap([]any{v}) }
		}
		x.walk(items, rel+"/items", w, inst+"/0", depth+1)
	}
	for _, k := range []string{"allOf", "anyOf", "oneOf"} {
		list, _ := m[k].([]any)
		for i, sub := range list {
			x.walk(sub, rel+ptr(k, i), wrap, inst, depth+1)
		}
	}
	for _, k := range []string{"then", "else"} {
		x.walk(m[k], rel+ptr(k), wrap, inst, depth+1)
	}
	x.walk(m["additionalProperties"], rel+"/additionalProperties", nil, "",
		depth+1)
}

// A profile is a compiled properties_schema.
type profile struct {
	c    *schema.Compiler
	root *schema.Schema
	subs map[string]*schema.Schema // by JSON Pointer in the profile
}

// sub returns the compiled subschema at rel, a JSON Pointer in the
// profile at pointer at in file, or nil. p may be nil.
func (p *profile) sub(r *run, file, at, rel string) *schema.Schema {
	if p == nil {
		return nil
	}
	if s, ok := p.subs[rel]; ok {
		return s
	}
	s, err := p.c.Compile("#" + escapeFragment(rel))
	if err != nil {
		r.compileError(err, file, at)
	}
	p.subs[rel] = s
	return s
}

// compileProfile compiles ps, the properties_schema at pointer at in
// file. It returns nil after reporting a compile error.
func (r *run) compileProfile(file, at string, ps map[string]any) *profile {
	data, err := json.Marshal(ps)
	if err != nil {
		r.report("T-SCH-001", file, at, "properties_schema: "+err.Error())
		return nil
	}
	c := schema.NewCompiler()
	if err := c.AddResource("", data); err != nil {
		r.compileError(err, file, at)
		return nil
	}
	root, err := c.Compile("")
	if err != nil {
		r.compileError(err, file, at)
		return nil
	}
	return &profile{c: c, root: root, subs: make(map[string]*schema.Schema)}
}
