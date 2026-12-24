// OSIRIS JSON SDK - naming schema checks.
//
// checkNaming compiles every naming/*.json schema from its root and,
// where defined, from #/$defs/proposals, all registered together so a
// sibling reference such as "properties.json" resolves offline against
// the file's own path. A schema that fails is reported and left out,
// and the remaining schemas are compiled again, so one broken file
// disables only itself and the files that reference it.
//
// It then prepares, for each resource category, the naming checks its
// properties are held to:
//
//   - the documented check is the root of
//     naming/resources.properties.<category>.json when the category has
//     one, otherwise the root of naming/properties.json
//   - the draft checks are #/$defs/proposals of that schema, or its
//     root when it has none, together with #/$defs/proposals of
//     naming/properties.json, so shared proposals such as preferred
//     spellings also apply to categories with their own schema
//   - defined names are the "properties" of naming/properties.json and,
//     in the category schema, its "properties" and the "properties" of
//     "$defs"/<category> and of "$defs"/proposals
//
// checkRedundancy then reports property definitions that repeat or
// contradict each other across these schemas.
//
// checkValue applies these checks to one value: Documented reports a
// value that fails the documented check but passes every draft check as
// a warning, Draft requires every draft check to pass.

package lexicon

import (
	"errors"
	"sort"
	"strings"

	"go.osirisjson.org/sdk/internal/schema"
)

// fileScheme prefixes the registration URI of a source file.
const fileScheme = "file:///"

// proposalsPtr locates the proposal check in a naming schema.
const proposalsPtr = "/$defs/proposals"

// naming holds the compiled naming schemas of one Check call.
type naming struct {
	types      *schema.Schema            // resource type naming, nil if unusable
	categories map[string]*categoryNames // by category name
	docs       map[string]any            // compiled naming documents by path
}

// A schemaRef locates a schema in a naming document.
type schemaRef struct {
	file string
	ptr  string // JSON Pointer, "" for the root
}

// categoryNames are the naming checks for one resource category.
type categoryNames struct {
	documented *schema.Schema   // nil if unusable
	draft      []*schema.Schema // nil if there is no proposal check
	docRef     schemaRef        // location of documented
	draftRefs  []schemaRef      // locations of draft
	defined    map[string]bool  // nil if the sources are unusable
}

// checkNaming compiles the naming schemas and records them in r.names.
func (r *run) checkNaming(src *source) {
	r.names = &naming{categories: make(map[string]*categoryNames),
		docs: make(map[string]any)}
	active := make(map[string]*file)
	for _, p := range sortedFiles(src.naming) {
		f := src.naming[p]
		if !f.decoded {
			continue
		}
		if object(f.doc)["$schema"] == nil {
			r.report("T-SCH-006", p, "",
				"naming schema must be an object that declares $schema")
		}
		active[p] = f
	}
	compiled := r.compileNaming(active)
	for p, f := range active {
		r.names.docs[p] = f.doc
	}
	r.names.types = compiled[fileScheme+resourceNaming]
	if r.opts.Mode == Draft {
		if s := compiled[fileScheme+resourceNaming+"#"+proposalsPtr]; s != nil {
			r.names.types = s
		}
	}
	shared := object(r.names.docs[sharedNaming])
	for _, cat := range src.categories {
		fn := &categoryNames{defined: make(map[string]bool)}
		r.names.categories[cat.name] = fn
		p := "naming/resources.properties." + cat.name + ".json"
		if src.naming[p] == nil {
			p = sharedNaming
		}
		if _, ok := active[p]; !ok {
			fn.defined = nil // the category schema is reported and unusable
			continue
		}
		fn.docRef = schemaRef{p, ""}
		fn.documented = compiled[fileScheme+p]
		var refs []schemaRef
		if hasProposals(active[p]) {
			refs = append(refs, schemaRef{p, proposalsPtr})
		}
		if p != sharedNaming && hasProposals(active[sharedNaming]) {
			if len(refs) == 0 {
				refs = append(refs, fn.docRef)
			}
			refs = append(refs, schemaRef{sharedNaming, proposalsPtr})
		}
		for _, ref := range refs {
			s := compiled[ref.uri()]
			if s == nil {
				refs = nil
				break
			}
			fn.draft = append(fn.draft, s)
		}
		fn.draftRefs = refs
		if len(refs) == 0 {
			fn.draft = nil
		}
		if shared == nil {
			fn.defined = nil
			continue
		}
		addKeys(fn.defined, object(shared["properties"]))
		if famDoc := object(r.names.docs[p]); p != sharedNaming {
			defs := object(famDoc["$defs"])
			addKeys(fn.defined, object(famDoc["properties"]))
			addKeys(fn.defined, object(object(defs[cat.name])["properties"]))
			addKeys(fn.defined, object(object(defs["proposals"])["properties"]))
		}
	}
	r.checkRedundancy(src)
}

// compileNaming compiles every entry of the files in active and returns
// the schemas by entry reference. A file whose compilation fails is
// reported, removed from active, and the rest are compiled again.
func (r *run) compileNaming(active map[string]*file) map[string]*schema.Schema {
	for {
		c := schema.NewCompiler()
		paths := sortedFiles(active)
		for _, p := range paths {
			// Decoding already succeeded and paths are unique, so
			// registration cannot fail.
			_ = c.AddResource(fileScheme+p, active[p].data)
		}
		compiled := make(map[string]*schema.Schema)
		failed := ""
	compile:
		for _, p := range paths {
			for _, entry := range namingEntries(active[p]) {
				s, err := c.Compile(entry)
				if err != nil {
					r.compileError(err, p, "")
					failed = p
					var ce *schema.CompileError
					if errors.As(err, &ce) && ce.Resource != "" {
						failed = schemaName(ce.Resource, p)
					}
					break compile
				}
				compiled[entry] = s
			}
		}
		if failed == "" {
			return compiled
		}
		delete(active, failed)
	}
}

