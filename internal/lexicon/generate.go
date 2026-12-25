// OSIRIS JSON SDK - generated files of the OSIRIS JSON Lexicon.
//
// Generate builds the files at the Lexicon root from the sources in
// naming/, resources/<category>/ and log/:
//
//	registry.json                  every type definition, with its
//	                               property profile and source location
//	resources.json                 index of the resource types
//	properties.json                index of the property definitions and
//	                               declarations (see propindex.go)
//	osiris.lexicon.schema.json     schema of registry.json
//	osiris.properties.schema.json  schema of properties.json
//	osiris.log.schema.json         schema of one operational log record
//	                               (see logschema.go)
//
// The sources define no connection or group types, only their naming
// schemas, so no connections.json or groups.json is generated: an empty
// index would read as "no such types exist".
//
// The output depends on the sources alone. It holds no time, SDK
// version or source revision, and every list and object has a fixed
// order, so the same sources always give the same bytes and a
// difference means the sources changed.
//
// The two index schemas do not depend on the sources; they are the
// files in templates/. Every index is validated against its schema
// before Generate returns it.

package lexicon

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"

	"go.osirisjson.org/sdk/internal/schema"
)

// Names of the generated files that have no schema constant.
const (
	registryFile         = "registry.json"
	resourcesFile        = "resources.json"
	propertiesFile       = "properties.json"
	propertiesSchemaFile = "osiris.properties.schema.json"
)

// generatedBy is the metadata.generated_by value of generated indexes
// and part of the $comment of the log schema.
const generatedBy = "osirisjson lexicon generate"

//go:embed templates/*.json
var templates embed.FS

// An Artifact is one generated file.
type Artifact struct {
	// Name is the file name at the Lexicon root.
	Name string
	// Data is the exact content of the file.
	Data []byte
}

// Generate checks the Lexicon root fsys in Documented mode and, when
// the check has no error finding, builds the files derived from it,
// sorted by name. It writes nothing. The findings of the check are
// always returned; artifacts is nil when one of them is an error. The
// error is non-nil only when the check or the generation could not
// complete, as for [Checker.Check].
func (c *Checker) Generate(ctx context.Context, fsys fs.FS, limits schema.Limits) (artifacts []Artifact, findings []Finding, err error) {
	r, src, err := c.check(ctx, fsys, Options{Mode: Documented, Limits: limits})
	if err != nil {
		return nil, nil, err
	}
	for _, f := range r.findings {
		if f.Severity == "error" {
			return nil, r.findings, nil
		}
	}
	artifacts, err = r.generate(src)
	if err != nil {
		return nil, nil, err
	}
	return artifacts, r.findings, nil
}

