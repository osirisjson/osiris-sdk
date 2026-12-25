// OSIRIS JSON SDK - tests for the osirisjson command.
//
// Tests run from the module root so paths in output are stable. Input
// documents come from the shared conformance corpus in
// testdata/conformance/v1.0. Expected-output tests compare standard
// output, standard error and the exit status with testdata/cli/*.txt;
// run "go test ./cmd/osirisjson -update" to rewrite them and review the
// diff. Parity tests check that the json output reports the same
// verdict, codes, pointers and messages as the validation package.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.osirisjson.org/sdk/internal/location"
	"go.osirisjson.org/sdk/internal/testguard"
	"go.osirisjson.org/sdk/validation"
)

var update = flag.Bool("update", false, "rewrite testdata/cli expected outputs")

// Paths relative to the module root.
const (
	corpus      = "testdata/conformance/v1.0"
	expectedOut = "testdata/cli"
)

// testVersion replaces the build-dependent engine version so expected
// outputs do not change with how the test binary was built.
const testVersion = "0.0.0-test"

func TestMain(m *testing.M) {
	testguard.Start()
	if err := os.Chdir(filepath.Join("..", "..")); err != nil {
		panic(err)
	}
	validation.EngineVersion = testVersion
	os.Exit(m.Run())
}

// runCmd runs the command with args and stdin, from the package
// directory and returns its outputs and exit status.
func runCmd(t *testing.T, stdin string, stdinTTY bool, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(context.Background(), args, env{
		stdin:    strings.NewReader(stdin),
		stdinTTY: stdinTTY,
		stdout:   &out,
		stderr:   &errOut,
		getenv:   func(string) string { return "" },
	})
	return out.String(), errOut.String(), code
}

func TestExpectedOutput(t *testing.T) {
	valid, err := os.ReadFile(corpus + "/valid/mixed-provider.json")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		stdin string
		args  []string
	}{
		{"valid-text", "", []string{"validate", corpus + "/valid/mixed-provider.json"}},
		{"valid-json", "", []string{"validate", "--format", "json", corpus + "/valid/mixed-provider.json"}},
		{"invalid-schema-text", "", []string{"validate", corpus + "/invalid-schema/bad-timestamp.json"}},
		{"invalid-schema-json", "", []string{"validate", "--format", "json", corpus + "/invalid-schema/bad-timestamp.json"}},
		{"invalid-graph-text", "", []string{"validate", corpus + "/invalid-graph/duplicate-resource-id.json"}},
		{"invalid-graph-json", "", []string{"validate", "--format=json", corpus + "/invalid-graph/duplicate-resource-id.json"}},
		{"invalid-graph-basic", "", []string{"validate", "--profile", "basic", corpus + "/invalid-graph/dangling-connection.json"}},
		{"malformed-text", "", []string{"validate", corpus + "/malformed/trailing-json.json"}},
		{"malformed-json", "", []string{"validate", "--format", "json", corpus + "/malformed/malformed-json.json"}},
		{"missing-json", "", []string{"validate", "--format", "json", corpus + "/missing.json"}},
		{"directory-text", "", []string{"validate", corpus + "/invalid-schema", corpus + "/malformed"}},
		{"directory-json", "", []string{"validate", corpus + "/invalid-graph", "--format", "json"}},
		{"stdin-text", string(valid), []string{"validate"}},
		{"stdin-dash-json", string(valid), []string{"validate", "--format", "json", "-"}},
		{"strict-valid-text", string(valid), []string{"validate", "--profile", "strict", "-"}},
		{"strict-valid-json", string(valid), []string{"validate", "--profile", "strict", "--format", "json", "-"}},
		{"strict-invalid-text", "", []string{"validate", "--profile", "strict", corpus + "/invalid-graph/duplicate-resource-id.json"}},
		{"strict-advice-text", "", []string{"validate", "--profile", "strict", corpus + "/valid/lexicon-advice.json"}},
		{"strict-advice-json", "", []string{"validate", "--profile", "strict", "--format", "json", corpus + "/valid/lexicon-advice.json"}},
		{"schema-version-hint", string(valid), []string{"validate", "--schema-version", "1.4.0"}},
		{"schema-semver", string(valid), []string{"validate", "--schema", "1.4.0"}},
		{"schema-conflict", "", []string{"validate", "--schema", "1.4.0", "--schema-version", "1.0.0", "x.json"}},
		{"local-schema-text", "", []string{"validate", "--schema", expectedOut + "/local.schema.json", corpus + "/valid/no-provider.json"}},
		{"local-schema-json", "", []string{"validate", "--format", "json", "--schema", expectedOut + "/local.schema.json", corpus + "/valid/no-provider.json"}},
		{"local-schema-missing", "", []string{"validate", "--schema", expectedOut + "/missing.schema.json", "x.json"}},
		{"local-schema-invalid", "", []string{"validate", "--schema", corpus + "/valid/no-provider.json", "x.json"}},
		{"verbose-schema-text", "", []string{"validate", "--verbose", corpus + "/invalid-schema/bad-timestamp.json"}},
		{"verbose-graph-text", "", []string{"validate", "--verbose", corpus + "/invalid-graph/duplicate-resource-id.json"}},
		{"color-always-text", "", []string{"validate", "--color", "always", corpus + "/invalid-graph/duplicate-resource-id.json", corpus + "/valid/no-provider.json"}},
		{"color-json", "", []string{"validate", "--color", "always", "--format", "json", corpus + "/valid/no-provider.json"}},
		{"color-invalid", "", []string{"validate", "--color", "sometimes", "x.json"}},
		{"usage-error", "", []string{"validate", "--format", "yaml", "x.json"}},
		{"unknown-flag", "", []string{"validate", "--colour", "never", "x.json"}},
		{"unknown-command", "", []string{"lint"}},
		{"stdin-twice", "", []string{"validate", "-", "-"}},
		{"no-args", "", nil},
		{"help", "", []string{"--help"}},
		{"validate-help", "", []string{"validate", "--help"}},
		{"version", "", []string{"--version"}},
		{"version-short", "", []string{"-v"}},
		{"validate-version", "", []string{"validate", "x.json", "-v"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkExpected(t, tt.name, tt.stdin, tt.args...)
		})
	}
}

