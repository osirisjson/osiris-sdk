// OSIRIS JSON SDK - tests for artifact loading and digest checks.

package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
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

func TestLoadEmbeddedTaxonomyDiagnostics(t *testing.T) {
	b, err := LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded: %v", err)
	}
	data, id, err := b.TaxonomyDiagnostics("1.1")
	if err != nil {
		t.Fatalf("TaxonomyDiagnostics(1.1): %v", err)
	}
	if len(data) == 0 || id.Kind != "taxonomy-diagnostics" ||
		id.Version != "1.1" || id.Source != "" {
		t.Fatalf("unexpected identity %+v (%d bytes)", id, len(data))
	}
	if _, _, err := b.TaxonomyDiagnostics("1.0"); err == nil {
		t.Fatal("TaxonomyDiagnostics(1.0): expected error")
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
			_, err := load(fsys)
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
			_, err := load(fsys)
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
	b, err := load(fsys)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if _, id, _ := b.Schema("1.0"); id.Source != testURL {
		t.Fatalf("source %q, want %q", id.Source, testURL)
	}
}