// uri returns the entry reference of ref.
func (ref schemaRef) uri() string {
	if ref.ptr == "" {
		return fileScheme + ref.file
	}
	return fileScheme + ref.file + "#" + ref.ptr
}

// hasProposals reports whether naming file f defines #/$defs/proposals.
func hasProposals(f *file) bool {
	if f == nil {
		return false
	}
	_, ok := object(object(f.doc)["$defs"])["proposals"]
	return ok
}

// namingEntries returns the entry references of naming file f: its root
// and, when defined, #/$defs/proposals.
func namingEntries(f *file) []string {
	entries := []string{fileScheme + f.path}
	if hasProposals(f) {
		entries = append(entries, fileScheme+f.path+"#"+proposalsPtr)
	}
	return entries
}

// checkValue checks v, a property value or properties object at
// pointer at in file, against the naming checks of fn. strip is the
// instance pointer prefix that does not exist in the source, such as
// "/<key>" when v wraps a single example value as {"<key>": value}.
func (r *run) checkValue(fn *categoryNames, file, at, strip string, v any) {
	if fn == nil || fn.documented == nil {
		return
	}
	checks := []*schema.Schema{fn.documented}
	if r.opts.Mode == Draft && fn.draft != nil {
		checks = fn.draft
	}
	if r.opts.Mode == Documented {
		errs := r.validate(fn.documented, v)
		if len(errs) == 0 {
			return
		}
		if fn.draft != nil && r.passesAll(fn.draft, v) {
			r.report("T-NAM-002", file, at,
				"value passes only the proposed naming definition")
			return
		}
	}
	for _, s := range checks {
		for _, e := range r.validate(s, v) {
			p := at // the value itself or an enclosing wrapper failed
			if rest, ok := strings.CutPrefix(e.InstanceLocation, strip); ok {
				p = at + rest
			}
			r.schemaError("T-NAM-003", file, p, "", e)
		}
	}
}

// passesAll reports whether v passes every schema of checks.
func (r *run) passesAll(checks []*schema.Schema, v any) bool {
	for _, s := range checks {
		if len(r.validate(s, v)) != 0 || r.stopped() {
			return false
		}
	}
	return true
}

// schemaError reports schema evaluation error e at pointer at in file.
// prefix locates the schema in file when it was compiled on its own.
func (r *run) schemaError(code, file, at, prefix string, e schema.Error) {
	sch, loc := schemaName(e.SchemaResource, file), e.KeywordLocation
	if e.SchemaResource == "" {
		loc = prefix + loc
	}
	r.add(Finding{Code: code, File: file, Pointer: at, Schema: sch,
		SchemaLocation: loc, Message: describe(e)})
}

// compileError reports err, from compiling a schema of file, as T-SCH
// findings. prefix locates the schema in file when it was compiled on
// its own.
func (r *run) compileError(err error, file, prefix string) {
	var ce *schema.CompileError
	if !errors.As(err, &ce) {
		r.report("T-SCH-001", file, prefix, err.Error())
		return
	}
	if ce.Resource != "" {
		file = schemaName(ce.Resource, file)
	}
	code := compileCode(ce.Err)
	if code == "T-SCH-005" {
		for _, e := range ce.MetaErrors {
			r.add(Finding{Code: code, File: file,
				Pointer: prefix + e.InstanceLocation, Schema: e.SchemaResource,
				SchemaLocation: e.KeywordLocation, Message: describe(e)})
		}
		return
	}
	at := ce.Location
	if ce.Keyword != "" {
		at += "/" + escape(ce.Keyword)
	}
	msg := ce.Err.Error()
	if ce.Detail != "" {
		msg += ": " + ce.Detail
	}
	r.report(code, file, prefix+at, msg)
}

// schemaName returns the Finding.Schema value for a registration URI.
// A schema compiled on its own (uri "") belongs to file.
func schemaName(uri, file string) string {
	switch {
	case uri == "":
		return file
	case uri == coreURI:
		return CoreSchema
	case strings.HasPrefix(uri, fileScheme):
		return strings.TrimPrefix(uri, fileScheme)
	}
	return uri
}

// describe returns a message for a failed schema assertion. It holds
// schema text only, never the instance value.
func describe(e schema.Error) string {
	switch e.Keyword {
	case "required":
		return "missing required property " + quote(e.Detail)
	case "type":
		return "value must be of type " + e.Detail
	case "format":
		return "value is not a valid " + e.Detail
	case "pattern":
		return "value does not match the pattern " + e.Detail
	case "false":
		return "value is not allowed here"
	case "propertyNames":
		return "member name fails the property name rule"
	case "oneOf":
		if e.Detail == "multiple" {
			return "value matches more than one oneOf branch"
		}
		return "value matches no oneOf branch"
	}
	if e.Detail != "" {
		return "value fails " + e.Keyword + " " + e.Detail
	}
	return "value fails " + e.Keyword
}

// quote returns s in double quotes.
func quote(s string) string { return `"` + s + `"` }

// addKeys adds the keys of m to set.
func addKeys(set map[string]bool, m map[string]any) {
	for k := range m {
		set[k] = true
	}
}

// sortedFiles returns the paths of m in sorted order.
func sortedFiles(m map[string]*file) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
