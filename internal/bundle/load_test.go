// OSIRIS JSON SDK - tests for artifact loading and digest checks.

package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadEmbeddedSchema(t *testing.T) {
	b, err := LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded: %v", err)
	}
	data, id, err := b.Schema("1.0")
	if err != nil {
		t.Fatalf("Schema(1.0): %v", err)
	}
	if len(data) == 0 || id.Kind != "schema" || id.Version != "1.0" ||
		id.Source != "https://osirisjson.org/schema/v1.0/osiris.schema.json" {
		t.Fatalf("unexpected identity %+v (%d bytes)", id, len(data))
	}
	if _, _, err := b.Schema("9.9"); err == nil {
		t.Fatal("Schema(9.9): expected error")
	}
}

const testURL = "https://example.org/schema/v1.0/s.json"

// testSchema is a minimal schema whose "$id" matches testURL.
const testSchema = `{"$id":"` + testURL + `"}`

// testManifest returns a one-entry manifest for s.json with the
// given source URL and the digest of content.
func testManifest(url, content string) string {
	sum := sha256.Sum256([]byte(content))
	return fmt.Sprintf(`{"manifestVersion":1,"artifacts":[{"kind":`+
		`"schema","version":"1.0","path":"s.json","sha256":"%s",`+
		`"source":{"url":%q}}]}`, hex.EncodeToString(sum[:]), url)
}

func TestLoadEmbeddedDiagnostics(t *testing.T) {
	b, err := LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded: %v", err)
	}
	data, id, err := b.Diagnostics("1.0")
	if err != nil {
		t.Fatalf("Diagnostics(1.0): %v", err)
	}
	if len(data) == 0 || id.Kind != "diagnostics" || id.Version != "1.0" ||
		id.Source != "" {
		t.Fatalf("unexpected identity %+v (%d bytes)", id, len(data))
	}
	if _, _, err := b.Diagnostics("9.9"); err == nil {
		t.Fatal("Diagnostics(9.9): expected error")
	}
}

func TestLoadEmbeddedLexiconDiagnostics(t *testing.T) {
	b, err := LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded: %v", err)
	}
	data, id, err := b.LexiconDiagnostics("1.1")
	if err != nil {
		t.Fatalf("LexiconDiagnostics(1.1): %v", err)
	}
	if len(data) == 0 || id.Kind != "lexicon-diagnostics" ||
		id.Version != "1.1" || id.Status != "draft" ||
		!lexiconSource.MatchString(id.Source) {
		t.Fatalf("unexpected identity %+v (%d bytes)", id, len(data))
	}
	if _, _, err := b.LexiconDiagnostics("1.0"); err == nil {
		t.Fatal("LexiconDiagnostics(1.0): expected error")
	}
}

