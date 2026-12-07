// OSIRIS JSON SDK - validation report and errors.

package validation

import (
	"errors"
	"fmt"
)

// A Report is the outcome of one [Engine.Validate] call.
type Report struct {
	ContractVersion string // see ContractVersion
	EngineVersion   string // see EngineVersion
	InputSHA256     string // lowercase hex digest of the input bytes
	DeclaredVersion string // the document's "version" member, if a string

	Schema  ArtifactIdentity // schema the document was checked against
	Profile Profile          // effective profile

	LevelsRun []int // validation levels that ran, in order

	// Complete reports whether the verdict is final for the profile
	// every required level ran, or a Level 1 failure decided it.
	Complete bool
	// Conforms is true only when Complete is true and no error
	// diagnostics were found.
	Conforms bool

	// Counts covers every finding, including any beyond Truncated.
	Counts Counts
	// Diagnostics lists findings in deterministic order, at most
	// Limits.MaxDiagnostics entries.
	Diagnostics []Diagnostic
	// Truncated reports that Diagnostics omits some findings.
	Truncated bool
}

// Counts tallies findings by severity.
type Counts struct {
	Errors   int
	Warnings int
	Infos    int
}

// An ArtifactIdentity names a verified governed artifact.
type ArtifactIdentity struct {
	Kind    string // "schema", "diagnostics" or "taxonomy"
	Version string // artifact version, e.g. "1.0"
	SHA256  string // lowercase hex digest of the artifact
	Source  string // public URL it was published at
}

// ErrBudgetExceeded is returned when validation exceeds its limits
// before reaching a verdict.
var ErrBudgetExceeded = errors.New("validation: budget exceeded")

// A SyntaxError reports input that is not exactly one well-formed
// JSON value in UTF-8. Offset is the byte offset of the problem. The
// message never quotes input content.
type SyntaxError struct {
	Offset int64
	err    error
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("validation: %v", e.err)
}

func (e *SyntaxError) Unwrap() error { return e.err }
