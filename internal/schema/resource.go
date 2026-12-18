// OSIRIS JSON SDK - schema resources and reference resolution.
//
// A Compiler holds schema resources registered by URI. Compile
// compiles every registered resource, resolves every $ref and
// $dynamicRef against the registered resources only (no file or
// network access), rejects reference cycles that make no progress
// through the instance, checks every resource against the Draft
// 2020-12 meta-schema, and returns the schema found at the entry
// reference.
//
// Base URIs follow RFC 3986: a resource's base URI is its root $id
// resolved against the registration URI, or the registration URI
// when there is no $id. A resource without a registration URI (the
// document given to Compile) can use only same-document references
// and absolute URIs unless its root $id is absolute.

package schema

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// A Compiler compiles schemas made of one or more resources. The zero
// value is not usable; create one with [NewCompiler]. A Compiler is
// not safe for concurrent use; the Schemas it returns are.
type Compiler struct {
	resources map[string]*resource
}

// resource is one registered schema document.
type resource struct {
	uri  string   // registration URI without fragment, "" if none
	base *url.URL // base URI for relative references, nil if none
	doc  any      // decoded document
	// dynAnchors maps each $dynamicAnchor name to its schema. It is
	// filled during compilation and read-only afterwards.
	dynAnchors map[string]*node
}

// NewCompiler returns a Compiler with no registered resources.
func NewCompiler() *Compiler {
	return &Compiler{resources: make(map[string]*resource)}
}

// AddResource registers the schema document data under uri, an
// absolute URI without fragment (a trailing empty "#" is allowed).
// The empty uri registers the resource that an entry reference
// without URI ("" or "#<pointer>") selects. Registering a URI twice
// is an error.
func (c *Compiler) AddResource(uri string, data []byte) error {
	key, err := resourceKey(uri)
	if err != nil {
		return err
	}
	if _, dup := c.resources[key]; dup {
		return &CompileError{Err: ErrInvalidSchema, Resource: uri,
			Detail: "resource registered twice"}
	}
	doc, err := Decode(data)
	if err != nil {
		return &CompileError{Err: ErrInvalidSchema, Resource: uri,
			Detail: err.Error()}
	}
	c.resources[key] = &resource{uri: key, doc: doc}
	return nil
}

// resourceKey validates a registration URI and returns its canonical
// form.
func resourceKey(uri string) (string, error) {
	if uri == "" {
		return "", nil
	}
	u, err := url.Parse(uri)
	if err != nil || !u.IsAbs() || u.Fragment != "" {
		return "", &CompileError{Err: ErrInvalidSchema, Resource: uri,
			Detail: "resource URI must be absolute without fragment"}
	}
	u.Fragment, u.RawFragment = "", ""
	return u.String(), nil
}

// Compile compiles every registered resource and returns the schema at
// entry: a registered URI optionally followed by "#" and a JSON
// Pointer or $dynamicAnchor name, or "", "#<pointer>" or "#<name>"
// for the resource registered without URI. Every registered resource
// must also conform to the Draft 2020-12 meta-schema; the first one
// that does not, in registration URI order, fails with ErrMetaSchema.
// Compile can be called again, also after AddResource; each call
// returns an independent Schema.
func (c *Compiler) Compile(entry string) (*Schema, error) {
	meta, err := dialectMetaSchema()
	if err != nil {
		return nil, fmt.Errorf("schema: embedded %w", err)
	}
	return c.compile(entry, meta)
}

// compile implements Compile. A nil meta skips the meta-schema check,
// which only the compilation of the meta-schema itself does.
func (c *Compiler) compile(entry string, meta *Schema) (*Schema, error) {
	st := &compileState{byKey: make(map[string]*resource),
		nodes: make(map[nodeKey]*node)}
	keys := make([]string, 0, len(c.resources))
	for k := range c.resources {
		keys = append(keys, k)
	}
	sort.Strings(keys) // "" sorts first
	// Each call works on copies, so Schemas already returned share
	// no mutable state with this one.
	res := make([]*resource, len(keys))
	for i, k := range keys {
		res[i] = &resource{uri: k, doc: c.resources[k].doc,
			dynAnchors: make(map[string]*node)}
		st.byKey[k] = res[i]
	}
	for _, r := range res {
		if err := st.readRootKeywords(r); err != nil {
			return nil, err
		}
	}
	for _, r := range res {
		if _, err := st.compile(r, r.doc, ""); err != nil {
			return nil, err
		}
	}
	root, err := st.entry(entry)
	if err != nil {
		return nil, err
	}
	for _, n := range st.refs {
		if n.target, _, err = st.resolve(n, "$ref", n.ref); err != nil {
			return nil, err
		}
	}
	for _, n := range st.dynRefs {
		if err := st.resolveDynamic(n); err != nil {
			return nil, err
		}
	}
	if err := st.checkCycles(root, res); err != nil {
		return nil, err
	}
	if meta != nil {
		if err := checkMetaSchema(meta, res); err != nil {
			return nil, err
		}
	}
	return &Schema{root: root}, nil
}

