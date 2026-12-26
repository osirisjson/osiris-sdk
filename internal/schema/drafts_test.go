// OSIRIS JSON SDK - opt-in compilation check of the OSIRIS JSON v1.1
// draft schemas.
//
// The v1.1 core schema and OSIRIS JSON Lexicon are still drafts
// maintained in the OSIRIS JSON specification repository, so they are
// not copied here. Set OSIRIS_SPEC_DIR to the root of a checkout of
// that repository to compile, offline:
//
//   - schema/v1.1/osiris.schema.json
//   - every lexicon/v1.1/naming/*.json schema, registered together so
//     sibling references resolve, from its documented entry point and,
//     where defined, from #/$defs/proposals
//   - the properties_schema of every resource in
//     lexicon/v1.1/resources/network/*.json
//
// Without OSIRIS_SPEC_DIR the test is skipped.

package schema

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func specDir(t *testing.T) string {
	dir := os.Getenv("OSIRIS_SPEC_DIR")
	if dir == "" {
		t.Skip("OSIRIS_SPEC_DIR not set")
	}
	return dir
}

func fileURI(t *testing.T, path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}).String()
}

func TestDraftCoreSchemaV11(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(specDir(t), "schema", "v1.1",
		"osiris.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compile(data); err != nil {
		t.Fatalf("compile core v1.1 schema: %v", err)
	}
}

func TestDraftNamingSchemasV11(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(specDir(t), "lexicon", "v1.1",
		"naming", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no naming schemas: %v", err)
	}
	sort.Strings(files)
	c := NewCompiler()
	docs := make(map[string]map[string]any)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		uri := fileURI(t, f)
		if err := c.AddResource(uri, data); err != nil {
			t.Fatalf("%s: %v", filepath.Base(f), err)
		}
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		docs[uri] = doc
	}
	entries := 0
	for _, f := range files {
		uri := fileURI(t, f)
		refs := []string{uri}
		if defs, ok := docs[uri]["$defs"].(map[string]any); ok {
			if _, ok := defs["proposals"]; ok {
				refs = append(refs, uri+"#/$defs/proposals")
			}
		}
		for _, ref := range refs {
			if _, err := c.Compile(ref); err != nil {
				t.Errorf("%s: %v", filepath.Base(f), err)
			}
			entries++
		}
	}
	t.Logf("naming schemas: %d, entry points compiled: %d", len(files), entries)
}

func TestDraftNetworkPropertySchemasV11(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(specDir(t), "lexicon", "v1.1",
		"resources", "network", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no network modules: %v", err)
	}
	sort.Strings(files)
	total := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var module struct {
			Resources []struct {
				Type             string          `json:"type"`
				PropertiesSchema json.RawMessage `json:"properties_schema"`
			} `json:"resources"`
		}
		if err := json.Unmarshal(data, &module); err != nil {
			t.Fatalf("%s: %v", filepath.Base(f), err)
		}
		for i, r := range module.Resources {
			if len(r.PropertiesSchema) == 0 {
				continue
			}
			total++
			if _, err := Compile(r.PropertiesSchema); err != nil {
				t.Errorf("%s resources[%d] %s: %v", filepath.Base(f), i,
					r.Type, err)
			}
		}
	}
	t.Logf("network property schemas compiled: %d", total)
}