// checkExpected runs the command with args and stdin and compares its
// exit status and outputs with testdata/cli/<name>.txt, or rewrites
// that file with -update.
func checkExpected(t *testing.T, name, stdin string, args ...string) {
	t.Helper()
	stdout, stderr, code := runCmd(t, stdin, false, args...)
	got := "exit " + strconv.Itoa(code) + "\n-- stdout --\n" +
		stdout + "-- stderr --\n" + stderr
	path := filepath.Join(expectedOut, name+".txt")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create)", err)
	}
	if got != string(want) {
		t.Errorf("output mismatch for %s\n--- got ---\n%s--- want ---\n%s",
			args, got, want)
	}
}

func TestExitStatus(t *testing.T) {
	const (
		valid = corpus + "/valid/mixed-provider.json"
		l1    = corpus + "/invalid-schema/bad-semver.json"
		l2    = corpus + "/invalid-graph/dangling-connection.json"
	)
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"valid", []string{valid}, exitOK},
		{"valid directory", []string{corpus + "/valid"}, exitOK},
		{"schema errors", []string{l1}, exitInvalid},
		{"graph errors", []string{l2}, exitInvalid},
		{"graph errors basic", []string{"--profile", "basic", l2}, exitOK},
		{"strict with errors", []string{"--profile", "strict", l2}, exitInvalid},
		{"strict without errors", []string{"--profile", "strict", valid}, exitOK},
		{"malformed", []string{corpus + "/malformed/malformed-json.json"}, exitOperational},
		{"worst wins", []string{valid, l1}, exitInvalid},
		{"operational beats invalid", []string{l1, corpus + "/missing.json"}, exitOperational},
		{"flags after inputs", []string{l2, "--profile", "basic"}, exitOK},
		{"double dash", []string{"--", valid}, exitOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, code := runCmd(t, "", true, append([]string{"validate"}, tt.args...)...)
			if code != tt.want {
				t.Errorf("exit %d, want %d", code, tt.want)
			}
		})
	}
}

func TestStdinTerminalWithoutInputs(t *testing.T) {
	stdout, stderr, code := runCmd(t, "", true, "validate")
	if code != exitOperational || stdout != "" ||
		!strings.Contains(stderr, "standard input is a terminal") {
		t.Errorf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
}

func TestEmptyDirectoryIsNotValidated(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := runCmd(t, "", true, "validate", dir)
	if code != exitOperational ||
		!strings.Contains(stderr, "directory contains no .json files") {
		t.Errorf("exit %d stderr %q", code, stderr)
	}
}

func TestJSONStdoutOnly(t *testing.T) {
	stdout, stderr, _ := runCmd(t, "", true, "validate", "--format", "json",
		corpus+"/valid", corpus+"/malformed", corpus+"/missing.json")
	if stderr != "" {
		t.Errorf("json mode wrote to stderr: %q", stderr)
	}
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if len(lines) != 8 { // 5 valid, 2 malformed, 1 missing
		t.Fatalf("got %d NDJSON lines, want 8:\n%s", len(lines), stdout)
	}
	for i, line := range lines {
		var env envelope
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			t.Fatalf("line %d: %v", i+1, err)
		}
		if env.EnvelopeVersion != envelopeVersion {
			t.Errorf("line %d: envelopeVersion %q", i+1, env.EnvelopeVersion)
		}
	}
}