// readRootKeywords checks $schema and applies $id of resource r,
// registering the $id as an alias of r.
func (st *compileState) readRootKeywords(r *resource) error {
	if r.uri != "" {
		r.base, _ = url.Parse(r.uri)
	}
	obj, ok := r.doc.(map[string]any)
	if !ok {
		return nil
	}
	fail := func(cat error, k, detail string) error {
		return &CompileError{Err: cat, Resource: r.uri, Keyword: k,
			Detail: detail}
	}
	if v, ok := obj["$schema"]; ok {
		s, ok := v.(string)
		if !ok {
			return fail(ErrInvalidSchema, "$schema", "$schema must be a string")
		}
		if strings.TrimSuffix(s, "#") != Dialect {
			return fail(ErrUnsupported, "$schema", "dialect "+quote(s))
		}
	}
	v, ok := obj["$id"]
	if !ok {
		return nil
	}
	s, ok := v.(string)
	if !ok {
		return fail(ErrInvalidSchema, "$id", "$id must be a string")
	}
	u, err := url.Parse(s)
	if err == nil && r.base != nil {
		u = r.base.ResolveReference(u)
	}
	if err != nil || !u.IsAbs() || u.Fragment != "" {
		return fail(ErrUnsupported, "$id",
			"root $id must resolve to an absolute URI without fragment")
	}
	u.Fragment, u.RawFragment = "", ""
	key := u.String()
	if other, taken := st.byKey[key]; taken && other != r {
		return fail(ErrInvalidSchema, "$id",
			"$id "+quote(key)+" identifies another resource")
	}
	st.byKey[key] = r
	r.base = u
	return nil
}

// entry returns the compiled node at the entry reference.
func (st *compileState) entry(ref string) (*node, error) {
	uri, frag, _ := strings.Cut(ref, "#")
	key, err := resourceKey(uri)
	if err != nil {
		return nil, err
	}
	r, ok := st.byKey[key]
	if !ok {
		return nil, &CompileError{Err: ErrUnresolvedRef, Resource: uri,
			Detail: "entry " + quote(ref) + " is not a registered resource"}
	}
	n, _, err := st.target(r, frag, &CompileError{Resource: r.uri,
		Detail: "entry " + quote(ref)})
	return n, err
}

// resolve returns the target of the reference ref held by keyword k
// ($ref or $dynamicRef) of n, and the anchor name when the fragment
// names an anchor instead of holding a JSON Pointer.
func (st *compileState) resolve(n *node, k, ref string) (*node, string, error) {
	uri, frag, _ := strings.Cut(ref, "#")
	r := n.res
	if uri != "" {
		u, err := url.Parse(uri)
		if err != nil {
			return nil, "", n.errorf(ErrInvalidSchema, k, "%s %q is not a URI", k, ref)
		}
		if n.res.base != nil {
			u = n.res.base.ResolveReference(u)
		}
		if !u.IsAbs() {
			return nil, "", n.errorf(ErrUnresolvedRef, k,
				"%s %q is relative and the resource has no base URI", k, ref)
		}
		u.Fragment, u.RawFragment = "", ""
		var ok bool
		if r, ok = st.byKey[u.String()]; !ok {
			return nil, "", n.errorf(ErrUnresolvedRef, k,
				"%s %q names a resource that is not registered", k, ref)
		}
	}
	return st.target(r, frag, &CompileError{Resource: n.res.uri,
		Location: n.loc, Keyword: k, Detail: k + " " + quote(ref)})
}

// resolveDynamic binds the $dynamicRef of n. A reference to a
// $dynamicAnchor is dynamic: n records the anchor name, and evaluation
// picks the anchor from the dynamic scope. Any other reference
// behaves like $ref.
func (st *compileState) resolveDynamic(n *node) error {
	tn, anchor, err := st.resolve(n, "$dynamicRef", n.dynRef)
	if err != nil {
		return err
	}
	n.dynTarget, n.dynName = tn, anchor
	return nil
}

// target returns the compiled schema at the URI fragment frag of r
// and, when the fragment names an anchor, the anchor name. The
// fragment is percent-decoded first (RFC 3986 section 2.1, RFC 6901
// section 6), so "#%2Fa" is the JSON Pointer "/a". A decoded fragment
// that does not start with "/" names a $dynamicAnchor of r ($anchor
// is not supported). Any other fragment must be an RFC 6901 JSON
// Pointer to a schema location:
// a place where a keyword expects a schema, such as a $defs entry or
// an allOf item. A pointer to any other value, such as an examples
// entry, is rejected; Draft 2020-12 leaves that case undefined.
// Every registered resource is compiled before references are resolved,
// so all schema locations already have a node. Errors copy the location
// fields of at.
func (st *compileState) target(r *resource, frag string, at *CompileError) (*node, string, error) {
	fail := func(cat error, why string) error {
		e := *at
		e.Err, e.Detail = cat, at.Detail+" "+why
		return &e
	}
	ptr, err := url.PathUnescape(frag)
	if err != nil {
		return nil, "", fail(ErrInvalidSchema, "has a malformed fragment")
	}
	if ptr != "" && !strings.HasPrefix(ptr, "/") {
		if n, ok := r.dynAnchors[ptr]; ok {
			return n, ptr, nil
		}
		return nil, "", fail(ErrUnresolvedRef,
			"names an anchor that no $dynamicAnchor defines")
	}
	tokens, ok := parsePointer(ptr)
	if !ok {
		return nil, "", fail(ErrInvalidSchema, "is not a valid JSON Pointer")
	}
	if _, ok := lookup(r.doc, tokens); !ok {
		return nil, "", fail(ErrUnresolvedRef, "does not resolve")
	}
	n, ok := st.nodes[nodeKey{r, pointerOf(tokens)}]
	if !ok {
		return nil, "", fail(ErrInvalidSchema, "does not point to a schema")
	}
	return n, "", nil
}

func quote(s string) string { return strconv.Quote(s) }
