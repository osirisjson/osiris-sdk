// OSIRIS JSON SDK - diagnostics.
//
// Every Diagnostic carries an OSIRIS JSON V-* code from the embedded
// diagnostic registry, which also supplies its level and default
// severity.
// Messages are fixed templates filled only with schema-defined text,
// never with document values, so diagnostics are safe to log.
//
// The listed diagnostics are capped: at most Limits.MaxPerCode entries
// per code, then one notice for that code, and at most
// Limits.MaxDiagnostics entries in total, followed by a V-DIAG-001
// notice. Counts always cover every finding.

package validation

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"go.osirisjson.org/sdk/internal/schema"
)

// Severity is the severity of a diagnostic.
type Severity string

// Diagnostic severities.
const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
)

// A Diagnostic is one finding about a document.
type Diagnostic struct {
	// Code is the registered diagnostic code, e.g. "V-RES-001".
	// Use [Engine.LookupCode] for its title and documentation.
	Code     string
	Level    int      // validation level that produced it
	Severity Severity // error, warning or info
	// Pointer is the RFC 6901 JSON Pointer of the offending value;
	// "" is the document root.
	Pointer string
	// Keyword is the failing JSON Schema keyword, for diagnostics
	// produced by schema evaluation.
	Keyword string
	// SchemaPointer locates the failing keyword in the schema or, at
	// Level 3, in the Lexicon catalog.
	SchemaPointer string
	Message       string
	// Related lists other locations involved in the finding, such
	// as the first occurrence of a duplicate id or the groups on a
	// hierarchy cycle.
	Related []Related
}

// A Related location points at a value involved in a [Diagnostic].
type Related struct {
	Pointer string // RFC 6901 JSON Pointer
	Message string
}

// diagnostic builds a Diagnostic for a registered code, taking its
// level and severity from the registry. [New] has verified that every
// code the engine emits is registered.
func (e *Engine) diagnostic(code, pointer, message string) Diagnostic {
	ent, _ := e.registry.Lookup(code)
	return Diagnostic{
		Code:     code,
		Level:    ent.Stage,
		Severity: Severity(ent.DefaultSeverity),
		Pointer:  pointer,
		Message:  message,
	}
}

// schemaDiagnostics converts the schema errors found in doc in
// deterministic order: by instance location, then by schema location.
func (e *Engine) schemaDiagnostics(doc any, errs []schema.Error) []Diagnostic {
	out := make([]Diagnostic, 0, len(errs))
	for _, se := range errs {
		empty := se.Keyword == "pattern" && isEmptyString(doc, se.InstanceLocation)
		d := e.diagnostic(classifySchemaError(se, empty), se.InstanceLocation,
			schemaMessage(se))
		d.Keyword = se.Keyword
		d.SchemaPointer = se.KeywordLocation
		out = append(out, d)
	}
	sortByLocation(out)
	return out
}

// sortByLocation orders schema findings by instance location, then by
// schema location.
func sortByLocation(ds []Diagnostic) {
	sort.SliceStable(ds, func(i, j int) bool {
		if c := comparePointers(ds[i].Pointer, ds[j].Pointer); c != 0 {
			return c < 0
		}
		return ds[i].SchemaPointer < ds[j].SchemaPointer
	})
}

func schemaMessage(e schema.Error) string {
	switch e.Keyword {
	case "required":
		return fmt.Sprintf("missing required property %q", e.Detail)
	case "type":
		return "expected type " + strings.ReplaceAll(e.Detail, ",", " or ")
	case "pattern":
		// The pattern is printed as written in the schema; quoting
		// it with %q would double every backslash.
		return "value does not match pattern " + e.Detail
	case "format":
		return fmt.Sprintf("value is not a valid %s", e.Detail)
	case "enum":
		return "value is not one of the allowed values"
	case "const":
		return "value is not the required constant"
	case "minLength":
		return "string is shorter than " + e.Detail + " characters"
	case "minItems":
		return "array has fewer than " + e.Detail + " items"
	case "uniqueItems":
		return "array items are not unique"
	case "propertyNames":
		return "property name is not allowed"
	case "false":
		return "value is not allowed"
	}
	return "value is not valid against keyword " + e.Keyword
}

// comparePointers orders JSON Pointers token by token, comparing
// array indices numerically so "/10" sorts after "/2".
func comparePointers(a, b string) int {
	ta, tb := strings.Split(a, "/"), strings.Split(b, "/")
	for i := 0; i < len(ta) && i < len(tb); i++ {
		if ta[i] == tb[i] {
			continue
		}
		na, errA := strconv.Atoi(ta[i])
		nb, errB := strconv.Atoi(tb[i])
		if errA == nil && errB == nil {
			if na < nb {
				return -1
			}
			return 1
		}
		return strings.Compare(ta[i], tb[i])
	}
	return len(ta) - len(tb)
}

// capDiagnostics bounds the listed diagnostics. Of each code, the
// first maxPerCode are listed and the next is replaced by a notice
// that further occurrences are suppressed. Once maxTotal entries are
// listed, a V-DIAG-001 notice is appended and listing stops.
// truncated reports whether any diagnostic was left out.
func (e *Engine) capDiagnostics(ds []Diagnostic, maxPerCode, maxTotal int) (listed []Diagnostic, truncated bool) {
	perCode := make(map[string]int)
	for i, d := range ds {
		perCode[d.Code]++
		switch n := perCode[d.Code]; {
		case n <= maxPerCode:
			listed = append(listed, d)
		case n == maxPerCode+1:
			d.Message = fmt.Sprintf("%d occurrences of %s listed; "+
				"further occurrences suppressed", maxPerCode, d.Code)
			d.Related = nil
			listed = append(listed, d)
			truncated = true
		default:
			truncated = true
		}
		if len(listed) >= maxTotal {
			listed = append(listed, e.diagnostic(codeOutputCapped, "",
				fmt.Sprintf("diagnostic output capped at %d entries; "+
					"fix the errors and validate again for complete "+
					"output", maxTotal)))
			return listed, truncated || i < len(ds)-1
		}
	}
	return listed, truncated
}

func countDiagnostics(ds []Diagnostic) Counts {
	var c Counts
	for _, d := range ds {
		switch d.Severity {
		case SeverityError:
			c.Errors++
		case SeverityWarning:
			c.Warnings++
		default:
			c.Infos++
		}
	}
	return c
}