// TestAPIParity checks that the json output and a direct
// [validation.Engine.Validate] call agree on every corpus document.
func TestAPIParity(t *testing.T) {
	eng, err := validation.New(validation.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range corpusFiles(t, "*") {
		for _, p := range []validation.Profile{validation.ProfileBasic,
			validation.ProfileDefault, validation.ProfileStrict} {
			t.Run(filepath.Base(file)+"/"+string(p), func(t *testing.T) {
				checkAPIParity(t, eng, file, p)
			})
		}
	}
}

// corpusFiles returns the corpus documents in the directories matching
// dir, leaving out expected/.
func corpusFiles(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(corpus, dir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(files, func(f string) bool {
		return filepath.Base(filepath.Dir(f)) == "expected"
	})
}

// checkAPIParity validates file under profile p through the package
// and the json output and compares the results.
func checkAPIParity(t *testing.T, eng *validation.Engine, file string, p validation.Profile) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	rep, pkgErr := eng.Validate(context.Background(), data,
		validation.Options{Profile: p})
	stdout, _, _ := runCmd(t, "", true, "validate",
		"--format", "json", "--profile", string(p), file)
	var env envelope
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatal(err)
	}
	if pkgErr != nil {
		if env.Status != statusOperational || env.Valid {
			t.Errorf("package error %v, CLI status %q", pkgErr, env.Status)
		}
		return
	}
	if env.Valid != rep.Conforms || env.Complete != rep.Complete ||
		env.Counts.Error != rep.Counts.Errors ||
		env.Report.InputSHA256 != rep.InputSHA256 {
		t.Errorf("CLI %+v disagrees with package %+v", env, rep)
	}
	if env.Diagnostics == nil || len(*env.Diagnostics) != len(rep.Diagnostics) {
		t.Fatalf("CLI diagnostics %v, package %v", env.Diagnostics, rep.Diagnostics)
	}
	for i, d := range *env.Diagnostics {
		a := rep.Diagnostics[i]
		if d.Code != a.Code || d.Pointer != a.Pointer || d.Message != a.Message {
			t.Errorf("diagnostic %d: CLI %+v, package %+v", i, d, a)
		}
	}
}

func TestUseColor(t *testing.T) {
	mk := func(tty bool, vars map[string]string) env {
		return env{stdoutTTY: tty, getenv: func(k string) string { return vars[k] }}
	}
	tests := []struct {
		mode string
		e    env
		want bool
	}{
		{colorAlways, mk(false, map[string]string{"NO_COLOR": "1"}), true},
		{colorNever, mk(true, nil), false},
		{colorAuto, mk(true, nil), true},
		{colorAuto, mk(false, nil), false},
		{colorAuto, mk(true, map[string]string{"NO_COLOR": "1"}), false},
		{colorAuto, mk(true, map[string]string{"TERM": "dumb"}), false},
	}
	for i, tt := range tests {
		if got := useColor(tt.mode, tt.e); got != tt.want {
			t.Errorf("%d: useColor(%s) = %v, want %v", i, tt.mode, got, tt.want)
		}
	}
}

func TestClip(t *testing.T) {
	tests := []struct {
		s            string
		start, width int
		want         string
	}{
		{"short", 0, 10, "short"},
		{"0123456789", 0, 4, "0123..."},
		{"0123456789", 3, 4, "...3456..."},
		{"0123456789", 6, 4, "...6789"},
		{"ab", 5, 4, "..."},
		{"xééy", 2, 2, "...é..."}, // start inside a rune
	}
	for _, tt := range tests {
		if got := clip(tt.s, tt.start, tt.width); got != tt.want {
			t.Errorf("clip(%q, %d, %d) = %q, want %q",
				tt.s, tt.start, tt.width, got, tt.want)
		}
	}
}

// TestDiagnosticsLocated checks that --verbose can place every
// diagnostic and related location the corpus produces.
func TestDiagnosticsLocated(t *testing.T) {
	eng, err := validation.New(validation.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range corpusFiles(t, "invalid-*") {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := eng.Validate(context.Background(), data,
			validation.Options{Profile: validation.ProfileStrict})
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for _, p := range reportPointers(rep) {
			if _, ok := location.Offset(data, p.pointer); !ok {
				t.Errorf("%s: %s pointer %q not located", file, p.code, p.pointer)
			}
		}
	}
}

// codePointer is one location a report names and the code of its
// diagnostic.
type codePointer struct{ code, pointer string }

// reportPointers lists the pointer and related pointers of every
// diagnostic in rep.
func reportPointers(rep validation.Report) []codePointer {
	var out []codePointer
	for _, d := range rep.Diagnostics {
		out = append(out, codePointer{d.Code, d.Pointer})
		for _, r := range d.Related {
			out = append(out, codePointer{d.Code, r.Pointer})
		}
	}
	return out
}
