// OSIRIS JSON SDK - operational log record schema.
//
// deriveLogSchema builds osiris.log.schema.json, the schema of one
// operational log record, from log/log.json:
//
//   - the record is a closed object of the attributes located in it;
//     an attribute located in a record object, such as scope.host, is a
//     member of that closed object
//   - a "registry" name in an attribute schema becomes the "enum" of
//     the members of that section, whatever their status, since
//     deprecated entries stay usable
//   - each event requires its attributes and the record's, allows only
//     those and its optional ones, fixes the message, and limits scope
//     to the attributes of its scope class. A document event uses the
//     scope of its target; an "either" event uses run or target scope,
//     not a mix
//   - severity rules become a chain of if, then and else, so the first
//     matching rule wins and the default applies last
//   - an attribute with allowed_severities limits the severity of a
//     record that carries it
//
// The derivation is part of the check, so a contributor learns that an
// attribute schema or condition does not compile before the schema is
// generated. It runs only when the log contract passed the structure
// and reference checks of logcontract.go. The records in the optional
// "examples" array of the log contract must pass the schema.
//
// What one record cannot show, such as the order of events or equal run
// identifiers, is outside the schema.

package lexicon

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"go.osirisjson.org/sdk/internal/schema"
)

// Names the derivation relies on.
const (
	recordLocation = "record" // location of a top-level attribute
	eventAttr      = "event"
	severityAttr   = "severity"
	messageAttr    = "message"
	scopeObject    = "scope"
	versionAttr    = "log_contract_version"
)

// scopeClasses maps an event scope to the definitions of the scope
// objects it allows, and a scope attribute's scope to the definitions
// that include it.
var (
	eventScopes = map[string][]string{
		"run": {"scope.run"}, "target": {"scope.target"},
		"document": {"scope.target"},
		"either":   {"scope.run", "scope.target"},
	}
	attributeScopes = map[string][]string{
		"run": {"scope.run"}, "target": {"scope.target"},
		"run_or_target": {"scope.run", "scope.target"},
	}
)

// deriveLogSchema derives the log record schema, reports what prevents
// it, checks the example records and records the schema in
// r.logSchema.
func (lc *logCheck) deriveLogSchema() {
	n := len(lc.r.findings)
	attrs := object(lc.doc["attributes"])
	objects := object(object(lc.doc["record"])["objects"])
	lc.envelope()
	fragments := make(map[string]jsonObject)
	for _, name := range sortedKeys(attrs) {
		lc.attributeLocation(name, objects)
		fragments[name] = lc.fragment(name)
	}
	scopes := lc.scopeDefs()
	for _, name := range sortedKeys(objects) {
		o := object(objects[name])
		lc.located(ptr("record", "objects", name, "required"), o["required"], name)
	}
	events := object(lc.doc["events"])
	for _, name := range sortedKeys(events) {
		lc.eventRefs(ptr("events", name), object(events[name]))
	}
	if len(lc.r.findings) > n || lc.r.stopped() {
		return
	}

	props := make(map[string]any)
	for name, f := range fragments {
		if lc.location(name) == recordLocation {
			props[name] = f
		}
	}
	for name := range objects {
		props[name] = lc.recordObject(name, fragments, objects)
	}
	defs := make(map[string]any)
	for name, keys := range scopes {
		defs[name] = jsonObject{{"propertyNames", jsonObject{{"enum", keys}}}}
	}
	var rules []any
	for _, name := range sortedKeys(events) {
		def := "event." + name
		defs[def] = lc.eventDef(object(events[name]))
		rules = append(rules, jsonObject{
			{"if", jsonObject{{"required", []string{eventAttr}},
				{"properties", jsonObject{{eventAttr, jsonObject{{"const", name}}}}}}},
			{"then", jsonObject{{"$ref", "#/$defs/" + def}}},
		})
	}
	rules = append(rules, lc.allowedSeverities()...)

	meta := object(lc.doc["metadata"])
	version, _ := str(meta["version"])
	doc := jsonObject{{"$schema", dialect}}
	if id, ok := str(meta["schema_id"]); ok {
		doc = append(doc, member{"$id", id})
	}
	doc = append(doc,
		member{"title", "OSIRIS JSON Producer Operational Log Record"},
		member{"description", "One operational log record of the OSIRIS " +
			"JSON Producer log contract " + version + ". It does not " +
			"validate OSIRIS JSON documents."},
		member{"$comment", "Generated from " + logContract + " by " +
			generatedBy + ". " + editNotice},
		member{"type", "object"},
		member{"required", object(lc.doc["record"])["required"]},
		member{"properties", props},
		member{"additionalProperties", false})
	if len(rules) > 0 {
		doc = append(doc, member{"allOf", rules})
	}
	doc = append(doc, member{"$defs", defs})
	s := lc.compile("", doc)
	if s == nil {
		return
	}
	lc.r.logSchema = doc
	lc.examples(s)
}

