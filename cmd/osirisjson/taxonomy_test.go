// OSIRIS JSON SDK - tests for the osirisjson taxonomy check command.
//
// Taxonomy trees come from testdata/taxonomy: valid/ passes every
// check, invalid/ carries errors in a family and in the log contract
// and warnings in one module. Each tree is laid out like the OSIRIS
// JSON specification repository, with the core schema at
// schema/v1.1/osiris.schema.json two levels above the taxonomy root
// taxonomy/v1.1. Expected outputs live in testdata/cli/taxonomy-*.txt.

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.osirisjson.org/sdk/internal/taxonomy"
)

// Taxonomy roots relative to the module root.
const (
	taxValid   = "testdata/taxonomy/valid/taxonomy/v1.1"
	taxInvalid = "testdata/taxonomy/invalid/taxonomy/v1.1"
)

func TestTaxonomyExpectedOutput(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"taxonomy-valid-text", []string{"taxonomy", "check", taxValid}},
		{"taxonomy-valid-json", []string{"taxonomy", "check", "--format", "json", taxValid}},
		{"taxonomy-invalid-text", []string{"taxonomy", "check", taxInvalid}},
		{"taxonomy-invalid-json", []string{"taxonomy", "check", "--format", "json", taxInvalid}},
		{"taxonomy-invalid-draft", []string{"taxonomy", "check", "--mode", "draft", taxInvalid}},
		{"taxonomy-family-text", []string{"taxonomy", "check", taxInvalid + "/resources/network"}},
		{"taxonomy-module-warnings", []string{"taxonomy", "check", taxInvalid + "/resources/network/interfaces.json"}},
		{"taxonomy-log-text", []string{"taxonomy", "check", taxInvalid + "/log"}},
		{"taxonomy-naming-text", []string{"taxonomy", "check", taxInvalid + "/naming"}},
		{"taxonomy-verbose-text", []string{"taxonomy", "check", "--verbose", taxInvalid + "/log/log.json"}},
		{"taxonomy-color-text", []string{"taxonomy", "check", "--color", "always", taxInvalid + "/log"}},
		{"taxonomy-not-a-source", []string{"taxonomy", "check", taxInvalid + "/registry.json"}},
		{"taxonomy-misplaced-module", []string{"taxonomy", "check", taxInvalid + "/resources/routers.json"}},
		{"taxonomy-misplaced-module-json", []string{"taxonomy", "check", "--format", "json", taxInvalid + "/resources/routers.json"}},
		{"taxonomy-nested-module", []string{"taxonomy", "check", taxInvalid + "/resources/network/archive/old.json"}},
		{"taxonomy-nested-dir", []string{"taxonomy", "check", taxInvalid + "/resources/network/archive"}},
		{"taxonomy-family-readme", []string{"taxonomy", "check", taxInvalid + "/resources/network/README.md"}},
		{"taxonomy-family-without-modules", []string{"taxonomy", "check", taxInvalid + "/resources/drafts"}},
		{"taxonomy-no-root", []string{"taxonomy", "check", "testdata/conformance"}},
		{"taxonomy-no-root-json", []string{"taxonomy", "check", "--format", "json", "testdata/conformance"}},
		{"taxonomy-missing-path", []string{"taxonomy", "check", taxInvalid + "/resources/storage"}},
		{"taxonomy-two-roots", []string{"taxonomy", "check", taxValid, taxInvalid}},
		{"taxonomy-bad-mode", []string{"taxonomy", "check", "--mode", "strict", taxValid}},
		{"taxonomy-stdin", []string{"taxonomy", "check", "-"}},
		{"taxonomy-unknown-command", []string{"taxonomy", "generate"}},
		{"taxonomy-no-command", []string{"taxonomy"}},
		{"taxonomy-help", []string{"taxonomy", "--help"}},
		{"taxonomy-check-help", []string{"taxonomy", "check", "--help"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkExpected(t, tt.name, "", tt.args...)
		})
	}
}

func TestTaxonomyExitStatus(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"valid root", []string{taxValid}, exitOK},
		{"valid family", []string{taxValid + "/resources/network"}, exitOK},
		{"invalid root", []string{taxInvalid}, exitInvalid},
		{"invalid family", []string{taxInvalid + "/resources/network"}, exitInvalid},
		{"invalid log", []string{taxInvalid + "/log"}, exitInvalid},
		{"warnings only", []string{taxInvalid + "/resources/network/interfaces.json"}, exitOK},
		{"clean naming", []string{taxInvalid + "/naming"}, exitOK},
		{"several paths", []string{taxInvalid + "/naming", taxInvalid + "/log"}, exitInvalid},
		{"flags after paths", []string{taxInvalid + "/log", "--format", "json"}, exitInvalid},
		{"no root", []string{"testdata"}, exitOperational},
		{"missing path", []string{taxInvalid + "/missing.json"}, exitOperational},
		{"outside sources", []string{taxInvalid + "/registry.json"}, exitOperational},
		{"misplaced module", []string{taxInvalid + "/resources/routers.json"}, exitOperational},
		{"nested module", []string{taxInvalid + "/resources/network/archive/old.json"}, exitOperational},
		{"nested directory", []string{taxInvalid + "/resources/network/archive"}, exitOperational},
		{"family readme", []string{taxInvalid + "/resources/network/README.md"}, exitOperational},
		{"family without modules", []string{taxInvalid + "/resources/drafts"}, exitOperational},
		{"valid module", []string{taxValid + "/resources/network/devices.json"}, exitOK},
		{"invalid module", []string{taxInvalid + "/resources/network/devices.json"}, exitInvalid},
		{"valid log contract", []string{taxValid + "/log/log.json"}, exitOK},
		{"invalid log contract", []string{taxInvalid + "/log/log.json"}, exitInvalid},
		{"one bad path among good", []string{taxInvalid + "/log", taxInvalid + "/resources/routers.json"}, exitOperational},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"taxonomy", "check", "--color", "never"}, tt.args...)
			_, _, code := runCmd(t, "", true, args...)
			if code != tt.want {
				t.Errorf("exit %d, want %d", code, tt.want)
			}
		})
	}
}

