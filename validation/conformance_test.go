// OSIRIS JSON SDK - conformance corpus tests.
//
// TestConformance runs every document of the shared corpus in
// testdata/conformance/v1.0 through [Engine.Validate] under the basic,
// default and strict profiles and compares the verdict, codes and
// pointers with expected/outcomes.json. A document without a strict
// expectation gets no Level 3 finding, so strict is held to the default
// expectation. The osirisjson
// command tests read the same corpus, so the package and the command
// are held to one expectation.

package validation

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// corpusDir is the shared conformance corpus, relative to this package.
const corpusDir = "../testdata/conformance/v1.0"

type expectedDiagnostic struct {
	Code    string `json:"code"`
	Pointer string `json:"pointer"`
}

type expectedProfile struct {
	Conforms    bool                 `json:"conforms"`
	Diagnostics []expectedDiagnostic `json:"diagnostics"`
}

// expectedOutcome is one document's entry in outcomes.json. A document
// is either refused as malformed JSON or has an outcome per profile;
// Strict is set only when it differs from Default.
type expectedOutcome struct {
	SyntaxError bool             `json:"syntaxError"`
	Basic       *expectedProfile `json:"basic"`
	Default     *expectedProfile `json:"default"`
	Strict      *expectedProfile `json:"strict"`
}

func TestConformance(t *testing.T) {
	outcomes := readOutcomes(t)
	seen := corpusDocuments(t)
	// Every corpus document needs an expectation and every expectation
	// needs a document.
	for name := range outcomes {
		if !seen[name] {
			t.Errorf("outcomes.json lists missing document %s", name)
		}
	}

	e := newEngine(t)
	for name := range seen {
		want, ok := outcomes[name]
		if !ok {
			t.Errorf("%s has no entry in outcomes.json", name)
			continue
		}
		doc, err := os.ReadFile(filepath.Join(corpusDir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		strict := want.Strict
		if strict == nil {
			strict = want.Default
		}
		for _, pc := range []struct {
			profile Profile
			want    *expectedProfile
		}{
			{ProfileBasic, want.Basic},
			{ProfileDefault, want.Default},
			{ProfileStrict, strict},
		} {
			t.Run(name+"/"+string(pc.profile), func(t *testing.T) {
				checkOutcome(t, e, doc, pc.profile, want.SyntaxError, pc.want)
			})
		}
	}
}

// readOutcomes reads expected/outcomes.json.
func readOutcomes(t *testing.T) map[string]expectedOutcome {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(corpusDir, "expected", "outcomes.json"))
	if err != nil {
		t.Fatal(err)
	}
	var outcomes map[string]expectedOutcome
	if err := json.Unmarshal(data, &outcomes); err != nil {
		t.Fatal(err)
	}
	return outcomes
}

// corpusDocuments returns the slash-separated paths of every corpus
// document outside expected/.
func corpusDocuments(t *testing.T) map[string]bool {
	t.Helper()
	seen := make(map[string]bool)
	err := filepath.WalkDir(corpusDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") {
			return err
		}
		rel, err := filepath.Rel(corpusDir, path)
		if err != nil || strings.HasPrefix(rel, "expected"+string(filepath.Separator)) {
			return err
		}
		seen[filepath.ToSlash(rel)] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return seen
}

// checkOutcome validates doc under profile and compares the result
// with the expectation.
func checkOutcome(t *testing.T, e *Engine, doc []byte, profile Profile, syntaxError bool, want *expectedProfile) {
	t.Helper()
	rep, err := e.Validate(context.Background(), doc, Options{Profile: profile})
	if syntaxError {
		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Fatalf("got err %v, want *SyntaxError", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if want == nil {
		t.Fatalf("no expectation for profile %s", profile)
	}
	if !rep.Complete || rep.Conforms != want.Conforms {
		t.Errorf("complete=%v conforms=%v, want conforms=%v",
			rep.Complete, rep.Conforms, want.Conforms)
	}
	got := make([]expectedDiagnostic, 0, len(rep.Diagnostics))
	for _, d := range rep.Diagnostics {
		got = append(got, expectedDiagnostic{d.Code, d.Pointer})
	}
	if !slices.Equal(got, want.Diagnostics) {
		t.Errorf("diagnostics %v, want %v", got, want.Diagnostics)
	}
}