// generate builds every artifact from sources without error findings.
func (r *run) generate(src *source) ([]Artifact, error) {
	types, err := collectTypes(src)
	if err != nil {
		return nil, err
	}
	meta := moduleMeta(src)
	props := r.propertyIndex(src)
	if r.stopped() {
		return nil, r.err
	}
	docs := []struct {
		name string
		doc  any
	}{
		{registryFile, jsonObject{
			{"metadata", generatedMetadata(meta, lexiconSchemaFile,
				"Combined registry of the OSIRIS JSON Lexicon type definitions.")},
			{"types", registryTypes(types)},
		}},
		{resourcesFile, jsonObject{
			{"metadata", generatedMetadata(meta, "",
				"Index of the OSIRIS JSON Lexicon resource types.")},
			{"kind", "resource"},
			{"types", resourceIndex(types)},
		}},
		{propertiesFile, jsonObject{
			{"metadata", generatedMetadata(meta, propertiesSchemaFile,
				"Index of the OSIRIS JSON Lexicon property definitions and declarations.")},
			{"properties", props},
		}},
		{logSchemaFile, r.logSchema},
	}
	var out []Artifact
	for _, d := range docs {
		data, err := encode(d.doc)
		if err != nil {
			return nil, fmt.Errorf("lexicon: generate %s: %w", d.name, err)
		}
		out = append(out, Artifact{Name: d.name, Data: data})
	}
	for _, name := range []string{lexiconSchemaFile, propertiesSchemaFile} {
		data, err := templates.ReadFile(path.Join("templates", name))
		if err != nil {
			return nil, fmt.Errorf("lexicon: generate %s: %w", name, err)
		}
		out = append(out, Artifact{Name: name, Data: data})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, r.verify(out)
}

// verify validates the generated indexes against their generated
// schemas. A failure is a defect of the generator, not of the sources.
func (r *run) verify(artifacts []Artifact) error {
	data := make(map[string][]byte)
	for _, a := range artifacts {
		data[a.Name] = a.Data
	}
	for index, sch := range map[string]string{
		registryFile:   lexiconSchemaFile,
		propertiesFile: propertiesSchemaFile,
	} {
		s, err := schema.Compile(data[sch])
		if err != nil {
			return fmt.Errorf("lexicon: generated %s: %w", sch, err)
		}
		doc, err := schema.Decode(data[index])
		if err != nil {
			return fmt.Errorf("lexicon: generated %s: %w", index, err)
		}
		errs := r.validate(s, doc)
		if r.stopped() {
			return r.err
		}
		if len(errs) > 0 {
			return fmt.Errorf("lexicon: generated %s fails %s at %s: %s",
				index, sch, errs[0].InstanceLocation, describe(errs[0]))
		}
	}
	return nil
}

// moduleMeta returns the metadata of the first module, which the check
// verified to agree with every other module.
func moduleMeta(src *source) map[string]any {
	for _, cat := range src.categories {
		for _, f := range cat.modules {
			return object(object(f.doc)["metadata"])
		}
	}
	return nil
}

// generatedMetadata returns the metadata of a generated index: the
// contract members its sources share, and the schema that validates
// the index, if it has one.
func generatedMetadata(meta map[string]any, schemaFile, description string) jsonObject {
	var out jsonObject
	for _, name := range []string{"contract", "version", "status",
		"specification_version", "introduced"} {
		out = append(out, member{name, meta[name]})
	}
	if schemaFile != "" {
		out = append(out, member{"schema_file", schemaFile},
			member{"schema_dialect", dialect})
	}
	return append(out, member{"description", description +
		" Generated from the Lexicon sources; do not edit."},
		member{"generated_by", generatedBy})
}

// A typeDef is one type definition with its location. members holds
// the authored members in source order.
type typeDef struct {
	category string // directory under resources/
	module   string // the module's "category" member
	src      sourceRef
	kind     string
	typ      string
	members  []rawMember
}

// A sourceRef locates a value in a source file.
type sourceRef struct {
	File    string `json:"file"`
	Pointer string `json:"pointer"`
}

// collectTypes returns every module entry, sorted by kind and type.
func collectTypes(src *source) ([]typeDef, error) {
	var out []typeDef
	for _, cat := range src.categories {
		for _, f := range cat.modules {
			var doc map[string]json.RawMessage
			var entries []json.RawMessage
			if err := json.Unmarshal(f.data, &doc); err != nil {
				return nil, fmt.Errorf("lexicon: %s: %w", f.path, err)
			}
			if err := json.Unmarshal(doc["resources"], &entries); err != nil {
				return nil, fmt.Errorf("lexicon: %s: %w", f.path, err)
			}
			module, _ := str(object(f.doc)["category"])
			decoded, _ := object(f.doc)["resources"].([]any)
			for i, raw := range entries {
				members, err := rawMembers(raw)
				if err != nil {
					return nil, fmt.Errorf("lexicon: %s: %w", f.path, err)
				}
				kind, _ := str(object(decoded[i])["kind"])
				typ, _ := str(object(decoded[i])["type"])
				out = append(out, typeDef{category: cat.name, module: module,
					src:  sourceRef{f.path, ptr("resources", i)},
					kind: kind, typ: typ, members: members})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].kind != out[j].kind {
			return out[i].kind < out[j].kind
		}
		return out[i].typ < out[j].typ
	})
	return out, nil
}

// Members the registry adds to a type definition. checkEntry rejects
// an entry that uses one of them.
var registryMembers = []string{"category", "module", "source"}

// registryTypes returns the registry.json entries: kind and type, the
// members the registry adds, then the authored members in source order.
func registryTypes(types []typeDef) []jsonObject {
	out := make([]jsonObject, 0, len(types))
	for _, t := range types {
		e := jsonObject{{"kind", t.kind}, {"type", t.typ},
			{"category", t.category}, {"module", t.module}, {"source", t.src}}
		for _, m := range t.members {
			if m.name != "kind" && m.name != "type" {
				e = append(e, member{m.name, m.value})
			}
		}
		out = append(out, e)
	}
	return out
}

// resourceIndex returns the resources.json entries.
func resourceIndex(types []typeDef) []jsonObject {
	out := []jsonObject{}
	for _, t := range types {
		if t.kind != "resource" {
			continue
		}
		e := jsonObject{{"type", t.typ}}
		for _, name := range []string{"title", "approval_status", "domains"} {
			for _, m := range t.members {
				if m.name == name {
					e = append(e, member{name, m.value})
				}
			}
		}
		out = append(out, append(e, member{"category", t.category},
			member{"module", t.module}, member{"source", t.src}))
	}
	return out
}

// A rawMember is an object member with its value as written.
type rawMember struct {
	name  string
	value json.RawMessage
}

// rawMembers returns the members of the JSON object data in source
// order.
func rawMembers(data []byte) ([]rawMember, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil { // the opening brace
		return nil, err
	}
	var out []rawMember
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		name, ok := tok.(string)
		if !ok {
			return nil, fmt.Errorf("member name expected")
		}
		m := rawMember{name: name}
		if err := dec.Decode(&m.value); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// A member is one member of an jsonObject.
type member struct {
	name  string
	value any
}

// An jsonObject is a JSON object that keeps the order of its members.
type jsonObject []member

// MarshalJSON encodes o with its members in order.
func (o jsonObject) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, m := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		for j, v := range []any{m.name, m.value} {
			if j > 0 {
				b.WriteByte(':')
			}
			enc := json.NewEncoder(&b)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(v); err != nil {
				return nil, err
			}
		}
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// encode returns v as an indented JSON file ending in a newline.
func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// ordered returns m as an object with the members named in first, when
// present, before the others in sorted order.
func ordered(m map[string]any, first ...string) jsonObject {
	var out jsonObject
	done := make(map[string]bool)
	for _, k := range append(first, sortedKeys(m)...) {
		if v, ok := m[k]; ok && !done[k] {
			done[k] = true
			out = append(out, member{k, v})
		}
	}
	return out
}
