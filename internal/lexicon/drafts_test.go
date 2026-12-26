// OSIRIS JSON SDK - opt-in check of the OSIRIS JSON v1.1 draft
// OSIRIS JSON Lexicon sources.
//
// The v1.1 OSIRIS JSON Lexicon and core schema are still drafts
// maintained in the OSIRIS JSON specification repository, so they are
// not copied here. Set OSIRIS_SPEC_DIR to the root of a checkout of
// that repository to check lexicon/v1.1 offline, in both modes, against
// schema/v1.1/osiris.schema.json. The test fails on an operational
// error and logs every finding; the drafts may still have findings.
//
// Without OSIRIS_SPEC_DIR the test is skipped.

package lexicon

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDraftLexiconV11(t *testing.T) {
	dir := os.Getenv("OSIRIS_SPEC_DIR")
	if dir == "" {
		t.Skip("OSIRIS_SPEC_DIR not set")
	}
	core, err := os.ReadFile(filepath.Join(dir, "schema", "v1.1",
		"osiris.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := New(embeddedRegistry(t), core)
	if err != nil {
		t.Fatal(err)
	}
	root := os.DirFS(filepath.Join(dir, "lexicon", "v1.1"))
	for _, mode := range []Mode{Documented, Draft} {
		fs, err := c.Check(context.Background(), root, Options{Mode: mode})
		if err != nil {
			t.Fatalf("mode %d: %v", mode, err)
		}
		counts := make(map[string]int)
		for _, f := range fs {
			counts[f.Code]++
			t.Logf("mode %d: %s %s %s#%s %s", mode, f.Code, f.Severity,
				f.File, f.Pointer, f.Message)
		}
		t.Logf("mode %d: %d findings %v", mode, len(fs), counts)
	}
}
