// Package schema implements Level 1 structural validation of OSIRIS
// JSON documents and of the OSIRIS JSON taxonomy schemas: a JSON Schema
// Draft 2020-12 evaluator, written with the standard library only, for
// the keyword subset the OSIRIS JSON schemas and the Draft 2020-12
// meta-schemas use.
//
// The evaluator is deliberately closed. Compilation rejects any keyword
// format or reference form it does not implement, so a future schema
// change can never be silently ignored; the schema must be supported
// here first. Supported keywords:
//
//	core:        $schema, $id and $vocabulary (resource root only),
//	             $ref and $dynamicRef (a JSON Pointer fragment, or the
//	             name of a $dynamicAnchor, in the same or another
//	             registered resource), $dynamicAnchor, $defs, $comment
//	applicators: allOf, anyOf, oneOf, not, if, then, else, properties,
//	             additionalProperties, items, propertyNames
//	validation:  type, enum, const, minimum, exclusiveMinimum, maximum,
//	             minLength, pattern, minItems, uniqueItems, required
//	format:      date-time (RFC 3339), uri and uri-reference (RFC
//	             3986), ipv4 (RFC 2673), ipv6 (RFC 4291), regex (Go
//	             RE2 syntax), asserted
//	annotations: title, description, default, examples, deprecated,
//	             readOnly, writeOnly, x_osiris_unit,
//	             x_osiris_suggested_values, x_osiris_replacement
//
// A schema made of one document is compiled with [Compile]. Schemas
// that reference each other are registered with a [Compiler] and
// compiled from an entry reference such as
// "https://example.com/a.json#/$defs/b". Compilation never reads
// files or contacts the network: a reference resolves only against
// resources registered with the Compiler. Every reference of every
// registered resource is resolved at compile time, including
// references in unused $defs. A reference cycle that would evaluate
// the same instance value forever is rejected: a static cycle in any
// registered schema, and a cycle through a $dynamicRef to an anchor
// in a dynamic scope reachable from the entry (see cycles.go).
//
// Once every resource compiles, each one is validated against the
// official Draft 2020-12 meta-schema and vocabulary meta-schemas,
// embedded unmodified (see metaschema/SOURCE.md). A schema that uses
// only supported keywords can still be invalid, for example a
// $dynamicAnchor name that is not an identifier or a "required" list
// with duplicates. Such a schema is rejected with ErrMetaSchema, and
// CompileError.MetaErrors keeps every failed assertion of the first
// resource that does not conform.
//
// Compilation errors are [*CompileError] values whose category is one
// of [ErrInvalidSchema], [ErrUnsupported], [ErrUnresolvedRef],
// [ErrRefCycle] or [ErrMetaSchema], tested with [errors.Is].
//
// Conformance is verified against the official JSON Schema Test Suite
// in testdata. Patterns use Go RE2 syntax; a pattern RE2 cannot compile
// is rejected at compile time. The regex format asserts RE2 syntax
// too, not ECMA-262: lookaround and backreferences are rejected.
package schema

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
)

// Dialect is the only JSON Schema dialect the evaluator accepts.
const Dialect = "https://json-schema.org/draft/2020-12/schema"

// ErrUnsupported is the category of compile errors for schemas that
// use a keyword, format or reference form outside the supported subset.
var ErrUnsupported = errors.New("unsupported schema feature")

// ErrInvalidSchema is the category of compile errors for malformed
// schemas.
var ErrInvalidSchema = errors.New("invalid schema")

// ErrUnresolvedRef is the category of compile errors for a $ref whose
// target is not a registered resource or does not exist in it.
var ErrUnresolvedRef = errors.New("unresolved schema reference")

// ErrMetaSchema is the category of compile errors for a schema that
// compiles with the supported subset but does not conform to the
// Draft 2020-12 meta-schema.
var ErrMetaSchema = errors.New("schema does not conform to the Draft 2020-12 meta-schema")

// A CompileError reports why a schema could not be compiled. It never
// contains instance data; Detail holds schema text only.
type CompileError struct {
	// Err is the category: ErrInvalidSchema, ErrUnsupported,
	// ErrUnresolvedRef, ErrRefCycle or ErrMetaSchema.
	Err error
	// Resource is the URI the schema resource was registered under,
	// or "" for a document compiled with [Compile].
	Resource string
	// Location is the JSON Pointer of the offending schema within
	// the resource.
	Location string
	// Keyword is the offending keyword, if any.
	Keyword string
	// Detail describes the problem.
	Detail string
	// MetaErrors holds every failed meta-schema assertion for
	// ErrMetaSchema, in evaluation order. In each, InstanceLocation
	// is the JSON Pointer within Resource, and SchemaResource and
	// KeywordLocation locate the meta-schema keyword. Location is
	// the InstanceLocation of the first one.
	MetaErrors []Error
}