// envelope reports a record section or attribute that the event rules
// cannot be built on.
func (lc *logCheck) envelope() {
	rec := object(lc.doc["record"])
	required, _ := stringList(rec["required"])
	for _, name := range []string{eventAttr, severityAttr, messageAttr} {
		if !slices.Contains(required, name) {
			lc.bad("/record/required", "record must require the attribute "+
				quote(name))
		}
	}
	for _, f := range []string{"required", "optional"} {
		lc.located("/record/"+f, rec[f], recordLocation)
	}
	attrs := object(lc.doc["attributes"])
	for _, ref := range [][2]string{{eventAttr, "events"},
		{severityAttr, "severity_levels"}} {
		name, section := ref[0], ref[1]
		s := object(object(attrs[name])["schema"])
		if reg, _ := str(s["registry"]); s != nil && reg != section {
			lc.bad(ptr("attributes", name, "schema", "registry"),
				"registry must be "+quote(section))
		}
	}
	want, _ := str(object(lc.doc["metadata"])["version"])
	if c, ok := object(object(attrs[versionAttr])["schema"])["const"]; ok && c != want {
		lc.unresolved(ptr("attributes", versionAttr, "schema", "const"),
			"const differs from metadata.version "+quote(want))
	}
}

// location returns the location of attribute name.
func (lc *logCheck) location(name string) string {
	s, _ := str(object(object(lc.doc["attributes"])[name])["location"])
	return s
}

// located reports each attribute of the list v, at pointer at, that is
// not located in location.
func (lc *logCheck) located(at string, v any, location string) {
	names, _ := stringList(v)
	for i, n := range names {
		if lc.location(n) != location {
			lc.unresolved(at+ptr(i), "attribute "+quote(n)+
				" is not located in "+quote(location))
		}
	}
}

// attributeLocation reports an attribute whose location is neither the
// record nor one of its objects, or whose name does not match it.
func (lc *logCheck) attributeLocation(name string, objects map[string]any) {
	loc := lc.location(name)
	at := ptr("attributes", name, "location")
	if loc == recordLocation {
		if strings.Contains(name, ".") {
			lc.unresolved(at, "a dotted name is a member of a record object, "+
				"not of the record")
		}
		return
	}
	if _, ok := objects[loc]; !ok || lc.location(loc) != recordLocation {
		lc.unresolved(at, "location "+quote(loc)+" is not record or an "+
			"attribute listed in record.objects")
		return
	}
	if rest, ok := strings.CutPrefix(name, loc+"."); !ok || rest == "" {
		lc.unresolved(at, "an attribute located in "+quote(loc)+
			" must be named "+loc+".<name>")
	}
}

// fragment returns the schema of attribute name with its registry
// resolved and its description and unit added, and reports it when it
// does not compile.
func (lc *logCheck) fragment(name string) jsonObject {
	a := object(object(lc.doc["attributes"])[name])
	at := ptr("attributes", name, "schema")
	m := make(map[string]any)
	for k, v := range object(a["schema"]) {
		m[k] = v
	}
	if reg, ok := str(m["registry"]); ok {
		if _, both := m["enum"]; both {
			lc.r.report("T-LOG-003", lc.file, at+"/enum",
				"an attribute schema has either registry or enum")
		}
		delete(m, "registry")
		sec := lc.doc
		for _, part := range strings.Split(reg, ".") {
			sec = object(sec[part])
		}
		m["enum"] = sortedKeys(sec)
	}
	m["description"] = a["description"]
	if u, ok := str(a["unit"]); ok {
		m["x_osiris_unit"] = u
	}
	out := ordered(m, "description", "type", "enum")
	lc.compile(at, out)
	return out
}

