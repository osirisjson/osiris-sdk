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

	Schema   ArtifactIdentity // OSIRIS JSON schema the document was checked against
	Registry ArtifactIdentity // OSIRIS JSON diagnostic registry the codes come from
	Profile  Profile          // effective profile

	LevelsRun []int // validation levels that ran, in order
	// LevelsUnavailable lists, in order, the levels the profile
	// selects that have no rules in this engine release. They run no
	// checks and do not prevent a verdict: strict lists Level 3.
	LevelsUnavailable []int

	// Complete reports whether the verdict is final for the profile:
	// every required level with rules ran, or a Level 1 failure
	// decided it.
	Complete bool
	// Conforms is true only when Complete is true and no error
	// diagnostics were found.
	Conforms bool

	// Counts covers every finding, including any beyond Truncated.
	// It excludes the V-DIAG-001 cap notice.
	Counts Counts
	// Diagnostics lists findings in deterministic order, capped as
	// described by [Limits]. When the total cap is reached a final
	// V-DIAG-001 notice follows the listed findings.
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
	// Source is the public URL the artifact was imported from, or
	// empty for an artifact maintained in this SDK, such as the
	// diagnostic registry.
	Source string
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
