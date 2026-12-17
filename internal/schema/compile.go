// Package schema implements Level 1 structural validation of OSIRIS
// JSON documents: a JSON Schema Draft 2020-12 evaluator, written with
// the standard library only, for the keyword subset the OSIRIS JSON
// schemas use.
//
// The evaluator is deliberately closed. [Compile] rejects any keyword,
// format or reference form it does not implement, so a future schema
// change can never be silently ignored; the schema must be supported
// here first. Supported keywords:
//
//	core:        $schema (root), $id (root), $ref (same document),
//	             $defs, $comment
//	applicators: allOf, if, then, else, properties,
//	             additionalProperties, items, propertyNames
//	validation:  type, enum, const, minLength, pattern, minItems,
//	             uniqueItems, required
//	format:      date-time (RFC 3339), uri (RFC 3986), asserted
//	annotations: title, description, default, examples, deprecated,
//	             readOnly, writeOnly
//
// Conformance is verified against the official JSON Schema Test Suite
// in testdata. Patterns use Go RE2 syntax; a pattern RE2 cannot compile
// is rejected at Compile time.
package schema

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Dialect is the only JSON Schema dialect the evaluator accepts.
const Dialect = "https://json-schema.org/draft/2020-12/schema"

// ErrUnsupported is wrapped by Compile errors for schemas that use a
// keyword, format or reference form outside the supported subset.
var ErrUnsupported = errors.New("unsupported schema feature")

// ErrInvalidSchema is wrapped by Compile errors for malformed schemas.
var ErrInvalidSchema = errors.New("invalid schema")

// A Schema is a compiled schema. It is immutable and safe for
// concurrent use.
type Schema struct {
	root *node
}

// node is one compiled schema object or boolean schema.
type node struct {
	loc string // JSON Pointer of this schema within the document

	boolean *bool // set for true/false schemas

	types         []string
	enum          []any
	hasConst      bool
	constVal      any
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
	ifN           *node
	thenN         *node
	elseN         *node

	ref    string // raw $ref value
	refLoc string // resolved JSON Pointer target
	target *node  // resolved target, set after compilation
}

var annotationKeywords = map[string]bool{
	"$comment": true, "title": true, "description": true,
	"default": true, "examples": true, "deprecated": true,
	"readOnly": true, "writeOnly": true,
}

var supportedFormats = map[string]bool{"date-time": true, "uri": true}

var typeNames = map[string]bool{
	"null": true, "boolean": true, "object": true, "array": true,
	"number": true, "integer": true, "string": true,
}

// compiler holds per-Compile state.
type compiler struct {
	doc    any              // decoded schema document
	baseID string           // root $id without fragment, may be ""
	nodes  map[string]*node // compiled nodes by location
	refs   []*node          // nodes whose $ref awaits resolution
}

// Compile compiles a schema document. The document must declare the
// Draft 2020-12 dialect or no dialect at all.
func Compile(data []byte) (*Schema, error) {
	doc, err := Decode(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSchema, err)
	}
	return compileValue(doc)
}

// compileValue compiles an already decoded schema document.
func compileValue(doc any) (*Schema, error) {
	c := &compiler{doc: doc, nodes: make(map[string]*node)}
	if obj, ok := doc.(map[string]any); ok {
		if err := c.readRootKeywords(obj); err != nil {
			return nil, err
		}
	}
	root, err := c.compile(doc, "", true)
	if err != nil {
		return nil, err
	}
	for len(c.refs) > 0 {
		n := c.refs[0]
		c.refs = c.refs[1:]
		if err := c.resolve(n); err != nil {
			return nil, err
		}
	}
	return &Schema{root: root}, nil
}

func (c *compiler) readRootKeywords(obj map[string]any) error {
	if v, ok := obj["$schema"]; ok {
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("%w: $schema must be a string",
				ErrInvalidSchema)
		}
		if strings.TrimSuffix(s, "#") != Dialect {
			return fmt.Errorf("%w: dialect %q", ErrUnsupported, s)
		}
	}
	if v, ok := obj["$id"]; ok {
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("%w: $id must be a string", ErrInvalidSchema)
		}
		u, err := url.Parse(s)
		if err != nil || !u.IsAbs() || (u.Fragment != "" && u.Fragment != "#") {
			return fmt.Errorf("%w: root $id must be an absolute URI "+
				"without fragment", ErrUnsupported)
		}
		u.Fragment = ""
		c.baseID = u.String()
	}
	return nil
}

