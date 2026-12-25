// OSIRIS JSON SDK - operational log contract checks.
//
// checkLog checks the structure of log/log.json and that every name it
// refers to is defined in the same file:
//
//   - event families, default severities and severity rules
//   - event, record and record object attributes, and the attribute of
//     each scope attribute
//   - attributes named in severity rule conditions and in event
//     constraints
//   - allowed severities of an attribute
//   - the section an attribute schema names in "registry", such as
//     "severity_levels" or "value_sets.purpose"
//
// When these checks find nothing, the schema of a log record is derived
// from the contract, which compiles the attribute "schema" fragments
// and the conditions (see logschema.go).

package lexicon

import (
	"strings"
)

// Registry sections whose members share the description, introduced
// and status fields; the value list adds a required field.
var logRegistries = []struct {
	name  string
	extra []string
}{
	{"families", nil},
	{"severity_levels", nil},
	{"reasons", []string{"category"}},
	{"phases", nil},
	{"outcomes", nil},
}

// checkLog checks the log contract.
func (r *run) checkLog(src *source) {
	if src.log == nil || !src.log.decoded {
		return
	}
	n := len(r.findings)
	lc := &logCheck{r: r, file: src.log.path, doc: object(src.log.doc)}
	if lc.doc == nil {
		r.report("T-LOG-001", lc.file, "", "log contract must be an object")
		return
	}
	if meta := lc.section("metadata"); meta != nil {
		r.checkMetadata(lc.file, meta, false)
	}
	for _, reg := range logRegistries {
		sec := lc.section(reg.name)
		for _, k := range sortedKeys(sec) {
			lc.member(ptr(reg.name, k), sec[k], reg.extra...)
		}
	}
	if sets := lc.section("value_sets"); sets != nil {
		for _, name := range sortedKeys(sets) {
			set := object(sets[name])
			if set == nil {
				lc.bad(ptr("value_sets", name), "value set must be an object")
				continue
			}
			for _, k := range sortedKeys(set) {
				lc.member(ptr("value_sets", name, k), set[k])
			}
		}
	}
	lc.attributes()
	lc.scopeAttributes()
	lc.record()
	lc.events()
	lc.reservedKeys()
	if len(r.findings) == n {
		lc.deriveLogSchema()
	}
}

// logCheck holds the log contract being checked.
type logCheck struct {
	r    *run
	file string
	doc  map[string]any
}

// bad reports a T-LOG-001 finding at at.
func (lc *logCheck) bad(at, msg string) {
	lc.r.report("T-LOG-001", lc.file, at, msg)
}

// unresolved reports a T-LOG-002 finding at at.
func (lc *logCheck) unresolved(at, msg string) {
	lc.r.report("T-LOG-002", lc.file, at, msg)
}

// section returns the top-level object name, reporting it if missing.
func (lc *logCheck) section(name string) map[string]any {
	sec := object(lc.doc[name])
	if sec == nil {
		lc.bad(ptr(name), "section "+name+" must be an object")
	}
	return sec
}

// member checks a registry member: an object with description,
// introduced and status strings, plus the extra string fields.
func (lc *logCheck) member(at string, v any, extra ...string) {
	m := object(v)
	if m == nil {
		lc.bad(at, "entry must be an object")
		return
	}
	lc.strings(at, m, append([]string{"description", "introduced",
		"status"}, extra...)...)
}

// strings reports each named field of m that is not a non-empty
// string.
func (lc *logCheck) strings(at string, m map[string]any, names ...string) {
	for _, n := range names {
		if _, ok := str(m[n]); !ok {
			lc.bad(at+ptr(n), n+" must be a non-empty string")
		}
	}
}

// list returns the string list m[name], reporting a value that is not
// one. A missing optional list is not reported.
func (lc *logCheck) list(at string, m map[string]any, name string, required bool) []string {
	v, present := m[name]
	if !present && !required {
		return nil
	}
	l, ok := stringList(v)
	if !ok {
		lc.bad(at+ptr(name), name+" must be an array of strings")
	}
	return l
}

// has reports whether section name defines key.
func (lc *logCheck) has(name, key string) bool {
	_, ok := object(lc.doc[name])[key]
	return ok
}

// refs reports each value of names that section does not define.
func (lc *logCheck) refs(at, field, section string, names []string) {
	for i, n := range names {
		if !lc.has(section, n) {
			lc.unresolved(at+ptr(field, i), quote(n)+" is not defined in "+
				section)
		}
	}
}

// ref reports m[field] unless it is a key of section.
func (lc *logCheck) ref(at string, m map[string]any, field, section string) {
	if s, ok := str(m[field]); ok && !lc.has(section, s) {
		lc.unresolved(at+ptr(field), quote(s)+" is not defined in "+section)
	}
}

// attributes checks the attributes section.
func (lc *logCheck) attributes() {
	sec := lc.section("attributes")
	for _, k := range sortedKeys(sec) {
		at := ptr("attributes", k)
		a := object(sec[k])
		if a == nil {
			lc.bad(at, "attribute must be an object")
			continue
		}
		lc.strings(at, a, "description", "location", "sensitivity",
			"introduced", "status")
		lc.list(at, a, "prohibited_aliases", true)
		lc.refs(at, "allowed_severities", "severity_levels",
			lc.list(at, a, "allowed_severities", false))
		if v, present := a["unit"]; present {
			if _, ok := str(v); !ok {
				lc.bad(at+"/unit", "unit must be a non-empty string")
			}
		}
		s := object(a["schema"])
		if s == nil {
			lc.bad(at+"/schema", "schema must be an object")
			continue
		}
		if v, present := s["registry"]; present {
			name, ok := str(v)
			if !ok {
				lc.bad(at+"/schema/registry", "registry must be a non-empty string")
			} else if !lc.registry(name) {
				lc.unresolved(at+"/schema/registry", "registry "+quote(name)+
					" does not name a section of the log contract")
			}
		}
	}
}

