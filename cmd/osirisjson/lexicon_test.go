// OSIRIS JSON SDK - tests for the osirisjson lexicon check command.
//
// OSIRIS JSON Lexicon trees come from testdata/lexicon: valid/ passes
// every check, invalid/ carries errors in a category and in the log
// contract and warnings in one module. Each tree is laid out like the
// OSIRIS JSON Specification repository, with the core schema at
// schema/v1.1/osiris.schema.json two levels above the OSIRIS JSON
// Lexicon root lexicon/v1.1. Expected outputs live in
// testdata/cli/lexicon-*.txt.

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"go.osirisjson.org/sdk/internal/bundle"
	"go.osirisjson.org/sdk/internal/lexicon"
)

// OSIRIS JSON Lexicon roots relative to the module root.
const (
	taxValid   = "testdata/lexicon/valid/lexicon/v1.1"
	taxInvalid = "testdata/lexicon/invalid/lexicon/v1.1"
)

func TestLexiconExpectedOutput(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"lexicon-valid-text", []string{"lexicon", "check", taxValid}},
		{"lexicon-valid-json", []string{"lexicon", "check", "--format", "json", taxValid}},
		{"lexicon-invalid-text", []string{"lexicon", "check", taxInvalid}},
		{"lexicon-invalid-json", []string{"lexicon", "check", "--format", "json", taxInvalid}},
		{"lexicon-invalid-draft", []string{"lexicon", "check", "--mode", "draft", taxInvalid}},
		{"lexicon-category-text", []string{"lexicon", "check", taxInvalid + "/resources/network"}},
		{"lexicon-module-warnings", []string{"lexicon", "check", taxInvalid + "/resources/network/interfaces.json"}},
		{"lexicon-log-text", []string{"lexicon", "check", taxInvalid + "/log"}},
		{"lexicon-naming-text", []string{"lexicon", "check", taxInvalid + "/naming"}},
		{"lexicon-verbose-text", []string{"lexicon", "check", "--verbose", taxInvalid + "/log/log.json"}},
		{"lexicon-color-text", []string{"lexicon", "check", "--color", "always", taxInvalid + "/log"}},
		{"lexicon-not-a-source", []string{"lexicon", "check", taxInvalid + "/registry.json"}},
		{"lexicon-misplaced-module", []string{"lexicon", "check", taxInvalid + "/resources/routers.json"}},
		{"lexicon-misplaced-module-json", []string{"lexicon", "check", "--format", "json", taxInvalid + "/resources/routers.json"}},
		{"lexicon-nested-module", []string{"lexicon", "check", taxInvalid + "/resources/network/archive/old.json"}},
		{"lexicon-nested-dir", []string{"lexicon", "check", taxInvalid + "/resources/network/archive"}},
		{"lexicon-category-readme", []string{"lexicon", "check", taxInvalid + "/resources/network/README.md"}},
		{"lexicon-category-without-modules", []string{"lexicon", "check", taxInvalid + "/resources/drafts"}},
		{"lexicon-no-root", []string{"lexicon", "check", "testdata/conformance"}},
		{"lexicon-no-root-json", []string{"lexicon", "check", "--format", "json", "testdata/conformance"}},
		{"lexicon-missing-path", []string{"lexicon", "check", taxInvalid + "/resources/storage"}},
		{"lexicon-two-roots", []string{"lexicon", "check", taxValid, taxInvalid}},
		{"lexicon-bad-mode", []string{"lexicon", "check", "--mode", "strict", taxValid}},
		{"lexicon-stdin", []string{"lexicon", "check", "-"}},
		{"lexicon-unknown-command", []string{"lexicon", "publish"}},
		{"lexicon-no-command", []string{"lexicon"}},
		{"lexicon-help", []string{"lexicon", "--help"}},
		{"lexicon-check-help", []string{"lexicon", "check", "--help"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkExpected(t, tt.name, "", tt.args...)
		})
	}
}

func TestLexiconExitStatus(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"valid root", []string{taxValid}, exitOK},
		{"valid category", []string{taxValid + "/resources/network"}, exitOK},
		{"invalid root", []string{taxInvalid}, exitInvalid},
		{"invalid category", []string{taxInvalid + "/resources/network"}, exitInvalid},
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
		{"category readme", []string{taxInvalid + "/resources/network/README.md"}, exitOperational},
		{"category without modules", []string{taxInvalid + "/resources/drafts"}, exitOperational},
		{"valid module", []string{taxValid + "/resources/network/devices.json"}, exitOK},
		{"invalid module", []string{taxInvalid + "/resources/network/devices.json"}, exitInvalid},
		{"valid log contract", []string{taxValid + "/log/log.json"}, exitOK},
		{"invalid log contract", []string{taxInvalid + "/log/log.json"}, exitInvalid},
		{"one bad path among good", []string{taxInvalid + "/log", taxInvalid + "/resources/routers.json"}, exitOperational},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"lexicon", "check", "--color", "never"}, tt.args...)
			_, _, code := runCmd(t, "", true, args...)
			if code != tt.want {
				t.Errorf("exit %d, want %d", code, tt.want)
			}
		})
	}
}