func (c *compiler) compile(v any, loc string, isRoot bool) (*node, error) {
	if n, ok := c.nodes[loc]; ok {
		return n, nil
	}
	n := &node{loc: loc}
	c.nodes[loc] = n
	switch s := v.(type) {
	case bool:
		n.boolean = &s
		return n, nil
	case map[string]any:
		if err := c.compileObject(n, s, isRoot); err != nil {
			return nil, err
		}
		return n, nil
	}
	return nil, fmt.Errorf("%w: schema at %q must be an object or boolean",
		ErrInvalidSchema, displayLoc(loc))
}

func (c *compiler) compileObject(n *node, s map[string]any, isRoot bool) error {
	keys := make([]string, 0, len(s))
	for k := range s {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := c.compileKeyword(n, k, s[k], isRoot); err != nil {
			return err
		}
	}
	return nil
}

// compileKeyword compiles keyword k with value v into n. Core keywords
// and applicators are handled here, assertions in [compileAssertion].
func (c *compiler) compileKeyword(n *node, k string, v any, isRoot bool) error {
	kloc := loc(n.loc, k)
	switch k {
	case "$schema", "$id":
		if !isRoot {
			return fmt.Errorf("%w: %s below the root", ErrUnsupported, k)
		}
		return nil
	case "$defs":
		return c.compileMap(v, kloc, discardNode)
	case "$ref":
		r, ok := v.(string)
		if !ok {
			return badKeyword(k, kloc)
		}
		n.ref = r
		c.refs = append(c.refs, n)
		return nil
	case "properties":
		return c.compileProperties(n, v, kloc)
	case "allOf":
		return c.compileAllOf(n, v, kloc)
	case "additionalProperties", "items", "propertyNames",
		"if", "then", "else":
		return c.compileSubschema(n, k, v, kloc)
	}
	if annotationKeywords[k] {
		return nil
	}
	return compileAssertion(n, k, v, kloc)
}

// discardNode is the add callback for $defs: definitions are compiled
// for error checking and reached later through $ref, so nothing links
// them to the parent node.
func discardNode(string, *node) {
	// Intentionally empty, see the doc comment.
}

// compileSubschema compiles an applicator keyword whose value is a
// single schema.
func (c *compiler) compileSubschema(n *node, k string, v any, kloc string) error {
	sub, err := c.compile(v, kloc, false)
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
	case "if":
		n.ifN = sub
	case "then":
		n.thenN = sub
	case "else":
		n.elseN = sub
	}
	return nil
}

func (c *compiler) compileProperties(n *node, v any, kloc string) error {
	n.properties = make(map[string]*node)
	err := c.compileMap(v, kloc, func(name string, sub *node) {
		n.properties[name] = sub
		n.propNames = append(n.propNames, name)
	})
	sort.Strings(n.propNames)
	return err
}

func (c *compiler) compileAllOf(n *node, v any, kloc string) error {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return badKeyword("allOf", kloc)
	}
	for i, sub := range arr {
		sn, err := c.compile(sub, loc(kloc, fmt.Sprint(i)), false)
		if err != nil {
			return err
		}
		n.allOf = append(n.allOf, sn)
	}
	return nil
}

// compileAssertion compiles an assertion keyword into n and rejects any
// keyword outside the supported subset.
func compileAssertion(n *node, k string, v any, kloc string) error {
	var err error
	switch k {
	case "type":
		n.types, err = typesOf(v, kloc)
	case "enum":
		arr, ok := v.([]any)
		if !ok {
			return badKeyword(k, kloc)
		}
		n.enum = arr
	case "const":
		n.hasConst, n.constVal = true, v
	case "minLength":
		n.minLength, err = nonNegInt(v, k, kloc)
		n.hasMinLength = true
	case "minItems":
		n.minItems, err = nonNegInt(v, k, kloc)
		n.hasMinItems = true
	case "pattern":
		err = compilePattern(n, v, kloc)
	case "format":
		err = compileFormat(n, v, kloc)
	case "uniqueItems":
		b, ok := v.(bool)
		if !ok {
			return badKeyword(k, kloc)
		}
		n.uniqueItems = b
	case "required":
		n.required, err = stringSet(v, k, kloc)
	default:
		err = fmt.Errorf("%w: keyword %q at %q",
			ErrUnsupported, k, displayLoc(n.loc))
	}
	return err
}