func (e *CompileError) Error() string {
	s := e.Err.Error()
	if e.Detail != "" {
		s += ": " + e.Detail
	}
	where := e.Location
	if e.Keyword != "" {
		where = loc(where, e.Keyword)
	}
	return s + " at " + e.Resource + displayLoc(where)
}

// Unwrap returns the error category.
func (e *CompileError) Unwrap() error { return e.Err }

// A Schema is a compiled schema. It is immutable and safe for
// concurrent use.
type Schema struct {
	root *node
}

// node is one compiled schema object or boolean schema.
type node struct {
	res *resource // resource holding this schema
	loc string    // JSON Pointer of this schema within res

	boolean *bool // set for true/false schemas

	types         []string
	enum          []any
	hasConst      bool
	constVal      any
	minimum       *bound
	exclMinimum   *bound
	maximum       *bound
	minLength     int
	hasMinLength  bool
	pattern       *regexp.Regexp
	patternSrc    string
	format        string
	minItems      int
	hasMinItems   bool
	uniqueItems   bool
	required      []string
	properties    map[string]*node
	propNames     []string // sorted keys of properties
	additional    *node
	items         *node
	propertyNames *node
	allOf         []*node
	anyOf         []*node
	oneOf         []*node
	not           *node
	ifN           *node
	thenN         *node
	elseN         *node

	hasRef bool   // the schema has a $ref, possibly ""
	ref    string // raw $ref value
	target *node  // resolved $ref target, set after compilation

	hasDynRef bool   // the schema has a $dynamicRef
	dynRef    string // raw $dynamicRef value
	// dynTarget is the initial $dynamicRef target. When the
	// reference names a $dynamicAnchor, dynName is that name and
	// evaluation uses the outermost resource in the dynamic scope
	// that defines it.
	dynTarget *node
	dynName   string
}

// bound is a minimum or maximum: the schema text and its canonical
// decimal form.
type bound struct {
	src string
	num string
}

var annotationKeywords = map[string]bool{
	"$comment": true, "title": true, "description": true,
	"default": true, "examples": true, "deprecated": true,
	"readOnly": true, "writeOnly": true,
	// OSIRIS JSON taxonomy annotations. They never affect validity.
	"x_osiris_unit": true, "x_osiris_suggested_values": true,
	"x_osiris_replacement": true,
}

var supportedFormats = map[string]bool{
	"date-time": true, "uri": true, "uri-reference": true,
	"ipv4": true, "ipv6": true, "regex": true,
}

var typeNames = map[string]bool{
	"null": true, "boolean": true, "object": true, "array": true,
	"number": true, "integer": true, "string": true,
}

// Compile compiles a single schema document. The document must
// declare the Draft 2020-12 dialect or no dialect at all, and may
// reference only itself.
func Compile(data []byte) (*Schema, error) {
	c := NewCompiler()
	if err := c.AddResource("", data); err != nil {
		return nil, err
	}
	return c.Compile("")
}

// compileState holds the state of one Compiler.Compile call.
type compileState struct {
	byKey   map[string]*resource // registration URIs and root $id aliases
	nodes   map[nodeKey]*node
	refs    []*node // nodes whose $ref awaits resolution
	dynRefs []*node // nodes whose $dynamicRef awaits resolution
}

type nodeKey struct {
	res *resource
	loc string
}

// compile compiles the schema v found at loc in resource r.
func (st *compileState) compile(r *resource, v any, ptr string) (*node, error) {
	if n, ok := st.nodes[nodeKey{r, ptr}]; ok {
		return n, nil
	}
	n := &node{res: r, loc: ptr}
	st.nodes[nodeKey{r, ptr}] = n
	switch s := v.(type) {
	case bool:
		n.boolean = &s
		return n, nil
	case map[string]any:
		if err := st.compileObject(n, s); err != nil {
			return nil, err
		}
		return n, nil
	}
	return nil, n.errorf(ErrInvalidSchema, "",
		"schema must be an object or boolean")
}

// rootOnlyKeywords may appear only at a resource root. Below the root
// they would start an embedded resource, which is not supported.
var rootOnlyKeywords = []string{"$id", "$schema", "$vocabulary"}