// registry reports whether name, a dot-separated path such as
// "value_sets.purpose", names an object in the log contract other than
// metadata.
func (lc *logCheck) registry(name string) bool {
	if name == "metadata" || strings.HasPrefix(name, "metadata.") {
		return false
	}
	cur := lc.doc
	for _, part := range strings.Split(name, ".") {
		cur = object(cur[part])
		if cur == nil {
			return false
		}
	}
	return true
}

// scopeAttributes checks the scope_attributes section.
func (lc *logCheck) scopeAttributes() {
	sec := lc.section("scope_attributes")
	for _, k := range sortedKeys(sec) {
		at := ptr("scope_attributes", k)
		s := object(sec[k])
		if s == nil {
			lc.bad(at, "scope attribute must be an object")
			continue
		}
		lc.strings(at, s, "attribute", "scope")
		lc.ref(at, s, "attribute", "attributes")
	}
}

// record checks the record section.
func (lc *logCheck) record() {
	rec := lc.section("record")
	if rec == nil {
		return
	}
	for _, f := range []string{"required", "optional"} {
		lc.refs("/record", f, "attributes", lc.list("/record", rec, f, true))
	}
	v, present := rec["objects"]
	if !present {
		return
	}
	objs := object(v)
	if objs == nil {
		lc.bad("/record/objects", "objects must be an object")
		return
	}
	for _, k := range sortedKeys(objs) {
		at := ptr("record", "objects", k)
		o := object(objs[k])
		if o == nil {
			lc.bad(at, "record object must be an object")
			continue
		}
		lc.refs(at, "required", "attributes", lc.list(at, o, "required", true))
	}
}

// events checks the events section.
func (lc *logCheck) events() {
	sec := lc.section("events")
	for _, k := range sortedKeys(sec) {
		at := ptr("events", k)
		e := object(sec[k])
		if e == nil {
			lc.bad(at, "event must be an object")
			continue
		}
		lc.strings(at, e, "family", "description", "message",
			"default_severity", "scope", "introduced", "status")
		lc.ref(at, e, "family", "families")
		lc.ref(at, e, "default_severity", "severity_levels")
		for _, f := range []string{"required_attributes", "optional_attributes"} {
			lc.refs(at, f, "attributes", lc.list(at, e, f, true))
		}
		rules, ok := e["severity_rules"].([]any)
		if !ok {
			lc.bad(at+"/severity_rules", "severity_rules must be an array")
		}
		for i, v := range rules {
			rat := at + ptr("severity_rules", i)
			rule := object(v)
			if rule == nil || object(rule["when"]) == nil {
				lc.bad(rat, "severity rule must be an object with a when object")
				continue
			}
			lc.strings(rat, rule, "severity")
			lc.ref(rat, rule, "severity", "severity_levels")
			lc.condition(rat+"/when", rule["when"], "")
		}
		cons, ok := e["constraints"].([]any)
		if !ok {
			lc.bad(at+"/constraints", "constraints must be an array")
		}
		for i, v := range cons {
			if object(v) == nil {
				lc.bad(at+ptr("constraints", i), "constraint must be an object")
				continue
			}
			lc.condition(at+ptr("constraints", i), v, "")
		}
	}
}

// condition reports the attributes that the condition schema v, at
// pointer at, names in "required" or as "properties" keys without
// defining them. Names are searched through "allOf", "anyOf", "oneOf",
// "not", "if", "then" and "else". Inside the properties of a record
// object, such as "scope", names are members of that object, so
// "source" there means the attribute "scope.source"; other property
// values describe an attribute value and are not searched. prefix is
// the record object prefix, such as "scope.", or "".
func (lc *logCheck) condition(at string, v any, prefix string) {
	m := object(v)
	if m == nil {
		return
	}
	check := func(p, name string) {
		if !lc.has("attributes", prefix+name) {
			lc.unresolved(p, quote(prefix+name)+" is not defined in attributes")
		}
	}
	if req, ok := stringList(m["required"]); ok {
		for i, name := range req {
			check(at+ptr("required", i), name)
		}
	}
	props := object(m["properties"])
	objects := object(object(lc.doc["record"])["objects"])
	for _, name := range sortedKeys(props) {
		check(at+ptr("properties", name), name)
		if _, ok := objects[prefix+name]; ok {
			lc.condition(at+ptr("properties", name), props[name],
				prefix+name+".")
		}
	}
	for _, k := range []string{"allOf", "anyOf", "oneOf"} {
		list, _ := m[k].([]any)
		for i, sub := range list {
			lc.condition(at+ptr(k, i), sub, prefix)
		}
	}
	for _, k := range []string{"not", "if", "then", "else"} {
		lc.condition(at+ptr(k), m[k], prefix)
	}
}

// reservedKeys checks the reserved_keys section.
func (lc *logCheck) reservedKeys() {
	rk := lc.section("reserved_keys")
	if rk == nil {
		return
	}
	lc.strings("/reserved_keys", rk, "policy")
	p := object(rk["prohibited"])
	if p == nil {
		lc.bad("/reserved_keys/prohibited", "prohibited must be an object")
		return
	}
	for _, k := range sortedKeys(p) {
		if _, ok := str(p[k]); !ok {
			lc.bad(ptr("reserved_keys", "prohibited", k),
				"reason must be a non-empty string")
		}
	}
}
