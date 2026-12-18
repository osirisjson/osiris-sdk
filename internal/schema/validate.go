// OSIRIS JSON SDK - schema evaluation.
//
// Validate walks an instance against a compiled Schema and collects
// every failing assertion (all-errors mode). Applicator keywords
// (properties, items, allOf, $ref, ...) report the errors of their
// subschemas rather than a wrapper error, so each Error points at the
// assertion that actually failed.
//
// anyOf, oneOf and not report one error on the combinator itself;
// the failures of their branches are not reported.
//
// The evaluator tracks the dynamic scope: the schema resources entered
// on the way to the current schema. A $dynamicRef to a $dynamicAnchor
// evaluates the anchor of that name in the outermost resource of the
// dynamic scope that defines one.
//
// Evaluation honors context cancellation and a step budget, and
// detects $ref cycles that make no progress through the instance;
// these return an error instead of a result. A combinator never
// treats such an error as a failed or passed branch.

package schema

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// An Error is one failed schema assertion. Fields never contain
// instance values; Detail holds schema-defined text only.
type Error struct {
	// InstanceLocation is the JSON Pointer of the failing value.
	InstanceLocation string
	// SchemaResource is the URI the schema resource holding the
	// failing keyword was registered under, or "" for a document
	// compiled with [Compile].
	SchemaResource string
	// KeywordLocation is the JSON Pointer of the failing keyword
	// within SchemaResource (after following $ref).
	KeywordLocation string
	// Keyword is the failing keyword, or "false" for a false schema.
	Keyword string
	// Detail is keyword-specific schema text: the missing property
	// for required, the format name for format, the pattern source
	// for pattern, the expected types for type, the bound for
	// minimum, exclusiveMinimum and maximum, and for oneOf "none"
	// when no branch matched or "multiple" when more than one did.
	Detail string
}

// Limits bounds the work of one evaluation. Zero fields use defaults.
type Limits struct {
	// MaxSteps caps the number of subschema evaluations.
	MaxSteps int
}

// DefaultMaxSteps is the step budget used when Limits.MaxSteps is 0.
const DefaultMaxSteps = 50_000_000

// ErrBudgetExceeded is returned when evaluation exceeds MaxSteps.
var ErrBudgetExceeded = errors.New("schema evaluation budget exceeded")

// ErrRefCycle is the category of compile errors for a reference cycle
// that makes no progress through the instance. Validate also returns
// it if such a cycle is met during evaluation.
var ErrRefCycle = errors.New("schema $ref cycle without progress")

