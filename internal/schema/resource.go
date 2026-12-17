// OSIRIS JSON SDK - schema resources and reference resolution.
//
// A Compiler holds schema resources registered by URI. Compile
// compiles every registered resource, resolves every $ref against the
// registered resources only (no file or network access), then rejects
// reference cycles that make no progress through the instance, and
// returns the schema found at the entry reference.
//
// Base URIs follow RFC 3986: a resource's base URI is its root $id
// resolved against the registration URI, or the registration URI
// when there is no $id. A resource without a registration URI (the
// document given to Compile) can use only same-document references
// and absolute URIs unless its root $id is absolute.

package schema

import (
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
// Pointer, or "" or "#<pointer>" for the resource registered without
// URI. Compile can be called again, also after AddResource; each call
// returns an independent Schema.
func (c *Compiler) Compile(entry string) (*Schema, error) {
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
		res[i] = &resource{uri: k, doc: c.resources[k].doc}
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
	for len(st.refs) > 0 {
		n := st.refs[0]
		st.refs = st.refs[1:]
		if err := st.resolve(n); err != nil {
			return nil, err
		}
	}
	if err := st.checkCycles(); err != nil {
		return nil, err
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
	return st.target(r, frag, &CompileError{Resource: r.uri,
		Detail: "entry " + quote(ref)})
}

// resolve binds the $ref of n to its target node.
func (st *compileState) resolve(n *node) error {
	uri, frag, _ := strings.Cut(n.ref, "#")
	r := n.res
	if uri != "" {
		u, err := url.Parse(uri)
		if err != nil {
			return n.errorf(ErrInvalidSchema, "$ref", "$ref %q is not a URI", n.ref)
		}
		if n.res.base != nil {
			u = n.res.base.ResolveReference(u)
		}
		if !u.IsAbs() {
			return n.errorf(ErrUnresolvedRef, "$ref",
				"$ref %q is relative and the resource has no base URI", n.ref)
		}
		u.Fragment, u.RawFragment = "", ""
		var ok bool
		if r, ok = st.byKey[u.String()]; !ok {
			return n.errorf(ErrUnresolvedRef, "$ref",
				"$ref %q names a resource that is not registered", n.ref)
		}
	}
	tn, err := st.target(r, frag, &CompileError{Resource: n.res.uri,
		Location: n.loc, Keyword: "$ref", Detail: "$ref " + quote(n.ref)})
	if err != nil {
		return err
	}
	n.target = tn
	return nil
}

// target returns the compiled schema at the URI fragment frag of r.
// The fragment must be an RFC 6901 JSON Pointer to a schema location:
// a place where a keyword expects a schema, such as a $defs entry or
// an allOf item. A pointer to any other value, such as an examples
// entry, is rejected; Draft 2020-12 leaves that case undefined.
// Every registered resource is compiled before references are resolved,
// so all schema locations already have a node. Errors copy the location
// fields of at.
func (st *compileState) target(r *resource, frag string, at *CompileError) (*node, error) {
	fail := func(cat error, why string) error {
		e := *at
		e.Err, e.Detail = cat, at.Detail+" "+why
		return &e
	}
	ptr, err := url.PathUnescape(frag)
	if err != nil {
		return nil, fail(ErrInvalidSchema, "has a malformed fragment")
	}
	if ptr != "" && !strings.HasPrefix(ptr, "/") {
		return nil, fail(ErrUnsupported, "uses an anchor")
	}
	tokens, ok := parsePointer(ptr)
	if !ok {
		return nil, fail(ErrInvalidSchema, "is not a valid JSON Pointer")
	}
	if _, ok := lookup(r.doc, tokens); !ok {
		return nil, fail(ErrUnresolvedRef, "does not resolve")
	}
	n, ok := st.nodes[nodeKey{r, pointerOf(tokens)}]
	if !ok {
		return nil, fail(ErrInvalidSchema, "does not point to a schema")
	}
	return n, nil
}

// inPlace returns the subschemas that n applies to the same instance
// value: its $ref target and its in-place applicators.
func (n *node) inPlace() []*node {
	out := make([]*node, 0, 4)
	if n.target != nil {
		out = append(out, n.target)
	}
	out = append(out, n.allOf...)
	out = append(out, n.anyOf...)
	out = append(out, n.oneOf...)
	if n.not != nil {
		out = append(out, n.not)
	}
	if n.ifN == nil {
		return out // then and else are ignored without if
	}
	out = append(out, n.ifN)
	if n.thenN != nil && !isBool(n.ifN, false) {
		out = append(out, n.thenN)
	}
	if n.elseN != nil && !isBool(n.ifN, true) {
		out = append(out, n.elseN)
	}
	return out
}

// isBool reports whether n is the boolean schema b.
func isBool(n *node, b bool) bool {
	return n.boolean != nil && *n.boolean == b
}

// checkCycles rejects a cycle of in-place applications ($ref, allOf,
// anyOf, oneOf, not, if, then, else). Such a cycle evaluates the same
// instance value again without end; keywords that descend into the
// instance (properties, items, ...) break a cycle. then and else are
// not applied without if, then is not applied after "if": false and
// else is not applied after "if": true. Every cycle passes through a
// $ref; the error names the last one on the cycle.
func (st *compileState) checkCycles() error {
	all := make([]*node, 0, len(st.nodes))
	for _, n := range st.nodes {
		all = append(all, n)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].res.uri != all[j].res.uri {
			return all[i].res.uri < all[j].res.uri
		}
		return all[i].loc < all[j].loc
	})
	const (
		white = iota
		grey
		black
	)
	color := make(map[*node]int, len(all))
	var stack []*node
	var visit func(n *node) *node
	visit = func(n *node) *node {
		color[n] = grey
		stack = append(stack, n)
		for _, s := range n.inPlace() {
			switch color[s] {
			case grey:
				return lastRef(stack, s)
			case white:
				if bad := visit(s); bad != nil {
					return bad
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[n] = black
		return nil
	}
	for _, n := range all {
		if color[n] != white {
			continue
		}
		if bad := visit(n); bad != nil {
			return bad.errorf(ErrRefCycle, "$ref",
				"$ref %q is part of a cycle that makes no progress "+
					"through the instance", bad.ref)
		}
	}
	return nil
}

// lastRef returns the last node with a $ref on the stack from start.
func lastRef(stack []*node, start *node) *node {
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i].hasRef {
			return stack[i]
		}
		if stack[i] == start {
			break
		}
	}
	return start
}

func quote(s string) string { return strconv.Quote(s) }
