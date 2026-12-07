// OSIRIS JSON SDK - validation options, profiles and limits.

package validation

import "fmt"

// A Profile selects which validation levels a document must pass.
type Profile string

// Supported profiles, matching the existing toolbox CLI.
const (
	// ProfileBasic runs OSIRIS Level 1 only.
	ProfileBasic Profile = "basic"
	// ProfileDefault runs OSIRIS Levels 1 and 2.
	// It is used when Options leaves Profile empty.
	ProfileDefault Profile = "default"
	// ProfileStrict runs OSIRIS Levels 1, 2 and 3.
	ProfileStrict Profile = "strict"
)

// Options configures one [Engine.Validate] call.
type Options struct {
	Profile Profile // empty means ProfileDefault
	Limits  Limits
}

// Limits bounds one validation. Zero fields use the defaults below.
type Limits struct {
	// MaxDiagnostics caps the diagnostics listed in the report.
	// Report.Counts and Report.Conforms are computed from every
	// finding regardless of this cap.
	MaxDiagnostics int
	// MaxSchemaSteps caps Level 1 subschema evaluations.
	MaxSchemaSteps int
}

// DefaultMaxDiagnostics matches the reference toolbox default.
const DefaultMaxDiagnostics = 500

func (o Options) withDefaults() (Options, error) {
	switch o.Profile {
	case "":
		o.Profile = ProfileDefault
	case ProfileBasic, ProfileDefault, ProfileStrict:
	default:
		return o, fmt.Errorf("validation: unknown profile %q", o.Profile)
	}
	if o.Limits.MaxDiagnostics < 0 || o.Limits.MaxSchemaSteps < 0 {
		return o, fmt.Errorf("validation: negative limit")
	}
	if o.Limits.MaxDiagnostics == 0 {
		o.Limits.MaxDiagnostics = DefaultMaxDiagnostics
	}
	return o, nil
}