// Validate evaluates instance against s and returns the failed
// assertions; an empty result means the instance is valid. The
// returned error is non-nil only when evaluation could not complete.
func (s *Schema) Validate(ctx context.Context, instance any, lim Limits) ([]Error, error) {
	if lim.MaxSteps <= 0 {
		lim.MaxSteps = DefaultMaxSteps
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	e := &evaluator{ctx: ctx, maxSteps: lim.MaxSteps,
		active: make(map[activeKey]bool)}
	e.eval(s.root, instance, true)
	if e.err != nil {
		return nil, e.err
	}
	return e.errs, nil
}

// evaluator holds the state of one Validate call.
type evaluator struct {
	ctx      context.Context
	maxSteps int
	steps    int
	path     []string    // instance location tokens
	scope    []*resource // dynamic scope, outermost first
	errs     []Error
	err      error // fatal evaluation error
	active   map[activeKey]bool
}

// activeKey identifies a node being evaluated at an instance depth.
// Along one evaluation stack the instance path only grows, so equal
// depth means the same instance value.
type activeKey struct {
	n     *node
	depth int
}

// eval evaluates n against v and reports whether v is valid. When
// record is false, failures are not collected (used by if and
// propertyNames).
func (e *evaluator) eval(n *node, v any, record bool) bool {
	if e.err != nil {
		return false
	}
	e.steps++
	if e.steps > e.maxSteps {
		e.err = ErrBudgetExceeded
		return false
	}
	if e.steps%4096 == 0 {
		if err := e.ctx.Err(); err != nil {
			e.err = err
			return false
		}
	}
	key := activeKey{n, len(e.path)}
	if e.active[key] {
		e.err = fmt.Errorf("%w at %s%s", ErrRefCycle, n.res.uri,
			displayLoc(n.loc))
		return false
	}
	e.active[key] = true
	defer delete(e.active, key)
	if len(e.scope) == 0 || e.scope[len(e.scope)-1] != n.res {
		e.scope = append(e.scope, n.res)
		defer func() { e.scope = e.scope[:len(e.scope)-1] }()
	}

	if n.boolean != nil {
		if !*n.boolean {
			e.fail(record, n, n.loc, "false", "")
			return false
		}
		return true
	}

	ok := true
	if n.target != nil {
		ok = e.eval(n.target, v, record) && ok
	}
	if n.dynTarget != nil {
		ok = e.eval(e.dynamicTarget(n), v, record) && ok
	}
	ok = e.evalAssertions(n, v, record) && ok
	ok = e.evalApplicators(n, v, record) && ok
	return ok
}

// dynamicTarget returns the schema the $dynamicRef of n evaluates:
// for a reference to a $dynamicAnchor, the anchor of that name in the
// outermost resource of the dynamic scope that defines one, otherwise
// the statically resolved target.
func (e *evaluator) dynamicTarget(n *node) *node {
	if n.dynName == "" {
		return n.dynTarget
	}
	for _, r := range e.scope {
		if a, ok := r.dynAnchors[n.dynName]; ok {
			return a
		}
	}
	return n.dynTarget
}

func (e *evaluator) evalAssertions(n *node, v any, record bool) bool {
	ok := true
	if len(n.types) > 0 && !matchesType(n.types, v) {
		ok = false
		e.fail(record, n, loc(n.loc, "type"), "type",
			strings.Join(n.types, ","))
	}
	if n.enum != nil && !inEnum(n.enum, v) {
		ok = false
		e.fail(record, n, loc(n.loc, "enum"), "enum", "")
	}
	if n.hasConst && !equal(n.constVal, v) {
		ok = false
		e.fail(record, n, loc(n.loc, "const"), "const", "")
	}
	switch x := v.(type) {
	case json.Number:
		ok = e.evalNumber(n, x, record) && ok
	case string:
		ok = e.evalString(n, x, record) && ok
	case []any:
		ok = e.evalArray(n, x, record) && ok
	case map[string]any:
		ok = e.evalRequired(n, x, record) && ok
	}
	return ok
}

// evalNumber applies the numeric assertions minimum,
// exclusiveMinimum and maximum, comparing exact decimal values.
func (e *evaluator) evalNumber(n *node, x json.Number, record bool) bool {
	ok := true
	if n.minimum != nil || n.exclMinimum != nil || n.maximum != nil {
		c := canonicalNumber(string(x))
		if n.minimum != nil && compareCanonical(c, n.minimum.num) < 0 {
			ok = false
			e.fail(record, n, loc(n.loc, "minimum"), "minimum", n.minimum.src)
		}
		if n.exclMinimum != nil && compareCanonical(c, n.exclMinimum.num) <= 0 {
			ok = false
			e.fail(record, n, loc(n.loc, "exclusiveMinimum"),
				"exclusiveMinimum", n.exclMinimum.src)
		}
		if n.maximum != nil && compareCanonical(c, n.maximum.num) > 0 {
			ok = false
			e.fail(record, n, loc(n.loc, "maximum"), "maximum", n.maximum.src)
		}
	}
	return ok
}

// evalString applies the string assertions minLength, pattern and
// format.
func (e *evaluator) evalString(n *node, x string, record bool) bool {
	ok := true
	if n.hasMinLength && utf8.RuneCountInString(x) < n.minLength {
		ok = false
		e.fail(record, n, loc(n.loc, "minLength"), "minLength",
			strconv.Itoa(n.minLength))
	}
	if n.pattern != nil && !n.pattern.MatchString(x) {
		ok = false
		e.fail(record, n, loc(n.loc, "pattern"), "pattern", n.patternSrc)
	}
	if n.format != "" && !checkFormat(n.format, x) {
		ok = false
		e.fail(record, n, loc(n.loc, "format"), "format", n.format)
	}
	return ok
}

// evalArray applies the array assertions minItems and uniqueItems.
func (e *evaluator) evalArray(n *node, x []any, record bool) bool {
	ok := true
	if n.hasMinItems && len(x) < n.minItems {
		ok = false
		e.fail(record, n, loc(n.loc, "minItems"), "minItems",
			strconv.Itoa(n.minItems))
	}
	if n.uniqueItems && !unique(x) {
		ok = false
		e.fail(record, n, loc(n.loc, "uniqueItems"), "uniqueItems", "")
	}
	return ok
}

// evalRequired reports one failure per required property missing from
// x.
func (e *evaluator) evalRequired(n *node, x map[string]any, record bool) bool {
	ok := true
	for _, name := range n.required {
		if _, has := x[name]; !has {
			ok = false
			e.fail(record, n, loc(n.loc, "required"), "required", name)
		}
	}
	return ok
}

func (e *evaluator) evalApplicators(n *node, v any, record bool) bool {
	ok := true
	for _, sub := range n.allOf {
		ok = e.eval(sub, v, record) && ok
	}
	ok = e.evalCombinators(n, v, record) && ok
	ok = e.evalConditional(n, v, record) && ok
	switch x := v.(type) {
	case map[string]any:
		ok = e.evalObject(n, x, record) && ok
	case []any:
		ok = e.evalItems(n, x, record) && ok
	}
	return ok
}

// evalCombinators applies anyOf, oneOf and not. Branches are
// evaluated without recording; a failing combinator records one
// error. After a fatal error no outcome is recorded.
func (e *evaluator) evalCombinators(n *node, v any, record bool) bool {
	ok := true
	if n.anyOf != nil && !e.anyMatch(n.anyOf, v) {
		if e.err != nil {
			return false
		}
		ok = false
		e.fail(record, n, loc(n.loc, "anyOf"), "anyOf", "")
	}
	if n.oneOf != nil {
		matches := e.countMatches(n.oneOf, v)
		if e.err != nil {
			return false
		}
		if matches != 1 {
			ok = false
			detail := "none"
			if matches > 1 {
				detail = "multiple"
			}
			e.fail(record, n, loc(n.loc, "oneOf"), "oneOf", detail)
		}
	}
	if n.not != nil {
		matched := e.eval(n.not, v, false)
		if e.err != nil {
			return false
		}
		if matched {
			ok = false
			e.fail(record, n, loc(n.loc, "not"), "not", "")
		}
	}
	return ok
}

// anyMatch reports whether v is valid against at least one of subs.
func (e *evaluator) anyMatch(subs []*node, v any) bool {
	for _, sub := range subs {
		if e.eval(sub, v, false) {
			return true
		}
		if e.err != nil {
			return false
		}
	}
	return false
}

// countMatches returns how many of subs v is valid against, stopping
// at two.
func (e *evaluator) countMatches(subs []*node, v any) int {
	matches := 0
	for _, sub := range subs {
		if e.eval(sub, v, false) {
			if matches++; matches > 1 {
				break
			}
		}
		if e.err != nil {
			return 0
		}
	}
	return matches
}

// evalConditional applies if, then and else. The if outcome itself is
// never recorded.
func (e *evaluator) evalConditional(n *node, v any, record bool) bool {
	if n.ifN == nil {
		return true
	}
	branch := n.elseN
	if e.eval(n.ifN, v, false) {
		branch = n.thenN
	}
	if e.err != nil {
		return false
	}
	if branch == nil {
		return true
	}
	return e.eval(branch, v, record)
}

func (e *evaluator) evalItems(n *node, x []any, record bool) bool {
	if n.items == nil {
		return true
	}
	ok := true
	for i, item := range x {
		e.path = append(e.path, strconv.Itoa(i))
		ok = e.eval(n.items, item, record) && ok
		e.path = e.path[:len(e.path)-1]
	}
	return ok
}

func (e *evaluator) evalObject(n *node, obj map[string]any, record bool) bool {
	if n.properties == nil && n.additional == nil && n.propertyNames == nil {
		return true
	}
	ok := true
	for _, name := range sortedKeys(obj) {
		e.path = append(e.path, name)
		if n.propertyNames != nil && !e.eval(n.propertyNames, name, false) {
			ok = false
			if e.err != nil {
				return false
			}
			e.fail(record, n, loc(n.loc, "propertyNames"), "propertyNames", "")
		}
		sub, declared := n.properties[name]
		if !declared {
			sub = n.additional
		}
		if sub != nil {
			ok = e.eval(sub, obj[name], record) && ok
		}
		e.path = e.path[:len(e.path)-1]
	}
	return ok
}

func (e *evaluator) fail(record bool, n *node, kloc, keyword, detail string) {
	if !record || e.err != nil {
		return
	}
	e.errs = append(e.errs, Error{
		InstanceLocation: pointerOf(e.path),
		SchemaResource:   n.res.uri,
		KeywordLocation:  kloc,
		Keyword:          keyword,
		Detail:           detail,
	})
}

func matchesType(types []string, v any) bool {
	actual := typeOf(v)
	for _, t := range types {
		if t == actual {
			return true
		}
		if t == "integer" && actual == "number" && isInteger(v.(json.Number)) {
			return true
		}
	}
	return false
}

func inEnum(enum []any, v any) bool {
	for _, e := range enum {
		if equal(e, v) {
			return true
		}
	}
	return false
}

// unique reports whether all array items are distinct JSON values.
// Scalars are hashed by a canonical key; composites fall back to
// pairwise comparison among themselves.
func unique(items []any) bool {
	seen := make(map[string]bool, len(items))
	var composite []any
	for _, it := range items {
		var key string
		switch x := it.(type) {
		case nil:
			key = "n"
		case bool:
			key = "b" + strconv.FormatBool(x)
		case string:
			key = "s" + x
		case json.Number:
			key = "d" + canonicalNumber(string(x))
		default:
			for _, c := range composite {
				if equal(c, it) {
					return false
				}
			}
			composite = append(composite, it)
			continue
		}
		if seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}
