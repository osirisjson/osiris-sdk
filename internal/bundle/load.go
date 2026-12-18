// Package bundle loads the governed OSIRIS JSON artifacts the SDK
// validates against: the topology schema, the diagnostic registry, the
// taxonomy authoring diagnostic registry and, in later releases, the
// taxonomy catalog once OSIRIS JSON v1.1 specification will be released.
//
// Artifacts are embedded at build time and described by a manifest
// that records each artifact's version and SHA-256 digest. A schema
// also records the public URL it was imported from; the diagnostic
// registry is maintained in this repository and has no source.
// [LoadEmbedded] verifies every digest, and that each schema's "$id"
// names its source URL, before any artifact is handed out, so a
// corrupted or hand-edited asset fails closed instead of producing
// validation results.
//
// The package never performs network or arbitrary file access.
package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// An ArtifactIdentity names one verified artifact.
type ArtifactIdentity struct {
	// Kind is "schema", "diagnostics", "taxonomy-diagnostics" or
	// "taxonomy".
	Kind    string
	Version string // artifact version, e.g. "1.0"
	SHA256  string // lowercase hex digest of the artifact bytes
	// Source is the public URL the artifact was imported from, or
	// empty for an artifact maintained in this repository.
	Source string
}

// A Bundle is a set of verified artifacts. It is immutable and safe
// for concurrent use.
type Bundle struct {
	schemas      map[string]artifact
	diagnostics  map[string]artifact
	taxonomyDiag map[string]artifact
}

type artifact struct {
	id   ArtifactIdentity
	data []byte
}

// LoadEmbedded verifies and returns the artifacts embedded in the
// SDK binary.
func LoadEmbedded() (*Bundle, error) {
	sub, err := fs.Sub(embedded, "assets")
	if err != nil {
		return nil, fmt.Errorf("bundle: open embedded assets: %w", err)
	}
	return load(sub)
}

// load reads manifest.json from fsys and verifies every artifact it
// lists.
func load(fsys fs.FS) (*Bundle, error) {
	raw, err := fs.ReadFile(fsys, "manifest.json")
	if err != nil {
		return nil, fmt.Errorf("bundle: read manifest: %w", err)
	}
	m, err := parseManifest(raw)
	if err != nil {
		return nil, err
	}
	b := &Bundle{
		schemas:      make(map[string]artifact),
		diagnostics:  make(map[string]artifact),
		taxonomyDiag: make(map[string]artifact),
	}
	for _, e := range m.Artifacts {
		if err := b.add(fsys, e); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// add reads and verifies the artifact described by manifest entry e
// and adds it to b.
func (b *Bundle) add(fsys fs.FS, e manifestEntry) error {
	data, err := fs.ReadFile(fsys, path.Clean(e.Path))
	if err != nil {
		return fmt.Errorf("bundle: read %s %s: %w", e.Kind, e.Version, err)
	}
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if got != e.SHA256 {
		return fmt.Errorf("bundle: %s %s digest mismatch: "+
			"manifest %s, content %s", e.Kind, e.Version, e.SHA256, got)
	}
	id := ArtifactIdentity{Kind: e.Kind, Version: e.Version, SHA256: got}
	var set map[string]artifact
	switch e.Kind {
	case "schema":
		if err := checkSchemaSource(e, data); err != nil {
			return err
		}
		id.Source = e.Source.URL
		set = b.schemas
	case "diagnostics":
		set = b.diagnostics
	case "taxonomy-diagnostics":
		set = b.taxonomyDiag
	default:
		return fmt.Errorf("bundle: unsupported artifact kind %q", e.Kind)
	}
	if _, dup := set[e.Version]; dup {
		return fmt.Errorf("bundle: duplicate %s version %s",
			e.Kind, e.Version)
	}
	set[e.Version] = artifact{id: id, data: data}
	return nil
}

// checkSchemaSource checks that a schema entry names its source URL and
// that the schema's $id matches it.
func checkSchemaSource(e manifestEntry, data []byte) error {
	if e.Source == nil {
		return fmt.Errorf("bundle: schema %s has no source URL", e.Version)
	}
	if err := checkSchemaID(data, e.Source.URL); err != nil {
		return fmt.Errorf("bundle: schema %s: %w", e.Version, err)
	}
	return nil
}

// Schema returns the bytes and identity of the topology schema with
// the given version. The returned slice must not be modified.
func (b *Bundle) Schema(version string) ([]byte, ArtifactIdentity, error) {
	a, ok := b.schemas[version]
	if !ok {
		return nil, ArtifactIdentity{},
			fmt.Errorf("bundle: no schema version %q", version)
	}
	return a.data, a.id, nil
}

// Diagnostics returns the bytes and identity of the diagnostic
// registry with the given version. The returned slice must not be
// modified.
func (b *Bundle) Diagnostics(version string) ([]byte, ArtifactIdentity, error) {
	a, ok := b.diagnostics[version]
	if !ok {
		return nil, ArtifactIdentity{},
			fmt.Errorf("bundle: no diagnostics version %q", version)
	}
	return a.data, a.id, nil
}

// TaxonomyDiagnostics returns the bytes and identity of the taxonomy
// authoring diagnostic registry with the given version. The returned
// slice must not be modified.
func (b *Bundle) TaxonomyDiagnostics(version string) ([]byte, ArtifactIdentity, error) {
	a, ok := b.taxonomyDiag[version]
	if !ok {
		return nil, ArtifactIdentity{},
			fmt.Errorf("bundle: no taxonomy diagnostics version %q", version)
	}
	return a.data, a.id, nil
}

// parseManifest decodes and checks the manifest structure. Unknown
// fields are rejected so a newer manifest format is not misread.
func parseManifest(raw []byte) (*manifest, error) {
	var m manifest
	dec := json.NewDecoder(bytesReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("bundle: decode manifest: %w", err)
	}
	if m.ManifestVersion != 1 {
		return nil, fmt.Errorf("bundle: unsupported manifest version %d",
			m.ManifestVersion)
	}
	for i, e := range m.Artifacts {
		if e.Kind == "" || e.Version == "" || e.Path == "" ||
			!isHex(e.SHA256, sha256.Size*2) ||
			(e.Source != nil && !strings.HasPrefix(e.Source.URL, "https://")) {
			return nil, fmt.Errorf("bundle: manifest artifact %d is "+
				"incomplete", i)
		}
	}
	return &m, nil
}

// isHex reports whether s is n lowercase hexadecimal digits.
func isHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// checkSchemaID reports an error unless the schema's "$id" equals
// the URL the manifest says it was imported from. This catches a
// schema copied from somewhere other than its published location.
func checkSchemaID(data []byte, url string) error {
	var doc struct {
		ID string `json:"$id"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	if doc.ID != url {
		return fmt.Errorf("$id %q does not match source %q", doc.ID, url)
	}
	return nil
}
