// OSIRIS JSON SDK - official JSON Schema Test Suite runner.
//
// Runs the vendored subset of the JSON Schema Test Suite (see
// testdata/JSON-Schema-Test-Suite/SOURCE.md) for dialect 2020-12
// with format assertion enabled, following the upstream runner
// algorithm: filter by "compatibility" and "tags", register the case's
// inline "externalSchemas" with a Compiler created for that case only,
// compile the case schema, then check every test's expected validity.
//
// A case whose schema uses a feature outside the supported subset
// (Compile returns ErrUnsupported) is skipped and listed with -v.
// Every vendored file must run at least one case, and every case
// that runs must pass.

package schema

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const suiteDir = "testdata/JSON-Schema-Test-Suite/tests"

// dialectUnderTest is the Test Suite release number for 2020-12.
const dialectUnderTest = 2020

type suiteFile struct {
	Tests []suiteCase `json:"tests"`
}

type suiteCase struct {
	Description     string                     `json:"description"`
	Compatibility   string                     `json:"compatibility"`
	Tags            []string                   `json:"tags"`
	ExternalSchemas map[string]json.RawMessage `json:"externalSchemas"`
	Schema          json.RawMessage            `json:"schema"`
	Tests           []suiteTest                `json:"tests"`
}

type suiteTest struct {
	Description string          `json:"description"`
	Data        json.RawMessage `json:"data"`
	Valid       bool            `json:"valid"`
}

func TestJSONSchemaTestSuite(t *testing.T) {
	var files []string
	err := filepath.WalkDir(suiteDir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".json") {
			files = append(files, p)
		}
		return err
	})
	if err != nil || len(files) == 0 {
		t.Fatalf("read suite: %v (%d files)", err, len(files))
	}
	var totalRun, totalSkip, totalTests int
	for _, path := range files {
		name := strings.TrimPrefix(path, suiteDir+"/")
		t.Run(name, func(t *testing.T) {
			ran, skipped, tests := runSuiteFile(t, path)
			totalRun += ran
			totalSkip += skipped
			totalTests += tests
			if ran == 0 {
				t.Errorf("no applicable case ran (%d skipped)", skipped)
			}
		})
	}
	t.Logf("cases run: %d, cases skipped: %d, tests passed: %d",
		totalRun, totalSkip, totalTests)
}

func runSuiteFile(t *testing.T, path string) (ran, skipped, tests int) {
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f suiteFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, c := range f.Tests {
		if !compatible(c.Compatibility, dialectUnderTest) ||
			slices.Contains(c.Tags, "format-annotation") {
			continue
		}
		s, skip := compileSuiteCase(t, c)
		if skip {
			skipped++
			continue
		}
		if s == nil {
			continue
		}
		ran++
		tests += runSuiteTests(t, s, c)
	}
	return ran, skipped, tests
}

// compileSuiteCase compiles the schema of case c. It reports skip for
// a case outside the supported subset and returns a nil schema after
// reporting a compile failure.
func compileSuiteCase(t *testing.T, c suiteCase) (s *Schema, skip bool) {
	t.Helper()
	comp := NewCompiler()
	err := comp.AddResource("", c.Schema)
	for uri, raw := range c.ExternalSchemas {
		if err != nil {
			break
		}
		err = comp.AddResource(uri, raw)
	}
	if err != nil {
		t.Errorf("case %q: register: %v", c.Description, err)
		return nil, false
	}
	s, err = comp.Compile("")
	if errors.Is(err, ErrUnsupported) {
		t.Logf("skip %q: %v", c.Description, err)
		return nil, true
	}
	if err != nil {
		t.Errorf("case %q: compile: %v", c.Description, err)
		return nil, false
	}
	return s, false
}

// runSuiteTests validates every test of case c against s and returns
// how many passed.
func runSuiteTests(t *testing.T, s *Schema, c suiteCase) (passed int) {
	t.Helper()
	for _, tc := range c.Tests {
		inst, err := Decode(tc.Data)
		if err != nil {
			t.Errorf("%q / %q: decode data: %v",
				c.Description, tc.Description, err)
			continue
		}
		errs, err := s.Validate(context.Background(), inst, Limits{})
		if err != nil {
			t.Errorf("%q / %q: validate: %v",
				c.Description, tc.Description, err)
			continue
		}
		if got := len(errs) == 0; got != tc.Valid {
			t.Errorf("%q / %q: valid = %v, want %v (errors %+v)",
				c.Description, tc.Description, got, tc.Valid, errs)
			continue
		}
		passed++
	}
	return passed
}

// compatible implements the upstream "Compatibility matching"
// pseudocode from the Test Suite validation README.
func compatible(spec string, version int) bool {
	if spec == "" {
		return true
	}
	valid := true
	for constraint := range strings.SplitSeq(spec, ",") {
		op, num := "", constraint
		for _, p := range []string{"<=", "="} {
			if strings.HasPrefix(constraint, p) {
				op, num = p, constraint[len(p):]
				break
			}
		}
		v, err := strconv.Atoi(num)
		if err != nil {
			return false
		}
		switch op {
		case "":
			valid = version >= v
		case "<=":
			valid = version <= v
		case "=":
			valid = version == v
		}
		if version <= v {
			break
		}
	}
	return valid
}

func TestCompatible(t *testing.T) {
	tests := []struct {
		spec string
		want bool
	}{
		{"", true}, {"2019", true}, {"2020", true}, {"9999", false},
		{"=2020", true}, {"=2019", false}, {"<=2019", false},
		{"6,<=2019", false}, {"7,<=2020", true}, {"=3,7", true},
		{"<=3,7", true}, {"4,<=6,9999", false}, {"3,<=4", false},
	}
	for _, tt := range tests {
		if got := compatible(tt.spec, 2020); got != tt.want {
			t.Errorf("compatible(%q) = %v, want %v", tt.spec, got, tt.want)
		}
	}
}
