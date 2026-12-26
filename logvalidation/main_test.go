// OSIRIS JSON SDK - test binary setup for package logvalidation.
//
// TestMain installs the memory and stack guard of internal/testguard
// before the tests run, so a runaway test stops early with a report
// instead of exhausting the machine.

package logvalidation

import (
	"os"
	"testing"

	"go.osirisjson.org/sdk/internal/testguard"
)

func TestMain(m *testing.M) {
	testguard.Start()
	os.Exit(m.Run())
}
