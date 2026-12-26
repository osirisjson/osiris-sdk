// OSIRIS JSON SDK - resource module, metadata and catalog checks.
//
// checkModules checks every resources/<category>/*.json module: its
// structure, its metadata against the shared resource OSIRIS JSON
// Lexicon contract, and each entry it defines. The first module in path
// order that has metadata is the reference every other module must
// match. Entries are collected for the profile checks, and (kind, type)
// pairs must be unique across all modules.

package lexicon

import (
	"fmt"
	"path"
)

// Draft 2020-12 is the only dialect of OSIRIS JSON Lexicon schemas.
const dialect = "https://json-schema.org/draft/2020-12/schema"

// Generated schemas that metadata.schema_file names.
const (
	lexiconSchemaFile = "osiris.lexicon.schema.json"
	logSchemaFile     = "osiris.log.schema.json"
)

// moduleMetadata lists the metadata fields of a resource module: true
// marks a required one. Every listed field must match across modules.
var moduleMetadata = []struct {
	name     string
	required bool
}{
	{"contract", true},
	{"version", true},
	{"status", true},
	{"specification_version", true},
	{"introduced", true},
	{"schema_file", false},
	{"schema_dialect", true},
}

// knownDomains are the values domains may list.
var knownDomains = map[string]bool{"it": true, "ot": true, "iot": true}

// An entry is one resource definition of a module.
type entry struct {
	category string
	file     string
	ptr      string // JSON Pointer of the entry in file
	typ      string // "" if missing
	obj      map[string]any
}

// checkModules checks every resource module and records its entries.
func (r *run) checkModules(src *source) {
	var ref *moduleRef
	defined := make(map[string]string) // kind+type -> file#pointer
	types := make(map[string]bool)
	for _, cat := range src.categories {
		for _, f := range cat.modules {
			if !f.decoded {
				continue
			}
			m := object(f.doc)
			if m == nil {
				r.report("T-MOD-001", f.path, "", "module must be an object")
				continue
			}
			if meta := object(m["metadata"]); meta == nil {
				r.report("T-MOD-001", f.path, "/metadata",
					"module has no metadata object")
			} else {
				r.checkMetadata(f.path, meta, true)
				if ref == nil {
					ref = &moduleRef{file: f.path, meta: meta}
				} else {
					r.compareMetadata(f.path, meta, ref)
				}
			}
			if s, ok := str(m["family"]); !ok {
				r.report("T-MOD-001", f.path, "/family",
					"module has no family string")
			} else if s != cat.name {
				r.report("T-MOD-002", f.path, "/family", fmt.Sprintf(
					"family %s does not match directory resources/%s/",
					quote(s), cat.name))
			}
			if _, ok := str(m["category"]); !ok {
				r.report("T-MOD-001", f.path, "/category",
					"module has no category string")
			}
			res, ok := m["resources"].([]any)
			if !ok || len(res) == 0 {
				r.report("T-MOD-001", f.path, "/resources",
					"module has no non-empty resources array")
				continue
			}
			for i, v := range res {
				e := r.checkEntry(cat.name, f.path, ptr("resources", i), v)
				if e == nil || e.typ == "" {
					continue
				}
				key := "resource\x00" + e.typ
				if at, dup := defined[key]; dup {
					r.report("T-CAT-002", e.file, e.ptr+"/type", fmt.Sprintf(
						"resource type %s is already defined at %s",
						quote(e.typ), at))
					continue
				}
				defined[key] = e.file + "#" + e.ptr
				types[e.typ] = true
			}
		}
	}
	r.checkRelated(types)
}

// moduleRef is the reference metadata of the first module.
type moduleRef struct {
	file string
	meta map[string]any
}

// checkMetadata checks the fields of a metadata object in file. module
// selects the resource module rules, otherwise the log contract rules.
func (r *run) checkMetadata(file string, meta map[string]any, module bool) {
	required := []string{"contract", "version", "status", "introduced",
		"schema_dialect"}
	want := logSchemaFile
	if module {
		required = nil
		for _, f := range moduleMetadata {
			if f.required {
				required = append(required, f.name)
			}
		}
		want = lexiconSchemaFile
	}
	for _, name := range required {
		if _, ok := str(meta[name]); !ok {
			r.report("T-META-001", file, ptr("metadata", name),
				"metadata."+name+" must be a non-empty string")
		}
	}
	if d, ok := str(meta["schema_dialect"]); ok && d != dialect {
		r.report("T-META-003", file, "/metadata/schema_dialect",
			"metadata.schema_dialect must be "+quote(dialect))
	}
	if v, present := meta["schema_file"]; present {
		s, ok := str(v)
		if !ok || path.Join(path.Dir(file), s) != want {
			r.report("T-META-004", file, "/metadata/schema_file",
				"metadata.schema_file must resolve to "+want+
					" at the OSIRIS JSON Lexicon root")
		}
	}
}

