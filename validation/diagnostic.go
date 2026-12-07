// OSIRIS JSON SDK - diagnostics.
//
// Level 1 schema errors are converted to Diagnostics here. Messages
// are fixed templates filled only with schema-defined text, never
// with document values, so diagnostics are safe to log.
//
// Governed OSIRIS V-* diagnostic codes are not assigned yet: they
// will come from the embedded diagnostic registry once its release is
// imported.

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
	Level    int      // validation level that produced it
	Severity Severity // error, warning or info
	// Pointer is the RFC 6901 JSON Pointer of the offending value;
	// "" is the document root.
	Pointer string
	// Keyword is the failing JSON Schema keyword (Level 1).
	Keyword string
	// SchemaPointer locates the failing keyword in the schema.
	SchemaPointer string
	Message       string
}

func schemaDiagnostics(errs []schema.Error) []Diagnostic {
	out := make([]Diagnostic, 0, len(errs))
	for _, e := range errs {
		out = append(out, Diagnostic{
			Level:         1,
			Severity:      SeverityError,
			Pointer:       e.InstanceLocation,
			Keyword:       e.Keyword,
			SchemaPointer: e.KeywordLocation,
			Message:       schemaMessage(e),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if c := comparePointers(out[i].Pointer, out[j].Pointer); c != 0 {
			return c < 0
		}
		return out[i].SchemaPointer < out[j].SchemaPointer
	})
	return out
}

func schemaMessage(e schema.Error) string {
	switch e.Keyword {
	case "required":
		return fmt.Sprintf("missing required property %q", e.Detail)
	case "type":
		return "expected type " + strings.ReplaceAll(e.Detail, ",", " or ")
	case "pattern":
		return fmt.Sprintf("value does not match pattern %q", e.Detail)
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
