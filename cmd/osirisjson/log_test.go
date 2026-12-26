// OSIRIS JSON SDK - tests for the osirisjson log validate command.
//
// Logs come from testdata/log: valid/ holds the example records of the
// OSIRIS JSON Producer log contract, invalid/ a log with one mistake per
// line. Expected outputs live in testdata/cli/log-*.txt.

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.osirisjson.org/sdk/logvalidation"
)

// Logs relative to the module root.
const (
	logValid   = "testdata/log/valid/contract-examples.jsonl"
	logInvalid = "testdata/log/invalid/producer-mistakes.jsonl"
)

func TestLogExpectedOutput(t *testing.T) {
	valid, err := os.ReadFile(logValid)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		stdin string
		args  []string
	}{
		{"log-valid-text", "", []string{"log", "validate", logValid}},
		{"log-valid-json", "", []string{"log", "validate", "--format", "json", logValid}},
		{"log-invalid-text", "", []string{"log", "validate", logInvalid}},
		{"log-invalid-json", "", []string{"log", "validate", "--format", "json", logInvalid}},
		{"log-verbose-text", "", []string{"log", "validate", "--verbose", logInvalid}},
		{"log-color-text", "", []string{"log", "validate", "--color", "always", logInvalid}},
		{"log-several-text", "", []string{"log", "validate", "testdata/log/valid", logInvalid, "missing.jsonl"}},
		{"log-stdin-text", string(valid), []string{"log", "validate"}},
		{"log-empty-text", "", []string{"log", "validate", "-"}},
		{"log-missing-json", "", []string{"log", "validate", "--format", "json", "missing.jsonl"}},
		{"log-no-logs", "", []string{"log", "validate", "testdata/log"}},
		{"log-long-line", strings.Repeat("a", logvalidation.DefaultMaxLineBytes+1), []string{"log", "validate"}},
		{"log-stdin-twice", "", []string{"log", "validate", "-", "-"}},
		{"log-bad-format", "", []string{"log", "validate", "--format", "yaml", logValid}},
		{"log-unknown-command", "", []string{"log", "tail"}},
		{"log-no-command", "", []string{"log"}},
		{"log-help", "", []string{"log", "--help"}},
		{"log-validate-help", "", []string{"log", "validate", "--help"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkExpected(t, tt.name, tt.stdin, tt.args...)
		})
	}
}

func TestLogTerminalWithoutInputs(t *testing.T) {
	stdout, stderr, code := runCmd(t, "", true, "log", "validate")
	if code != exitOperational || stdout != "" ||
		!strings.Contains(stderr, "standard input is a terminal") {
		t.Errorf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
}

func TestLogTruncated(t *testing.T) {
	log := strings.Repeat("x\n", 60)
	stdout, _, code := runCmd(t, log, false, "log", "validate")
	if code != exitInvalid || !strings.Contains(stdout, "invalid, 60 errors, 60 records") ||
		!strings.Contains(stdout, "note: 50 of 60 findings listed, at most 50 per code") {
		t.Errorf("exit %d stdout %q", code, stdout)
	}
}

// TestLogParity checks that the json output and the package agree.
func TestLogParity(t *testing.T) {
	v, err := logvalidation.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{logValid, logInvalid} {
		f, err := os.Open(filepath.FromSlash(file))
		if err != nil {
			t.Fatal(err)
		}
		rep, err := v.Validate(context.Background(), f, logvalidation.Options{})
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		stdout, _, code := runCmd(t, "", true, "log", "validate", "--format", "json", file)
		var env logEnvelope
		if err := json.Unmarshal([]byte(stdout), &env); err != nil {
			t.Fatal(err)
		}
		if env.Valid != rep.Conforms || (code == exitOK) != rep.Conforms ||
			env.Records != rep.Records || env.Counts.Error != rep.Counts.Errors ||
			env.Report.InputSHA256 != rep.InputSHA256 || len(*env.Findings) != len(rep.Findings) {
			t.Fatalf("%s: CLI %+v, package %+v", file, env, rep)
		}
		for i, f := range *env.Findings {
			p := rep.Findings[i]
			if f.Code != p.Code || f.Line != p.Line || f.Column != p.Column ||
				f.Pointer != p.Pointer || f.Message != p.Message {
				t.Errorf("%s: finding %d: CLI %+v, package %+v", file, i, f, p)
			}
		}
	}
}