// TestEmbeddedAssetsListed checks that the manifest lists every file
// compiled into the binary, so no unverified file is embedded.
func TestEmbeddedAssetsListed(t *testing.T) {
	raw, err := embedded.ReadFile("assets/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := parseManifest(raw)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{"assets/manifest.json": true}
	for _, e := range m.Artifacts {
		listed["assets/"+e.Path] = true
	}
	err = fs.WalkDir(embedded, "assets", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !listed[p] {
			t.Errorf("%s is embedded but not in the manifest", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// emptyDigest is the SHA-256 digest of "{}".
var emptyDigest = func() string {
	sum := sha256.Sum256([]byte("{}"))
	return hex.EncodeToString(sum[:])
}()

// entryJSON returns a manifest entry for s.json, containing "{}", of
// the given kind, followed by the given extra members.
func entryJSON(kind, extra string) string {
	return fmt.Sprintf(`{"kind":%q,"version":"1.0","path":"s.json",`+
		`"sha256":"%s"%s}`, kind, emptyDigest, extra)
}

func manifestJSON(entries ...string) string {
	return `{"manifestVersion":1,"artifacts":[` +
		strings.Join(entries, ",") + `]}`
}

func TestLoadMaintainedArtifact(t *testing.T) {
	tests := []struct {
		name, manifest, want string
	}{
		{"diagnostics without source",
			manifestJSON(entryJSON("diagnostics", "")), ""},
		{"schema without source",
			manifestJSON(entryJSON("schema", "")), "no source URL"},
		{"non-https source", manifestJSON(entryJSON("diagnostics",
			`,"source":{"url":"http://example.org/c.json"}`)), "incomplete"},
		{"diagnostics with status", manifestJSON(entryJSON("diagnostics",
			`,"status":"draft"`)), "must not have a status"},
		{"unknown member", manifestJSON(entryJSON("diagnostics",
			`,"origin":{}`)), "unknown field"},
		{"duplicate version", manifestJSON(entryJSON("diagnostics", ""),
			entryJSON("diagnostics", "")), "duplicate diagnostics"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys := fstest.MapFS{
				"manifest.json": {Data: []byte(tt.manifest)},
				"s.json":        {Data: []byte("{}")},
			}
			_, err := Load(fsys)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("load: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want error containing %q", err, tt.want)
			}
		})
	}
}

func TestLoadRejects(t *testing.T) {
	tests := []struct {
		name     string
		manifest string
		content  string
		want     string
	}{
		{"digest mismatch", testManifest(testURL, testSchema),
			`{"$id":"` + testURL + `","x":1}`, "digest mismatch"},
		{"unknown field",
			`{"manifestVersion":1,"artifacts":[],"extra":1}`,
			"{}", "unknown field"},
		{"bad version",
			`{"manifestVersion":2,"artifacts":[]}`,
			"{}", "unsupported manifest version"},
		{"incomplete entry",
			`{"manifestVersion":1,"artifacts":[{"kind":"schema"}]}`,
			"{}", "incomplete"},
		{"missing source", testManifest("", testSchema),
			testSchema, "incomplete"},
		{"non-https source",
			testManifest("http://example.org/schema/v1.0/s.json", testSchema),
			testSchema, "incomplete"},
		{"$id mismatch",
			testManifest("https://example.net/other.json", testSchema),
			testSchema, "does not match source"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys := fstest.MapFS{
				"manifest.json": {Data: []byte(tt.manifest)},
				"s.json":        {Data: []byte(tt.content)},
			}
			_, err := Load(fsys)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want error containing %q", err, tt.want)
			}
		})
	}
}

func TestLoadAcceptsMatchingDigest(t *testing.T) {
	fsys := fstest.MapFS{
		"manifest.json": {Data: []byte(testManifest(testURL, testSchema))},
		"s.json":        {Data: []byte(testSchema)},
	}
	b, err := Load(fsys)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if _, id, _ := b.Schema("1.0"); id.Source != testURL {
		t.Fatalf("source %q, want %q", id.Source, testURL)
	}
}

// Synthetic OSIRIS JSON Lexicon files and their source tree.
const (
	testTree    = "https://example.org/r/tree/0123456789abcdef0123456789abcdef01234567/lexicon/v1.1"
	testCatalog = `{"metadata":{"contract":"osirisjson-resource-lexicon",` +
		`"status":"draft","specification_version":"1.1.0"},"types":[]}`
	testLogSchema = `{"$id":"osiris.log.schema.json"}`
	testLogCodes  = `{"metadata":{"contract":"osirisjson-log-record-codes",` +
		`"status":"draft","specification_version":"1.1.0"},"codes":{}}`
	testAuthoring = `{"metadata":{"contract":"osirisjson-lexicon-authoring-codes",` +
		`"status":"draft","specification_version":"1.1.0"},"codes":{}}`
)

// lexiconEntry returns a version 1.1 manifest entry for file, holding
// content, with the given kind, status and source URL.
func lexiconEntry(kind, file, content, status, url string) string {
	sum := sha256.Sum256([]byte(content))
	return fmt.Sprintf(`{"kind":%q,"version":"1.1","status":%q,"path":%q,`+
		`"sha256":"%s","source":{"url":%q}}`, kind, status, file,
		hex.EncodeToString(sum[:]), url)
}

func TestLoadLexiconFiles(t *testing.T) {
	fsys := fstest.MapFS{
		"manifest.json": {Data: []byte(manifestJSON(
			lexiconEntry("lexicon", "r.json", testCatalog, "draft", testTree),
			lexiconEntry("log-schema", "l.json", testLogSchema, "draft", testTree),
			lexiconEntry("lexicon-diagnostics", "a.json", testAuthoring, "draft", testTree),
			lexiconEntry("log-diagnostics", "c.json", testLogCodes, "draft", testTree)))},
		"r.json": {Data: []byte(testCatalog)},
		"l.json": {Data: []byte(testLogSchema)},
		"a.json": {Data: []byte(testAuthoring)},
		"c.json": {Data: []byte(testLogCodes)},
	}
	b, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		kind, content string
		get           func(string) ([]byte, ArtifactIdentity, error)
	}{
		{"lexicon", testCatalog, b.Lexicon},
		{"log-schema", testLogSchema, b.LogSchema},
		{"lexicon-diagnostics", testAuthoring, b.LexiconDiagnostics},
		{"log-diagnostics", testLogCodes, b.LogDiagnostics},
	} {
		data, id, err := tt.get("1.1")
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != tt.content || id.Kind != tt.kind ||
			id.Version != "1.1" || id.Status != "draft" ||
			id.Source != testTree || len(id.SHA256) != 64 {
			t.Errorf("%s: unexpected identity %+v", tt.kind, id)
		}
		if _, _, err := tt.get("1.0"); !errors.Is(err, ErrNotEmbedded) {
			t.Errorf("%s 1.0: got %v, want ErrNotEmbedded", tt.kind, err)
		}
	}
}

