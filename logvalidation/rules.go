// OSIRIS JSON SDK - log record rules and their L-* codes.
//
// checkLine applies the rules to one line in the order the OSIRIS JSON
// OSIRIS JSON Lexicon sets, so one problem gives one finding:
//
//  1. A blank line is L-LIN-002 and a line that is not one JSON value
//     L-LIN-001; neither is checked further. A last line without a
//     newline is L-LIN-003 and a repeated member name L-LIN-004; the
//     record is still checked, with the last value of that name.
//  2. A value that is not an object is L-REC-001. A well-formed
//     log_contract_version other than the supported one is L-REC-002,
//     and that record is not checked further. Well-formed means a
//     Semantic Versioning 2.0.0 version.
//  3. The log record schema is evaluated and each failure is classified
//     by the location of its keyword:
//
//     /additionalProperties of a closed object   L-REC-004
//     required of the record, generator, scope   L-REC-003
//     #/$defs/event.<name>/required              L-EVT-002
//     #/$defs/event.<name>/propertyNames         L-EVT-003
//     any rule on /message in an event           L-EVT-004
//     any rule on /severity but its own schema   L-EVT-005
//     scope classes, #/$defs/scope.<class>       L-EVT-006
//     any other rule of an event                 L-EVT-007
//     an unregistered event name                 L-EVT-001
//     any other attribute schema                 L-REC-005
//
// An attribute that is not registered fails more than one of these
// rules. It is reported as L-REC-004, removed, and the rest of the
// record evaluated again. L-REC-005 gives way to an L-EVT-* finding on
// the same value.

package logvalidation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"go.osirisjson.org/sdk/internal/schema"
)

// Line, record and event codes.
const (
	codeLineSyntax      = "L-LIN-001"
	codeLineBlank       = "L-LIN-002"
	codeLineNoNewline   = "L-LIN-003"
	codeLineDuplicate   = "L-LIN-004"
	codeRecordNotObject = "L-REC-001"
	codeRecordVersion   = "L-REC-002"
	codeRecordRequired  = "L-REC-003"
	codeRecordUnknown   = "L-REC-004"
	codeRecordValue     = "L-REC-005"
	codeEventUnknown    = "L-EVT-001"
	codeEventRequired   = "L-EVT-002"
	codeEventAttribute  = "L-EVT-003"
	codeEventMessage    = "L-EVT-004"
	codeEventSeverity   = "L-EVT-005"
	codeEventScope      = "L-EVT-006"
	codeEventConstraint = "L-EVT-007"
)

// Locations and names in records and in the log record schema.
const (
	eventCodePrefix      = "L-EVT-"
	pointerEvent         = "/event"
	pointerMessage       = "/message"
	pointerSeverity      = "/severity"
	pointerScope         = "/scope"
	versionAttribute     = "log_contract_version"
	eventAttribute       = "event"
	scopeAttribute       = "scope"
	eventDefinitions     = "/$defs/event."
	scopeDefinitions     = "/$defs/scope."
	attributeDefinitions = "/properties"
)

// emittedCodes lists every code the validator can report.
var emittedCodes = []string{codeLineSyntax, codeLineBlank,
	codeLineNoNewline, codeLineDuplicate, codeRecordNotObject,
	codeRecordVersion, codeRecordRequired, codeRecordUnknown,
	codeRecordValue, codeEventUnknown, codeEventRequired,
	codeEventAttribute, codeEventMessage, codeEventSeverity,
	codeEventScope, codeEventConstraint}