func (st *compileState) compileObject(n *node, s map[string]any) error {
	if n.loc != "" {
		// Checked before any subschema compiles, so anchors of an
		// embedded resource are never registered in this one.
		for _, k := range rootOnlyKeywords {
			if _, ok := s[k]; ok {
				return n.errorf(ErrUnsupported, k, "%s below the resource root", k)
			}
		}
	}
	keys := make([]string, 0, len(s))
	for k := range s {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := st.compileKeyword(n, k, s[k]); err != nil {
			return err
		}
	}
	return nil
}

// compileKeyword compiles keyword k with value v into n. Core keywords
// and applicators are handled here, assertions in [compileAssertion].
func (st *compileState) compileKeyword(n *node, k string, v any) error {
	kloc := loc(n.loc, k)
	switch k {
	case "$schema", "$id":
		return nil // root only, checked when the resource is registered
	case "$vocabulary":
		return compileVocabulary(n, v) // root only
	case "$dynamicAnchor":
		return compileDynamicAnchor(n, v)
	case "$dynamicRef":
		r, ok := v.(string)
		if !ok {
			return n.badKeyword(k)
		}
		n.hasDynRef, n.dynRef = true, r
		st.dynRefs = append(st.dynRefs, n)
		return nil
	case "$defs":
		return st.compileMap(n, k, v, discardNode)
	case "$ref":
		r, ok := v.(string)
		if !ok {
			return n.badKeyword(k)
		}
		n.hasRef, n.ref = true, r
		st.refs = append(st.refs, n)
		return nil
	case "properties":
		return st.compileProperties(n, v)
	case "allOf", "anyOf", "oneOf":
		return st.compileList(n, k, v)
	case "additionalProperties", "items", "propertyNames", "not",
		"if", "then", "else":
		return st.compileSubschema(n, k, v, kloc)
	}
	if annotationKeywords[k] {
		return nil
	}
	return compileAssertion(n, k, v)
}

// discardNode is the add callback for $defs: definitions are compiled
// for error checking and reached later through $ref, so nothing links
// them to the parent node.
func discardNode(string, *node) {
	// Intentionally empty, see the doc comment.
}

// compileSubschema compiles an applicator keyword whose value is a
// single schema.
func (st *compileState) compileSubschema(n *node, k string, v any, kloc string) error {
	sub, err := st.compile(n.res, v, kloc)
	if err != nil {
		return err
	}
	switch k {
	case "additionalProperties":
		n.additional = sub
	case "items":
		n.items = sub
	case "propertyNames":
		n.propertyNames = sub
	case "not":
		n.not = sub
	case "if":
		n.ifN = sub
	case "then":
		n.thenN = sub
	case "else":
		n.elseN = sub
	}
	return nil
}

func (st *compileState) compileProperties(n *node, v any) error {
	n.properties = make(map[string]*node)
	err := st.compileMap(n, "properties", v, func(name string, sub *node) {
		n.properties[name] = sub
		n.propNames = append(n.propNames, name)
	})
	sort.Strings(n.propNames)
	return err
}

// compileList compiles allOf, anyOf or oneOf: a non-empty array of
// schemas.
func (st *compileState) compileList(n *node, k string, v any) error {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return n.badKeyword(k)
	}
	subs := make([]*node, 0, len(arr))
	for i, sub := range arr {
		sn, err := st.compile(n.res, sub, loc(loc(n.loc, k), fmt.Sprint(i)))
		if err != nil {
			return err
		}
		subs = append(subs, sn)
	}
	switch k {
	case "allOf":
		n.allOf = subs
	case "anyOf":
		n.anyOf = subs
	case "oneOf":
		n.oneOf = subs
	}
	return nil
}

// compileAssertion compiles an assertion keyword into n and rejects any
// keyword outside the supported subset.
func compileAssertion(n *node, k string, v any) error {
	var err error
	switch k {
	case "type":
		n.types, err = typesOf(n, v)
	case "enum":
		arr, ok := v.([]any)
		if !ok {
			return n.badKeyword(k)
		}
		n.enum = arr
	case "const":
		n.hasConst, n.constVal = true, v
	case "minimum":
		n.minimum, err = boundOf(n, k, v)
	case "exclusiveMinimum":
		n.exclMinimum, err = boundOf(n, k, v)
	case "maximum":
		n.maximum, err = boundOf(n, k, v)
	case "minLength":
		n.minLength, err = nonNegInt(n, k, v)
		n.hasMinLength = true
	case "minItems":
		n.minItems, err = nonNegInt(n, k, v)
		n.hasMinItems = true
	case "pattern":
		err = compilePattern(n, v)
	case "format":
		err = compileFormat(n, v)
	case "uniqueItems":
		b, ok := v.(bool)
		if !ok {
			return n.badKeyword(k)
		}
		n.uniqueItems = b
	case "required":
		n.required, err = stringSet(n, k, v)
	default:
		err = n.errorf(ErrUnsupported, k, "keyword %q", k)
	}
	return err
}

