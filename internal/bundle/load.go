// Package bundle loads the governed OSIRIS JSON artifacts the SDK
// validates against: the topology schema and, in later releases, the
// diagnostic registry and the taxonomy catalog.
//
// Artifacts are embedded at build time and described by a manifest
// that records each artifact's version, SHA-256 digest and the public
// URL it was imported from. [LoadEmbedded] verifies every digest, and
// that each schema's "$id" names its source URL, before any
// artifact is handed out, so a corrupted or hand-edited asset fails
// closed instead of producing validation results.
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
	Kind    string // "schema", "diagnostics" or "taxonomy"
	Version string // artifact version, e.g. "1.0"
	SHA256  string // lowercase hex digest of the artifact bytes
	Source  string // public URL the artifact was imported from
}

// A Bundle is a set of verified artifacts. It is immutable and safe
// for concurrent use.
type Bundle struct {
	schemas map[string]artifact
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
	b := &Bundle{schemas: make(map[string]artifact)}
	for _, e := range m.Artifacts {
		data, err := fs.ReadFile(fsys, path.Clean(e.Path))
		if err != nil {
			return nil, fmt.Errorf("bundle: read %s %s: %w",
				e.Kind, e.Version, err)
		}
		sum := sha256.Sum256(data)
		got := hex.EncodeToString(sum[:])
		if got != e.SHA256 {
			return nil, fmt.Errorf("bundle: %s %s digest mismatch: "+
				"manifest %s, content %s",
				e.Kind, e.Version, e.SHA256, got)
		}
		id := ArtifactIdentity{
			Kind:    e.Kind,
			Version: e.Version,
			SHA256:  got,
			Source:  e.Source.URL,
		}
		switch e.Kind {
		case "schema":
			if err := checkSchemaID(data, e.Source.URL); err != nil {
				return nil, fmt.Errorf("bundle: schema %s: %w",
					e.Version, err)
			}
			if _, dup := b.schemas[e.Version]; dup {
				return nil, fmt.Errorf("bundle: duplicate schema "+
					"version %s", e.Version)
			}
			b.schemas[e.Version] = artifact{id: id, data: data}
		default:
			return nil, fmt.Errorf("bundle: unsupported artifact "+
				"kind %q", e.Kind)
		}
	}
	return b, nil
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
			len(e.SHA256) != sha256.Size*2 ||
			!strings.HasPrefix(e.Source.URL, "https://") {
			return nil, fmt.Errorf("bundle: manifest artifact %d is "+
				"incomplete", i)
		}
	}
	return &m, nil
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
