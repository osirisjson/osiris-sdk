// OSIRIS JSON SDK - log validation options, report and findings.
//
// Counts cover every finding. The listed findings are capped, because
// one mistake in an OSIRIS JSON Producer usually repeats on every line:
// at most Limits.MaxPerCode of any one code and Limits.MaxFindings in
// total. A capped finding is dropped as it is found, so memory use does
// not grow with the size of the log.

package logvalidation

import (
	"errors"

	"go.osirisjson.org/sdk/internal/location"
	"go.osirisjson.org/sdk/validation"
)

// Options configures one [Validator.Validate] call.
type Options struct {
	Limits Limits
}

// Limits bounds one validation. Zero fields use the defaults below.
type Limits struct {
	// MaxFindings caps the findings listed in the report. Report.Counts
	// and Report.Conforms cover every finding regardless of this cap.
	MaxFindings int
	// MaxPerCode caps the listed findings of any one code.
	MaxPerCode int
	// MaxLineBytes caps the length of one line. A longer line ends the
	// validation without a verdict.
	MaxLineBytes int
}

// Default limits, applied when the matching [Limits] field is zero.
const (
	DefaultMaxFindings = 500
	DefaultMaxPerCode  = 50
	// DefaultMaxLineBytes is 1 MiB, far above the size of a record of
	// the log contract, which prohibits raw payloads.
	DefaultMaxLineBytes = 1 << 20
)

func (l Limits) withDefaults() (Limits, error) {
	if l.MaxFindings < 0 || l.MaxPerCode < 0 || l.MaxLineBytes < 0 {
		return l, errors.New("logvalidation: negative limit")
	}
	if l.MaxFindings == 0 {
		l.MaxFindings = DefaultMaxFindings
	}
	if l.MaxPerCode == 0 {
		l.MaxPerCode = DefaultMaxPerCode
	}
	if l.MaxLineBytes == 0 {
		l.MaxLineBytes = DefaultMaxLineBytes
	}
	return l, nil
}

// A Report is the outcome of one [Validator.Validate] call.
type Report struct {
	ContractVersion string // see ContractVersion
	EngineVersion   string // see validation.EngineVersion
	InputSHA256     string // lowercase hex digest of the log
	// LogContractVersion is the version of the log contract records are
	// checked against.
	LogContractVersion string

	Schema   validation.ArtifactIdentity // log record schema
	Registry validation.ArtifactIdentity // registry of the L-* codes

	Lines int // lines read, blank ones included
	// Records is the number of lines that are not blank. A log without
	// records conforms; callers that expect records check this.
	Records int

	// Conforms is true when no error was found.
	Conforms bool
	// Counts covers every finding, including those Findings omits.
	Counts validation.Counts
	// Findings lists findings by line and, within a line, line rules
	// first and then by pointer, capped as described by [Limits].
	Findings []Finding
	// Truncated reports that Findings omits some findings.
	Truncated bool
}

// A Finding is one broken rule in a line of the log.
type Finding struct {
	// Code is the registered diagnostic code, e.g. "L-EVT-002".
	// Use [Validator.LookupCode] for its title and description.
	Code string
	// Severity is the severity of the finding, not of the log record.
	Severity validation.Severity
	Line     int // 1-based line
	// Column is the 1-based byte column of the value at Pointer. For
	// malformed JSON it is near the problem, or 1 when the line ends
	// too early.
	Column int
	// Pointer is the RFC 6901 JSON Pointer of the value within the
	// record; "" is the record itself.
	Pointer string
	// Event is the event of the record, or empty when the event is
	// unknown or the record was not read.
	Event string
	// Keyword is the failing JSON Schema keyword and SchemaPointer its
	// location in the log record schema, for findings of the schema.
	Keyword       string
	SchemaPointer string
	Message       string
}

// A collector gathers the findings of a log within its limits.
type collector struct {
	v         *Validator
	lim       Limits
	counts    validation.Counts
	perCode   map[string]int
	listed    []Finding
	truncated bool
}

// add records the findings of line number n.
func (c *collector) add(n int, line []byte, found []Finding) {
	for _, f := range found {
		e, _ := c.v.registry.Lookup(f.Code)
		f.Severity = validation.Severity(e.DefaultSeverity)
		switch f.Severity {
		case validation.SeverityError:
			c.counts.Errors++
		case validation.SeverityWarning:
			c.counts.Warnings++
		default:
			c.counts.Infos++
		}
		c.perCode[f.Code]++
		if c.perCode[f.Code] > c.lim.MaxPerCode ||
			len(c.listed) >= c.lim.MaxFindings {
			c.truncated = true
			continue
		}
		f.Line = n
		if f.Column == 0 {
			off, _ := location.Offset(line, f.Pointer)
			f.Column = off + 1
		}
		c.listed = append(c.listed, f)
	}
}
