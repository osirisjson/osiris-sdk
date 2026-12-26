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
	// Lexicon is the embedded OSIRIS JSON Lexicon catalog for Level 3.
	// It is set when the profile selects Level 3 and this release
	// embeds a catalog, otherwise nil. Level 3 does not run after a
	// Level 1 error: see LevelsRun.
	Lexicon *ArtifactIdentity
	Profile Profile // effective profile

	LevelsRun []int // validation levels that ran, in order
	// LevelsUnavailable lists, in order, the levels the profile
	// selects that this engine release cannot run. They run no checks
	// and do not prevent a verdict. It lists Level 3 for strict in a
	// release without an OSIRIS JSON Lexicon catalog.
	LevelsUnavailable []int

	// Complete reports whether the verdict is final for the profile:
	// every available level ran, or a Level 1 failure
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

// An ArtifactIdentity names the artifact a report was produced with:
// a verified governed artifact embedded in the SDK, or a local one
// supplied through [Config].
type ArtifactIdentity struct {
	Kind string // "schema", "diagnostics" or "lexicon"
	// Version is the artifact version, e.g. "1.0". For a local
	// artifact it is the version of the embedded artifact it replaces.
	Version string
	// Status is the publication status of an OSIRIS JSON Lexicon
	// catalog, such as "draft", and empty for other artifacts.
	Status string
	SHA256 string // lowercase hex digest of the artifact
	// Source is the public URL the artifact was imported from, or
	// empty for an artifact maintained in this SDK, such as the
	// diagnostic registry. For an OSIRIS JSON Lexicon catalog it is the
	// source tree it was generated from, at one commit. For a local
	// artifact it is the source the caller named, such as a file path.
	Source string
	// Local reports that the artifact was supplied by the caller and
	// not verified against the SDK manifest. A report naming a local
	// artifact is not a canonical OSIRIS JSON verdict.
	Local bool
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