func compilePattern(n *node, v any, kloc string) error {
	src, ok := v.(string)
	if !ok {
		return badKeyword("pattern", kloc)
	}
	re, err := regexp.Compile(src)
	if err != nil {
		return fmt.Errorf("%w: pattern at %q is not RE2 compatible",
			ErrUnsupported, displayLoc(kloc))
	}
	n.patternSrc, n.pattern = src, re
	return nil
}

func compileFormat(n *node, v any, kloc string) error {
	f, ok := v.(string)
	if !ok {
		return badKeyword("format", kloc)
	}
	if !supportedFormats[f] {
		return fmt.Errorf("%w: format %q", ErrUnsupported, f)
	}
	n.format = f
	return nil
}

func (c *compiler) compileMap(v any, kloc string, add func(string, *node)) error {
	m, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: %q must be an object", ErrInvalidSchema,
			displayLoc(kloc))
	}
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		sub, err := c.compile(m[name], loc(kloc, name), false)
		if err != nil {
			return err
		}
		add(name, sub)
	}
	return nil
}

// resolve binds a $ref to its target. Only references into the same
// document are supported: "#<json-pointer>" or "<root $id>#<pointer>".
func (c *compiler) resolve(n *node) error {
	ref := n.ref
	if c.baseID != "" && strings.HasPrefix(ref, c.baseID) {
		ref = ref[len(c.baseID):]
	}
	if ref == "" {
		ref = "#"
	}
	if !strings.HasPrefix(ref, "#") {
		return fmt.Errorf("%w: $ref %q is not a same-document reference",
			ErrUnsupported, n.ref)
	}
	frag, err := url.PathUnescape(ref[1:])
	if err != nil {
		return fmt.Errorf("%w: $ref %q", ErrInvalidSchema, n.ref)
	}
	if frag != "" && !strings.HasPrefix(frag, "/") {
		return fmt.Errorf("%w: $ref %q uses an anchor", ErrUnsupported, n.ref)
	}
	target, ok := lookup(c.doc, frag)
	if !ok {
		return fmt.Errorf("%w: $ref %q does not resolve", ErrInvalidSchema,
			n.ref)
	}
	if err := checkNoEmbeddedResource(c.doc, frag); err != nil {
		return err
	}
	tn, err := c.compile(target, frag, frag == "")
	if err != nil {
		return err
	}
	n.refLoc, n.target = frag, tn
	return nil
}

// checkNoEmbeddedResource rejects references that pass through a
// subschema declaring its own $id, which would change the base URI.
func checkNoEmbeddedResource(doc any, ptr string) error {
	cur := doc
	for i, tok := range splitPointer(ptr) {
		if m, ok := cur.(map[string]any); ok && i > 0 {
			if _, has := m["$id"]; has {
				return fmt.Errorf("%w: embedded $id", ErrUnsupported)
			}
		}
		switch x := cur.(type) {
		case map[string]any:
			cur = x[tok]
		case []any:
			idx, ok := arrayIndex(tok, len(x))
			if !ok {
				return nil
			}
			cur = x[idx]
		}
	}
	return nil
}

func typesOf(v any, kloc string) ([]string, error) {
	switch t := v.(type) {
	case string:
		if !typeNames[t] {
			return nil, badKeyword("type", kloc)
		}
		return []string{t}, nil
	case []any:
		out := make([]string, 0, len(t))
		for _, e := range t {
			s, ok := e.(string)
			if !ok || !typeNames[s] {
				return nil, badKeyword("type", kloc)
			}
			out = append(out, s)
		}
		return out, nil
	}
	return nil, badKeyword("type", kloc)
}

func nonNegInt(v any, k, kloc string) (int, error) {
	num, ok := v.(json.Number)
	if !ok || !isInteger(num) {
		return 0, badKeyword(k, kloc)
	}
	f, err := num.Float64()
	if err != nil || f < 0 || f > 1<<31 {
		return 0, badKeyword(k, kloc)
	}
	return int(f), nil
}

func stringSet(v any, k, kloc string) ([]string, error) {
	arr, ok := v.([]any)
	if !ok {
		return nil, badKeyword(k, kloc)
	}
	out := make([]string, 0, len(arr))
	for _, e := range arr {
		s, ok := e.(string)
		if !ok {
			return nil, badKeyword(k, kloc)
		}
		out = append(out, s)
	}
	return out, nil
}

func badKeyword(k, kloc string) error {
	return fmt.Errorf("%w: malformed %q at %q", ErrInvalidSchema, k,
		displayLoc(kloc))
}

func displayLoc(l string) string {
	if l == "" {
		return "#"
	}
	return "#" + l
}
