// OSIRIS JSON SDK - test of the published T-* reference.
//
// The OSIRIS JSON Lexicon guideline lists every T-* code with its
// severity and title. This test compares that list with the codes the
// checker emits and the embedded registry, so the guideline cannot fall
// behind when a registry is imported or a check is added.

package lexicon

import (
	"os"
	"regexp"
	"testing"
)

const guideline = "../../docs/guidelines/v1.0/OSIRIS-JSON-SDK-LEXICON.md"

// guidelineRow matches the first three cells of a reference table row.
var guidelineRow = regexp.MustCompile(
	"(?m)^\\| `(T-[A-Z]+-[0-9]{3})` \\| ([a-z]+) \\| ([^|]+) \\|")

func TestGuidelineListsEmittedCodes(t *testing.T) {
	data, err := os.ReadFile(guideline)
	if err != nil {
		t.Fatal(err)
	}
	reg := embeddedRegistry(t)
	emitted := make(map[string]bool)
	for _, c := range emittedCodes {
		emitted[c] = true
	}
	listed := make(map[string]bool)
	for _, m := range guidelineRow.FindAllStringSubmatch(string(data), -1) {
		code, severity, title := m[1], m[2], m[3]
		if listed[code] {
			t.Errorf("%s is listed twice", code)
		}
		listed[code] = true
		if !emitted[code] {
			t.Errorf("%s is listed but the checker does not emit it", code)
			continue
		}
		e, _ := reg.Lookup(code)
		if severity != e.DefaultSeverity {
			t.Errorf("%s: severity %q, registry has %q", code, severity,
				e.DefaultSeverity)
		}
		if title != e.Title {
			t.Errorf("%s: title %q, registry has %q", code, title, e.Title)
		}
	}
	for _, c := range emittedCodes {
		if !listed[c] {
			t.Errorf("%s is not listed", c)
		}
	}
}