// scopeDefs returns the member names each scope definition allows, and
// reports scope attributes outside the known classes and attributes
// located in scope without a class.
func (lc *logCheck) scopeDefs() map[string][]string {
	defs := map[string][]string{"scope.run": {}, "scope.target": {}}
	classed := make(map[string]bool)
	sec := object(lc.doc["scope_attributes"])
	for _, k := range sortedKeys(sec) {
		s := object(sec[k])
		attr, _ := str(s["attribute"])
		class, _ := str(s["scope"])
		classed[attr] = true
		if lc.location(attr) != scopeObject {
			lc.unresolved(ptr("scope_attributes", k, "attribute"),
				"attribute "+quote(attr)+" is not located in "+quote(scopeObject))
		}
		in, ok := attributeScopes[class]
		if !ok {
			lc.unresolved(ptr("scope_attributes", k, "scope"),
				"scope "+quote(class)+" is not run, target or run_or_target")
		}
		for _, d := range in {
			defs[d] = append(defs[d], strings.TrimPrefix(attr, scopeObject+"."))
		}
	}
	for _, name := range sortedKeys(object(lc.doc["attributes"])) {
		if lc.location(name) == scopeObject && !classed[name] {
			lc.unresolved(ptr("attributes", name),
				"scope attribute is not listed in scope_attributes")
		}
	}
	for _, keys := range defs {
		slices.Sort(keys)
	}
	return defs
}

// eventRefs reports what prevents building the definition of the event
// e at pointer at.
func (lc *logCheck) eventRefs(at string, e map[string]any) {
	for _, f := range []string{"required_attributes", "optional_attributes"} {
		lc.located(at+ptr(f), e[f], recordLocation)
	}
	if s, _ := str(e["scope"]); eventScopes[s] == nil {
		lc.unresolved(at+"/scope", "scope "+quote(s)+
			" is not run, target, document or either")
	}
	rules, _ := e["severity_rules"].([]any)
	for i, v := range rules {
		lc.compile(at+ptr("severity_rules", i, "when"), object(v)["when"])
	}
	cons, _ := e["constraints"].([]any)
	for i, v := range cons {
		lc.compile(at+ptr("constraints", i), v)
	}
}

// recordObject returns the closed schema of the record object name.
func (lc *logCheck) recordObject(name string, fragments map[string]jsonObject, objects map[string]any) jsonObject {
	props := make(map[string]any)
	for attr, f := range fragments {
		if lc.location(attr) == name {
			props[strings.TrimPrefix(attr, name+".")] = f
		}
	}
	required := []string{}
	names, _ := stringList(object(objects[name])["required"])
	for _, n := range names {
		required = append(required, strings.TrimPrefix(n, name+"."))
	}
	out := append(jsonObject{}, fragments[name]...)
	return append(out, member{"required", required},
		member{"properties", props}, member{"additionalProperties", false})
}

