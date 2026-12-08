// OSIRIS JSON SDK - engine version from Go build information.
//
// EngineVersion (engine.go) is set at link time for release binaries.
// Every other build, a Go program importing the validation package or
// an "osirisjson" installed with "go install", takes the version of
// the go.osirisjson.org/sdk module from runtime/debug.ReadBuildInfo,
// so reports name the SDK release that produced them without a
// release-time source edit.

package validation

import (
	"runtime/debug"
	"strings"
)

// modulePath is the SDK module whose version EngineVersion reports.
const modulePath = "go.osirisjson.org/sdk"

// develVersion is reported when no module version is known: a build
// without version control information (such as a test binary), a
// local replace or a binary without build information. It is the
// label Go itself uses for such builds.
const develVersion = "(devel)"

// moduleVersion returns the version of the SDK module in info, with
// the leading "v" removed, or develVersion. The SDK is either the
// main module (go install, or the SDK's own commands and tests) or a
// dependency, possibly replaced.
func moduleVersion(info *debug.BuildInfo, ok bool) string {
	if !ok || info == nil {
		return develVersion
	}
	m := &info.Main
	if m.Path != modulePath {
		m = nil
		for _, d := range info.Deps {
			if d.Path == modulePath {
				m = d
				if d.Replace != nil {
					m = d.Replace
				}
				break
			}
		}
	}
	if m == nil || m.Version == "" || m.Version == develVersion {
		return develVersion
	}
	return strings.TrimPrefix(m.Version, "v")
}