// semver matches a Semantic Versioning 2.0.0 version.
var semver = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)` +
	`(-(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*)?` +
	`(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

// rules holds what the validator reads from the log record schema
// besides evaluating it.
type rules struct {
	doc     any             // the decoded schema
	version string          // supported log_contract_version
	events  map[string]bool // registered event names
}

// newRules reads the contract version and the events from the schema.
func newRules(data []byte) (*rules, error) {
	doc, err := schema.Decode(data)
	if err != nil {
		return nil, err
	}
	r := &rules{doc: doc, events: make(map[string]bool)}
	r.version, _ = r.at(attributeDefinitions + "/" + versionAttribute + "/const").(string)
	names, _ := r.at(attributeDefinitions + pointerEvent + "/enum").([]any)
	for _, n := range names {
		if s, ok := n.(string); ok {
			r.events[s] = true
		}
	}
	if !semver.MatchString(r.version) || len(r.events) == 0 {
		return nil, errors.New("no contract version or events")
	}
	return r, nil
}

// at returns the value of the schema at the JSON Pointer ptr, or nil.
func (r *rules) at(ptr string) any {
	v := r.doc
	for _, tok := range tokens(ptr) {
		switch x := v.(type) {
		case map[string]any:
			v = x[tok]
		case []any:
			i := 0
			if _, err := fmt.Sscanf(tok, "%d", &i); err != nil || i < 0 || i >= len(x) {
				return nil
			}
			v = x[i]
		default:
			return nil
		}
	}
	return v
}

// tokens splits a JSON Pointer into its unescaped reference tokens.
func tokens(ptr string) []string {
	if ptr == "" {
		return nil
	}
	toks := strings.Split(ptr[1:], "/")
	for i, t := range toks {
		toks[i] = strings.NewReplacer("~1", "/", "~0", "~").Replace(t)
	}
	return toks
}

// checkLine returns the findings of one line; ended reports whether a
// newline follows it. The error is non-nil only when an evaluation
// could not complete.
func (v *Validator) checkLine(ctx context.Context, line []byte, ended bool) ([]Finding, error) {
	if blank(line) {
		return []Finding{{Code: codeLineBlank, Column: 1,
			Message: "line is blank"}}, nil
	}
	doc, err := schema.Decode(line)
	var se *schema.SyntaxError
	if errors.As(err, &se) {
		return []Finding{{Code: codeLineSyntax, Message: se.Reason(),
			Column: min(max(int(se.Offset), 0), len(line)) + 1}}, nil
	}
	if err != nil {
		return nil, err
	}
	var found []Finding
	if !ended {
		found = append(found, Finding{Code: codeLineNoNewline,
			Column: len(line) + 1, Message: "no newline after the last record"})
	}
	for _, p := range schema.DuplicateMembers(line) {
		found = append(found, Finding{Code: codeLineDuplicate, Pointer: p,
			Message: "member name repeated in the same object"})
	}
	rec, err := v.checkRecord(ctx, doc)
	return append(found, rec...), err
}

// checkRecord returns the findings of one decoded record. It may remove
// members from doc.
func (v *Validator) checkRecord(ctx context.Context, doc any) ([]Finding, error) {
	rec, ok := doc.(map[string]any)
	if !ok {
		return []Finding{{Code: codeRecordNotObject,
			Message: "record is not a JSON object"}}, nil
	}
	if ver, ok := rec[versionAttribute].(string); ok &&
		ver != v.rules.version && semver.MatchString(ver) {
		return []Finding{{Code: codeRecordVersion,
			Pointer: "/" + versionAttribute,
			Message: fmt.Sprintf("only version %s is supported; "+
				"the record was not checked further", v.rules.version)}}, nil
	}
	errs, err := v.schema.Validate(ctx, doc, schema.Limits{})
	if err != nil {
		return nil, err
	}
	var found []Finding
	for _, e := range errs {
		if e.Keyword == "false" {
			found = append(found, finding(codeRecordUnknown, e,
				"attribute is not registered at this location"))
			remove(rec, tokens(e.InstanceLocation))
		}
	}
	if len(found) > 0 {
		if errs, err = v.schema.Validate(ctx, doc, schema.Limits{}); err != nil {
			return nil, err
		}
	}
	name, _ := rec[eventAttribute].(string)
	if !v.rules.events[name] {
		name = ""
	}
	_, scopeOK := rec[scopeAttribute].(map[string]any)
	for _, e := range errs {
		// The rules that tie severity to a scope attribute, outside the
		// event definitions, hold for a scope that is not an object.
		// That scope is reported on its own.
		if !scopeOK && strings.HasPrefix(e.KeywordLocation, "/allOf/") {
			continue
		}
		found = append(found, v.classify(e, rec, name))
	}
	for i := range found {
		found[i].Event = name
	}
	return reduce(found), nil
}

// remove deletes the member of rec that path names.
func remove(rec map[string]any, path []string) {
	for i, tok := range path {
		if i == len(path)-1 {
			delete(rec, tok)
			return
		}
		next, ok := rec[tok].(map[string]any)
		if !ok {
			return
		}
		rec = next
	}
}

// finding returns a finding for the schema error e.
func finding(code string, e schema.Error, message string) Finding {
	return Finding{Code: code, Pointer: e.InstanceLocation,
		Keyword: e.Keyword, SchemaPointer: e.KeywordLocation,
		Message: message}
}

// classify returns the finding for a schema error of rec, whose event
// is name, or "" when it is not registered.
func (v *Validator) classify(e schema.Error, rec map[string]any, name string) Finding {
	inEvent := strings.HasPrefix(e.KeywordLocation, eventDefinitions)
	ownSchema := strings.HasPrefix(e.KeywordLocation,
		attributeDefinitions+e.InstanceLocation+"/")
	switch {
	case strings.HasPrefix(e.KeywordLocation, scopeDefinitions),
		inEvent && e.InstanceLocation == pointerScope && e.Keyword == "anyOf":
		return finding(codeEventScope, e, "scope does not fit event "+name)
	case inEvent && e.KeywordLocation == eventDefinitions+name+"/required":
		return finding(codeEventRequired, e, fmt.Sprintf(
			"event %s requires attribute %q", name, e.Detail))
	case inEvent && e.Keyword == "propertyNames":
		return finding(codeEventAttribute, e,
			"event "+name+" does not allow this attribute")
	case inEvent && e.InstanceLocation == pointerMessage:
		return finding(codeEventMessage, e, v.message(e))
	case e.InstanceLocation == pointerSeverity && !ownSchema:
		return finding(codeEventSeverity, e, v.message(e))
	case inEvent:
		return finding(codeEventConstraint, e,
			"constraint of event "+name+": "+v.message(e))
	case e.InstanceLocation == pointerEvent && isString(rec[eventAttribute]):
		return finding(codeEventUnknown, e, "event name is not registered")
	case e.Keyword == "required":
		return finding(codeRecordRequired, e, fmt.Sprintf(
			"missing required attribute %q", e.Detail))
	}
	return finding(codeRecordValue, e, v.message(e))
}

func isString(v any) bool {
	_, ok := v.(string)
	return ok
}

// maxNamedValues is the most allowed values a message lists.
const maxNamedValues = 8

// message describes the schema error e. It names the values the schema
// allows, which the general message of the evaluator does not.
func (v *Validator) message(e schema.Error) string {
	rule := v.rules.at(e.KeywordLocation)
	switch e.Keyword {
	case "const":
		return "value must be " + literal(rule)
	case "enum":
		vals, _ := rule.([]any)
		if len(vals) == 0 || len(vals) > maxNamedValues {
			break
		}
		names := make([]string, len(vals))
		for i, x := range vals {
			names[i] = literal(x)
		}
		return "value must be one of " + strings.Join(names, ", ")
	case "minimum":
		return "value must be at least " + e.Detail
	case "anyOf":
		return "none of the allowed alternatives is met"
	case "not":
		if m, ok := rule.(map[string]any); ok && len(m) == 1 {
			if req, _ := m["required"].([]any); len(req) == 1 {
				return "attribute " + literal(req[0]) + " is not allowed here"
			}
		}
		return "value is not allowed here"
	}
	return e.Message()
}

// literal returns a schema value as JSON text.
func literal(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "the value of the schema"
	}
	return string(b)
}

// reduce orders the findings of one record by pointer and leaves one
// for each problem: a value gets at most one finding per code, and no
// L-REC-005 beside an L-EVT-* finding. Findings on the record itself
// are kept when they concern different keywords or attributes.
func reduce(found []Finding) []Finding {
	specific := make(map[string]bool)
	for _, f := range found {
		if strings.HasPrefix(f.Code, eventCodePrefix) {
			specific[f.Pointer] = true
		}
	}
	// A wrong type explains the other failures of a value, so it comes
	// first and is the one kept.
	sort.SliceStable(found, func(i, j int) bool {
		a, b := found[i], found[j]
		if a.Pointer != b.Pointer {
			return a.Pointer < b.Pointer
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return a.Keyword == "type" && b.Keyword != "type"
	})
	type key struct{ code, pointer, detail string }
	seen := make(map[key]bool)
	return slices.DeleteFunc(found, func(f Finding) bool {
		if f.Code == codeRecordValue && specific[f.Pointer] {
			return true
		}
		k := key{code: f.Code, pointer: f.Pointer}
		if f.Pointer == "" || f.Keyword == "required" {
			k.detail = f.Message
		}
		dup := seen[k]
		seen[k] = true
		return dup
	})
}