func TestLoadRejectsLexiconFiles(t *testing.T) {
	branch := "https://example.org/r/tree/main/lexicon/v1.1"
	other := strings.Replace(testTree, "0123", "3210", 1)
	catalog := func(content, status, url string) string {
		return lexiconEntry("lexicon", "r.json", content, status, url)
	}
	tests := []struct {
		name, content, want string
		entries             []string
	}{
		{"no status", testCatalog, "no status",
			[]string{catalog(testCatalog, "", testTree)}},
		{"no source", "{}", "full commit hash",
			[]string{entryJSON("lexicon", `,"status":"draft"`)}},
		{"branch source", testCatalog, "full commit hash",
			[]string{catalog(testCatalog, "draft", branch)}},
		{"other status", testCatalog, `has status "draft"`,
			[]string{catalog(testCatalog, "approved", testTree)}},
		{"not a catalog", testLogSchema, "has contract",
			[]string{catalog(testLogSchema, "draft", testTree)}},
		{"catalog as authoring registry", testCatalog, "has contract", []string{
			lexiconEntry("lexicon-diagnostics", "r.json", testCatalog, "draft", testTree)}},
		{"authoring registry from another source", testAuthoring, "different sources",
			[]string{lexiconEntry("lexicon-diagnostics", "r.json", testAuthoring, "draft", testTree),
				lexiconEntry("log-schema", "l.json", testLogSchema, "draft", other)}},
		{"authoring registry as log registry", testAuthoring, "has contract", []string{
			lexiconEntry("log-diagnostics", "r.json", testAuthoring, "draft", testTree)}},
		{"log registry from another source", testLogCodes, "different sources",
			[]string{lexiconEntry("log-diagnostics", "r.json", testLogCodes, "draft", testTree),
				lexiconEntry("log-schema", "l.json", testLogSchema, "draft", other)}},
		{"other specification", strings.Replace(testCatalog, "1.1.0", "1.10.0", 1),
			"targets specification version", []string{catalog(
				strings.Replace(testCatalog, "1.1.0", "1.10.0", 1), "draft", testTree)}},
		{"not a log schema", testCatalog, "$id", []string{
			lexiconEntry("log-schema", "r.json", testCatalog, "draft", testTree)}},
		{"different sources", testCatalog, "different sources", []string{
			catalog(testCatalog, "draft", testTree),
			lexiconEntry("log-schema", "l.json", testLogSchema, "draft", other)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys := fstest.MapFS{
				"manifest.json": {Data: []byte(manifestJSON(tt.entries...))},
				"r.json":        {Data: []byte(tt.content)},
				"s.json":        {Data: []byte("{}")},
				"l.json":        {Data: []byte(testLogSchema)},
			}
			_, err := Load(fsys)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want error containing %q", err, tt.want)
			}
		})
	}
}
