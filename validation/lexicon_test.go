// OSIRIS JSON SDK - tests for the OSIRIS JSON Lexicon catalog named by
// a report.
//
// The bundles are built here from the embedded schema and diagnostic
// registry, with and without a synthetic catalog, so the tests do not
// depend on which catalog the SDK embeds.

package validation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go.osirisjson.org/sdk/internal/bundle"
)

const (
	testCatalog = `{"metadata":{"contract":"osirisjson-resource-lexicon",` +
		`"status":"draft","specification_version":"1.1.0"},"types":[]}`
	testCatalogTree = "https://example.org/r/tree/0123456789abcdef0123456789abcdef01234567/lexicon/v1.1"
)

// catalogEngine returns an engine whose bundle holds the embedded v1.0
// artifacts and, when withCatalog is set, testCatalog.
func catalogEngine(t *testing.T, withCatalog bool) *Engine {
	t.Helper()
	emb, err := bundle.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	schemaData, schemaID, err := emb.Schema("1.0")
	if err != nil {
		t.Fatal(err)
	}
	diagData, diagID, err := emb.Diagnostics("1.0")
	if err != nil {
		t.Fatal(err)
	}
	entries := []string{
		fmt.Sprintf(`{"kind":"schema","version":"1.0","path":"schema.json",`+
			`"sha256":%q,"source":{"url":%q}}`, schemaID.SHA256, schemaID.Source),
		fmt.Sprintf(`{"kind":"diagnostics","version":"1.0","path":"codes.json",`+
			`"sha256":%q}`, diagID.SHA256),
	}
	if withCatalog {
		entries = append(entries, fmt.Sprintf(`{"kind":"lexicon","version":"1.1",`+
			`"status":"draft","path":"registry.json","sha256":%q,`+
			`"source":{"url":%q}}`, catalogDigest(), testCatalogTree))
	}
	b, err := bundle.Load(fstest.MapFS{
		"schema.json":   {Data: schemaData},
		"codes.json":    {Data: diagData},
		"registry.json": {Data: []byte(testCatalog)},
		"manifest.json": {Data: []byte(`{"manifestVersion":1,"artifacts":[` +
			strings.Join(entries, ",") + `]}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	e, err := build(b, Config{})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func catalogDigest() string {
	sum := sha256.Sum256([]byte(testCatalog))
	return hex.EncodeToString(sum[:])
}

func TestReportLexicon(t *testing.T) {
	want := ArtifactIdentity{Kind: "lexicon", Version: "1.1",
		Status: "draft", SHA256: catalogDigest(), Source: testCatalogTree}
	tests := []struct {
		profile Profile
		catalog bool
		named   bool
	}{
		{ProfileBasic, true, false},
		{ProfileDefault, true, false},
		{ProfileStrict, true, true},
		{ProfileStrict, false, false},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s catalog %v", tt.profile, tt.catalog), func(t *testing.T) {
			e := catalogEngine(t, tt.catalog)
			// Two calls: changing one report must not affect the next.
			for range 2 {
				rep, err := e.Validate(context.Background(), []byte(validDoc),
					Options{Profile: tt.profile})
				if err != nil {
					t.Fatal(err)
				}
				if !rep.Conforms {
					t.Errorf("Conforms = false: %+v", rep.Diagnostics)
				}
				unavailable := tt.profile == ProfileStrict && !tt.catalog
				if slices.Contains(rep.LevelsUnavailable, 3) != unavailable ||
					slices.Contains(rep.LevelsRun, 3) != tt.named {
					t.Errorf("levels run %v, unavailable %v",
						rep.LevelsRun, rep.LevelsUnavailable)
				}
				if (rep.Lexicon != nil) != tt.named {
					t.Fatalf("Lexicon = %+v, want named %v", rep.Lexicon, tt.named)
				}
				if tt.named {
					if *rep.Lexicon != want {
						t.Errorf("Lexicon = %+v, want %+v", *rep.Lexicon, want)
					}
					rep.Lexicon.Version = "changed"
				}
			}
		})
	}
}