// TestLexiconDefaultPath checks that the working directory is checked
// when no path is given.
func TestLexiconDefaultPath(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(filepath.Join(taxInvalid, "log")); err != nil {
		t.Fatal(err)
	}
	stdout, _, code := runCmd(t, "", true, "lexicon", "check", "--color", "never")
	if code != exitInvalid || !strings.HasPrefix(stdout, ".: failed") ||
		!strings.Contains(stdout, "    ../log/log.json#/events/") {
		t.Errorf("exit %d stdout %q", code, stdout)
	}
}

// TestLexiconMissingCoreSchema checks that an OSIRIS JSON Lexicon tree
// without the core schema beside it is not checked.
func TestLexiconMissingCoreSchema(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "lexicon", "v1.1")
	if err := os.CopyFS(root, os.DirFS(taxValid)); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"text", "json"} {
		stdout, stderr, code := runCmd(t, "", true, "lexicon", "check",
			"--format", format, root)
		if code != exitOperational ||
			!strings.Contains(stdout+stderr, "core schema not found") {
			t.Errorf("%s: exit %d stdout %q stderr %q", format, code, stdout, stderr)
		}
	}
}

// TestLexiconEmbeddedCoreSchema checks that a core schema held by the
// bundle is used, and named by its published URL, even without one
// beside the OSIRIS JSON Lexicon root.
func TestLexiconEmbeddedCoreSchema(t *testing.T) {
	const (
		url  = "https://example.org/schema/v1.1/osiris.schema.json"
		tree = "https://example.org/r/tree/0123456789abcdef0123456789abcdef01234567/lexicon/v1.1"
	)
	data, err := os.ReadFile("testdata/lexicon/valid/schema/v1.1/osiris.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	// The published schema carries its URL as "$id".
	core := strings.Replace(string(data), "{", `{"$id":"`+url+`",`, 1)
	diag, err := os.ReadFile("internal/bundle/assets/lexicon/v1.1/validate/authoring.json")
	if err != nil {
		t.Fatal(err)
	}
	digest := func(b []byte) string {
		sum := sha256.Sum256(b)
		return hex.EncodeToString(sum[:])
	}
	b, err := bundle.Load(fstest.MapFS{
		"core.json":      {Data: []byte(core)},
		"authoring.json": {Data: diag},
		"manifest.json": {Data: []byte(fmt.Sprintf(`{"manifestVersion":1,"artifacts":[`+
			`{"kind":"schema","version":"1.1","path":"core.json","sha256":%q,"source":{"url":%q}},`+
			`{"kind":"lexicon-diagnostics","version":"1.1","status":"draft","path":"authoring.json",`+
			`"sha256":%q,"source":{"url":%q}}]}`,
			digest([]byte(core)), url, digest(diag), tree))},
	})
	if err != nil {
		t.Fatal(err)
	}
	res := &lexiconResult{sources: make(map[string][]byte)}
	c, opErr := newBundleChecker(b, t.TempDir(), res)
	if opErr != nil {
		t.Fatal(opErr.Message)
	}
	want := jsonArtifact{Kind: "schema", Version: "1.1",
		SHA256: digest([]byte(core)), Source: url}
	if res.core != want {
		t.Errorf("core schema %+v, want %+v", res.core, want)
	}
	findings, err := c.Check(context.Background(), os.DirFS(taxValid), lexicon.Options{})
	if err != nil || len(findings) != 0 {
		t.Errorf("findings %v, error %v", findings, err)
	}
}

// TestLexiconJSONParity checks that the json output reports the
// findings of the lexicon package, in the same order, and locates
// each one in its source.
func TestLexiconJSONParity(t *testing.T) {
	for _, mode := range []string{modeDocumented, modeDraft} {
		t.Run(mode, func(t *testing.T) {
			stdout, _, _ := runCmd(t, "", true, "lexicon", "check",
				"--format", "json", "--mode", mode, taxInvalid)
			var env lexiconEnvelope
			if err := json.Unmarshal([]byte(stdout), &env); err != nil {
				t.Fatal(err)
			}
			res := &lexiconResult{sources: make(map[string][]byte)}
			c, opErr := newLexiconChecker(taxInvalid, res)
			if opErr != nil {
				t.Fatal(opErr.Message)
			}
			opts := lexicon.Options{}
			if mode == modeDraft {
				opts.Mode = lexicon.Draft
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

func TestLexiconScope(t *testing.T) {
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