// compileVocabulary checks a $vocabulary object: a map from
// vocabulary URI to whether the vocabulary is required. A required
// vocabulary outside Draft 2020-12 cannot be honored and is rejected.
func compileVocabulary(n *node, v any) error {
	m, ok := v.(map[string]any)
	if !ok {
		return n.badKeyword("$vocabulary")
	}
	for _, uri := range sortedKeys(m) {
		required, ok := m[uri].(bool)
		if !ok {
			return n.badKeyword("$vocabulary")
		}
		if required && !knownVocabularies[uri] {
			return n.errorf(ErrUnsupported, "$vocabulary",
				"required vocabulary %q", uri)
		}
	}
	return nil
}

// compileDynamicAnchor registers the $dynamicAnchor name of n in its
// resource. The name syntax is checked by the meta-schema.
func compileDynamicAnchor(n *node, v any) error {
	name, ok := v.(string)
	if !ok || name == "" {
		return n.badKeyword("$dynamicAnchor")
	}
	if _, dup := n.res.dynAnchors[name]; dup {
		return n.errorf(ErrInvalidSchema, "$dynamicAnchor",
			"anchor %q defined twice in the resource", name)
	}
	n.res.dynAnchors[name] = n
	return nil
}

func compilePattern(n *node, v any) error {
	src, ok := v.(string)
	if !ok {
		return n.badKeyword("pattern")
	}
	re, err := regexp.Compile(src)
	if err != nil {
		return n.errorf(ErrUnsupported, "pattern",
			"pattern is not RE2 compatible")
	}
	n.patternSrc, n.pattern = src, re
	return nil
}

func compileFormat(n *node, v any) error {
	f, ok := v.(string)
	if !ok {
		return n.badKeyword("format")
	}
	if !supportedFormats[f] {
		return n.errorf(ErrUnsupported, "format", "format %q", f)
	}
	n.format = f
	return nil
}

func (st *compileState) compileMap(n *node, k string, v any, add func(string, *node)) error {
	m, ok := v.(map[string]any)
	if !ok {
		return n.errorf(ErrInvalidSchema, k, "%q must be an object", k)
	}
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	kloc := loc(n.loc, k)
	for _, name := range names {
		sub, err := st.compile(n.res, m[name], loc(kloc, name))
		if err != nil {
			return err
		}
		add(name, sub)
	}
	return nil
}

func typesOf(n *node, v any) ([]string, error) {
	switch t := v.(type) {
	case string:
		if !typeNames[t] {
			return nil, n.badKeyword("type")
		}
		return []string{t}, nil
	case []any:
		out := make([]string, 0, len(t))
		for _, e := range t {
			s, ok := e.(string)
			if !ok || !typeNames[s] {
				return nil, n.badKeyword("type")
			}
			out = append(out, s)
		}
		return out, nil
	}
	return nil, n.badKeyword("type")
}

func boundOf(n *node, k string, v any) (*bound, error) {
	num, ok := v.(json.Number)
	if !ok {
		return nil, n.badKeyword(k)
	}
	return &bound{src: string(num), num: canonicalNumber(string(num))}, nil
}

func nonNegInt(n *node, k string, v any) (int, error) {
	num, ok := v.(json.Number)
	if !ok || !isInteger(num) {
		return 0, n.badKeyword(k)
	}
	f, err := num.Float64()
	if err != nil || f < 0 || f > 1<<31 {
		return 0, n.badKeyword(k)
	}
	return int(f), nil
}

func stringSet(n *node, k string, v any) ([]string, error) {
	arr, ok := v.([]any)
	if !ok {
		return nil, n.badKeyword(k)
	}
	out := make([]string, 0, len(arr))
	for _, e := range arr {
		s, ok := e.(string)
		if !ok {
			return nil, n.badKeyword(k)
		}
		out = append(out, s)
	}
	return out, nil
}

// errorf returns a CompileError of category cat for keyword k of n.
func (n *node) errorf(cat error, k, format string, args ...any) error {
	return &CompileError{Err: cat, Resource: n.res.uri, Location: n.loc,
		Keyword: k, Detail: fmt.Sprintf(format, args...)}
}

func (n *node) badKeyword(k string) error {
	return n.errorf(ErrInvalidSchema, k, "malformed %q", k)
}

func displayLoc(l string) string {
	if l == "" {
		return "#"
	}
	return "#" + l
}