// compareMetadata reports the metadata fields of file that differ from
// the reference module.
func (r *run) compareMetadata(file string, meta map[string]any, ref *moduleRef) {
	for _, f := range moduleMetadata {
		got, gok := meta[f.name]
		_, wok := ref.meta[f.name]
		if !gok && f.required {
			continue // reported by checkMetadata
		}
		gs, gstr := got.(string)
		ws, wstr := ref.meta[f.name].(string)
		if gok == wok && (!gok || gstr && wstr && gs == ws) {
			continue
		}
		r.report("T-META-002", file, ptr("metadata", f.name), fmt.Sprintf(
			"metadata.%s differs from %s", f.name, ref.file))
	}
}

// checkEntry checks the entry v at pointer at in file and returns it,
// or nil if it is not an object.
func (r *run) checkEntry(cat, file, at string, v any) *entry {
	obj := object(v)
	if obj == nil {
		r.report("T-CAT-001", file, at, "entry must be an object")
		return nil
	}
	e := &entry{category: cat, file: file, ptr: at, obj: obj}
	for _, name := range []string{"kind", "type", "approval_status",
		"title", "definition"} {
		if _, ok := str(obj[name]); !ok {
			r.report("T-CAT-001", file, at+"/"+name,
				name+" must be a non-empty string")
		}
	}
	for _, name := range []string{"domains", "use_when", "do_not_use",
		"related_types", "draft_notes", "references"} {
		v, present := obj[name]
		if !present && name != "domains" {
			continue
		}
		if _, ok := stringList(v); !ok {
			r.report("T-CAT-001", file, at+"/"+name,
				name+" must be an array of strings")
		}
	}
	for _, name := range registryMembers {
		if _, present := obj[name]; present {
			r.report("T-CAT-001", file, at+"/"+name, name+
				" is set by the generated registry and cannot be used here")
		}
	}
	if object(obj["osiris_example_resource"]) == nil {
		r.report("T-CAT-001", file, at+"/osiris_example_resource",
			"osiris_example_resource must be an object")
	}
	if v, present := obj["properties_schema"]; present && object(v) == nil {
		r.report("T-CAT-001", file, at+"/properties_schema",
			"properties_schema must be an object")
	}
	if k, ok := str(obj["kind"]); ok && k != "resource" {
		r.report("T-CAT-003", file, at+"/kind",
			"entries under resources/ must have kind \"resource\"")
	}
	if t, ok := str(obj["type"]); ok {
		e.typ = t
		r.checkType(e)
	}
	domains, _ := stringList(obj["domains"])
	for i, d := range domains {
		if !knownDomains[d] {
			r.report("T-CAT-006", file, at+ptr("domains", i),
				"domain "+quote(d)+" is not one of it, ot or iot")
		}
	}
	r.entries = append(r.entries, e)
	return e
}

// checkType checks the type of e against the type naming schema and
// its category.
func (r *run) checkType(e *entry) {
	if s := r.names.types; s != nil {
		for _, se := range r.validate(s, e.typ) {
			r.schemaError("T-CAT-004", e.file, e.ptr+"/type", "", se)
		}
	}
	if len(e.typ) <= len(e.category)+1 || e.typ[:len(e.category)+1] != e.category+"." {
		r.report("T-CAT-005", e.file, e.ptr+"/type", fmt.Sprintf(
			"type %s does not start with %s.", quote(e.typ), e.category))
	}
}

// checkRelated reports related types that no entry defines.
func (r *run) checkRelated(types map[string]bool) {
	for _, e := range r.entries {
		related, _ := stringList(e.obj["related_types"])
		for i, t := range related {
			if !types[t] {
				r.report("T-CAT-007", e.file, e.ptr+ptr("related_types", i),
					"related type "+quote(t)+" is not defined")
			}
		}
	}
}