// TestTaxonomyDefaultPath checks that the working directory is checked
// when no path is given.
func TestTaxonomyDefaultPath(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(filepath.Join(taxInvalid, "log")); err != nil {
		t.Fatal(err)
	}
	stdout, _, code := runCmd(t, "", true, "taxonomy", "check", "--color", "never")
	if code != exitInvalid || !strings.HasPrefix(stdout, ".: failed") ||
		!strings.Contains(stdout, "    ../log/log.json#/events/") {
		t.Errorf("exit %d stdout %q", code, stdout)
	}
}

// TestTaxonomyMissingCoreSchema checks that a taxonomy tree without
// the core schema beside it is not checked.
func TestTaxonomyMissingCoreSchema(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "taxonomy", "v1.1")
	if err := os.CopyFS(root, os.DirFS(taxValid)); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"text", "json"} {
		stdout, stderr, code := runCmd(t, "", true, "taxonomy", "check",
			"--format", format, root)
		if code != exitOperational ||
			!strings.Contains(stdout+stderr, "core schema not found") {
			t.Errorf("%s: exit %d stdout %q stderr %q", format, code, stdout, stderr)
		}
	}
}

// TestTaxonomyJSONParity checks that the json output reports the
// findings of the taxonomy package, in the same order, and locates
// each one in its source.
func TestTaxonomyJSONParity(t *testing.T) {
	for _, mode := range []string{modeDocumented, modeDraft} {
		t.Run(mode, func(t *testing.T) {
			stdout, _, _ := runCmd(t, "", true, "taxonomy", "check",
				"--format", "json", "--mode", mode, taxInvalid)
			var env taxonomyEnvelope
			if err := json.Unmarshal([]byte(stdout), &env); err != nil {
				t.Fatal(err)
			}
			res := &taxonomyResult{sources: make(map[string][]byte)}
			c, opErr := newTaxonomyChecker(taxInvalid, res)
			if opErr != nil {
				t.Fatal(opErr.Message)
			}
			opts := taxonomy.Options{}
			if mode == modeDraft {
				opts.Mode = taxonomy.Draft
			}
			want, err := c.Check(context.Background(), os.DirFS(taxInvalid), opts)
			if err != nil {
				t.Fatal(err)
			}
			if env.Findings == nil || len(*env.Findings) != len(want) {
				t.Fatalf("got %d findings, want %d", len(*env.Findings), len(want))
			}
			for i, f := range *env.Findings {
				w := want[i]
				if f.Code != w.Code || f.Severity != w.Severity ||
					f.File != taxInvalid+"/"+w.File || f.Pointer != w.Pointer ||
					f.Message != w.Message || f.SchemaLocation != w.SchemaLocation {
					t.Errorf("finding %d: got %+v, want %+v", i, f, w)
				}
				if f.Line == 0 || f.Column == 0 {
					t.Errorf("finding %d: %s#%s not located", i, f.File, f.Pointer)
				}
			}
		})
	}
}

func TestTaxonomyScope(t *testing.T) {
	tests := []struct {
		rel  string
		dir  bool
		in   []string
		out  []string
		fail bool
	}{
		{rel: ".", dir: true, in: []string{"log/log.json", "resources/", "registry.json"}},
		{rel: "resources", dir: true,
			in:  []string{"resources/", "resources/network/devices.json"},
			out: []string{"naming/resources.properties.network.json"}},
		{rel: "resources/network", dir: true,
			in:  []string{"resources/network/devices.json", "naming/resources.properties.network.json"},
			out: []string{"resources/", "resources/networking/x.json", "naming/properties.json"}},
		{rel: "resources/network/devices.json",
			in:  []string{"resources/network/devices.json"},
			out: []string{"resources/network/interfaces.json"}},
		{rel: "naming", dir: true,
			in:  []string{"naming/properties.json"},
			out: []string{"log/log.json"}},
		{rel: "registry.json", fail: true},
		{rel: "validate", dir: true, fail: true},
		{rel: "resources/routers.json", fail: true},
		{rel: "resources/network/README.md", fail: true},
		{rel: "resources/network/sub", dir: true, fail: true},
		{rel: "resources/empty", dir: true, fail: true},
		{rel: "naming/sub", dir: true, fail: true},
		{rel: "log/other.json", fail: true},
	}
	for _, tt := range tests {
		t.Run(tt.rel, func(t *testing.T) {
			sc := &scope{files: make(map[string]bool), sources: map[string]bool{
				"naming/properties.json":         true,
				"resources/network/devices.json": true,
				"log/log.json":                   true,
			}}
			opErr := sc.add(tt.rel, tt.dir)
			if (opErr != nil) != tt.fail {
				t.Fatalf("add error %v, want failure %v", opErr, tt.fail)
			}
			for _, f := range tt.in {
				if !sc.contains(f) {
					t.Errorf("%s not in scope", f)
				}
			}
			for _, f := range tt.out {
				if sc.contains(f) {
					t.Errorf("%s in scope", f)
				}
			}
		})
	}
}