// eventDef returns the rules for a record of the event e.
func (lc *logCheck) eventDef(e map[string]any) jsonObject {
	rec := object(lc.doc["record"])
	required, _ := stringList(e["required_attributes"])
	allowed := make(map[string]any)
	for _, v := range []any{rec["required"], rec["optional"],
		e["required_attributes"], e["optional_attributes"]} {
		names, _ := stringList(v)
		for _, n := range names {
			allowed[n] = true
		}
	}
	props := jsonObject{{messageAttr, jsonObject{{"const", e["message"]}}}}
	severity := func(level any) jsonObject {
		return jsonObject{{severityAttr, jsonObject{{"const", level}}}}
	}
	var all []any
	rules, _ := e["severity_rules"].([]any)
	if len(rules) == 0 {
		props = append(props, severity(e["default_severity"])...)
	} else {
		chain := jsonObject{{"properties", severity(e["default_severity"])}}
		for i := len(rules) - 1; i >= 0; i-- {
			rule := object(rules[i])
			chain = jsonObject{{"if", rule["when"]},
				{"then", jsonObject{{"properties", severity(rule["severity"])}}},
				{"else", chain}}
		}
		all = append(all, chain)
	}
	if _, ok := object(rec["objects"])[scopeObject]; ok {
		class, _ := str(e["scope"])
		var refs []any
		for _, d := range eventScopes[class] {
			refs = append(refs, jsonObject{{"$ref", "#/$defs/" + d}})
		}
		sc := refs[0]
		if len(refs) > 1 {
			sc = jsonObject{{"anyOf", refs}}
		}
		props = append(props, member{scopeObject, sc})
	}
	cons, _ := e["constraints"].([]any)
	all = append(all, cons...)
	out := jsonObject{{"description", e["description"]}}
	if len(required) > 0 {
		out = append(out, member{"required", required})
	}
	out = append(out, member{"properties", props},
		member{"propertyNames", jsonObject{{"enum", sortedKeys(allowed)}}})
	if len(all) > 0 {
		out = append(out, member{"allOf", all})
	}
	return out
}

// allowedSeverities returns a rule for each attribute that lists
// allowed_severities.
func (lc *logCheck) allowedSeverities() []any {
	attrs := object(lc.doc["attributes"])
	var out []any
	for _, name := range sortedKeys(attrs) {
		levels, _ := stringList(object(attrs[name])["allowed_severities"])
		if len(levels) == 0 {
			continue
		}
		present := jsonObject{{"required", []string{name}}}
		if loc := lc.location(name); loc != recordLocation {
			inner := jsonObject{{"required",
				[]string{strings.TrimPrefix(name, loc+".")}}}
			present = jsonObject{{"required", []string{loc}},
				{"properties", jsonObject{{loc, inner}}}}
		}
		out = append(out, jsonObject{{"if", present},
			{"then", jsonObject{{"properties", jsonObject{
				{severityAttr, jsonObject{{"enum", levels}}}}}}}})
	}
	return out
}

// compile compiles the schema v, found at pointer at in the log
// contract, and reports T-LOG-003 when it does not compile.
func (lc *logCheck) compile(at string, v any) *schema.Schema {
	if lc.r.stopped() {
		return nil
	}
	if lc.r.err = lc.r.ctx.Err(); lc.r.err != nil {
		return nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		lc.r.report("T-LOG-003", lc.file, at, err.Error())
		return nil
	}
	c := schema.NewCompiler()
	const uri = fileScheme + logSchemaFile
	var s *schema.Schema
	if err = c.AddResource(uri, data); err == nil {
		s, err = c.Compile(uri)
	}
	if err == nil {
		return s
	}
	var ce *schema.CompileError
	msg := err.Error()
	if errors.As(err, &ce) {
		msg = ce.Err.Error()
		if ce.Detail != "" {
			msg += ": " + ce.Detail
		}
		if at != "" { // the whole schema has no location in the source
			at += ce.Location
			if ce.Keyword != "" {
				at += "/" + escape(ce.Keyword)
			}
		} else {
			msg = "generated log schema: " + ce.Error()
		}
	}
	lc.r.report("T-LOG-003", lc.file, at, msg)
	return nil
}

// examples checks the example records of the log contract against the
// derived schema s.
func (lc *logCheck) examples(s *schema.Schema) {
	v, present := lc.doc["examples"]
	if !present {
		return
	}
	list, ok := v.([]any)
	if !ok {
		lc.bad("/examples", "examples must be an array of log records")
		return
	}
	for i, rec := range list {
		for _, e := range lc.r.validate(s, rec) {
			lc.r.add(Finding{Code: "T-LOG-004", File: lc.file,
				Pointer: ptr("examples", i) + e.InstanceLocation,
				Schema:  logSchemaFile, SchemaLocation: e.KeywordLocation,
				Message: describe(e)})
		}
	}
}
