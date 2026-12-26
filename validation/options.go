// OSIRIS JSON SDK - validation options, profiles and limits.

package validation

import "fmt"

// A Profile selects which validation levels a document must pass.
type Profile string

// Supported profiles.
const (
	// ProfileBasic runs validation Level 1 only.
	ProfileBasic Profile = "basic"
	// ProfileDefault runs validation Levels 1 and 2.
	// It is used when Options leaves Profile empty.
	ProfileDefault Profile = "default"
	// ProfileStrict runs validation Levels 1, 2 and 3. Level 3
	// findings are advice, warnings and info, so strict reaches the
	// same verdict as ProfileDefault.
	ProfileStrict Profile = "strict"
)

// Options configures one [Engine.Validate] call.
type Options struct {
	Profile Profile // empty means ProfileDefault
	// SchemaHint, when set, is a MAJOR.MINOR.PATCH version that
	// selects the schema in place of the document's "$schema" and
	// "version" members, such as a CLI --schema flag or an editor
	// workspace pin. A hint that is not SemVer or names an unsupported
	// MAJOR yields V-DOC-004.
	SchemaHint string
	Limits     Limits
}

// Limits bounds one validation. Zero fields use the defaults below.
type Limits struct {
	// MaxDiagnostics caps the diagnostics listed in the report; a
	// V-DIAG-001 notice is appended when the cap is reached.
	// Report.Counts and Report.Conforms are computed from every
	// finding regardless of this cap.
	MaxDiagnostics int
	// MaxPerCode caps the listed diagnostics of any one code; one
	// further entry notes that the rest were suppressed.
	MaxPerCode int
	// MaxSchemaSteps caps the subschema evaluations of Level 1 and,
	// separately, those of each property profile Level 3 applies.
	MaxSchemaSteps int
}

// Default limits, applied when the matching [Limits] field is zero.
//
// The limits bound only the diagnostics listed in [Report]; they never
// change the verdict or [Report.Counts], which always cover every
// finding. They keep reports readable and their size predictable when
// a document repeats one mistake many times, for example an OSIRIS JSON
// Producer that omits "id" from every resource.
const (
	// DefaultMaxDiagnostics is the default for Limits.MaxDiagnostics:
	// at most 500 diagnostics are listed, followed by one V-DIAG-001
	// notice. 500 is high enough to show every distinct problem in a
	// typical OSIRIS JSON document and low enough to stay practical in
	// a terminal, a CI log or an editor.
	DefaultMaxDiagnostics = 500
	// DefaultMaxPerCode is the default for Limits.MaxPerCode: at most
	// 50 diagnostics of any one code are listed, followed by one notice
	// that the rest were suppressed. This stops a single repeated error
	// from filling the list and hiding findings of other codes.
	DefaultMaxPerCode = 50
)

func (o Options) withDefaults() (Options, error) {
	switch o.Profile {
	case "":
		o.Profile = ProfileDefault
	case ProfileBasic, ProfileDefault, ProfileStrict:
	default:
		return o, fmt.Errorf("validation: unknown profile %q", o.Profile)
	}
	if o.Limits.MaxDiagnostics < 0 || o.Limits.MaxPerCode < 0 ||
		o.Limits.MaxSchemaSteps < 0 {
		return o, fmt.Errorf("validation: negative limit")
	}
	if o.Limits.MaxDiagnostics == 0 {
		o.Limits.MaxDiagnostics = DefaultMaxDiagnostics
	}
	if o.Limits.MaxPerCode == 0 {
		o.Limits.MaxPerCode = DefaultMaxPerCode
	}
	return o, nil
}
