// Package bundle loads the governed OSIRIS JSON artifacts the SDK
// validates against: the topology schema, the diagnostic registry and
// the files of the OSIRIS JSON Lexicon, which are its authoring
// diagnostic registry and, generated from its sources, its catalog and
// the log record schema.
//
// Artifacts are embedded at build time and described by a manifest
// that records each artifact's version and SHA-256 digest. A schema
// also records the public URL it was imported from. An OSIRIS JSON
// Lexicon file records its publication status and the source tree it
// comes from, at one commit. The diagnostic registry is maintained in
// this repository and has no source.
//
// [LoadEmbedded] verifies every digest, and that each artifact agrees
// with its manifest entry, before any artifact is handed out, so a
// corrupted or hand-edited asset fails closed instead of producing
// validation results. An artifact the SDK does not embed yet is
// reported as [ErrNotEmbedded] when it is requested.
//
// The package never performs network or arbitrary file access.
package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Artifact kinds, as written in the manifest.
const (
	kindSchema             = "schema"
	kindDiagnostics        = "diagnostics"
	kindLexiconDiagnostics = "lexicon-diagnostics"
	kindLogDiagnostics     = "log-diagnostics"
	kindLexicon            = "lexicon"
	kindLogSchema          = "log-schema"
)

// ErrNotEmbedded is wrapped by the error returned for an artifact that
// the bundle does not hold.
var ErrNotEmbedded = errors.New("not embedded")

// An ArtifactIdentity names one verified artifact.
type ArtifactIdentity struct {
	// Kind is "schema", "diagnostics", "lexicon-diagnostics",
	// "log-diagnostics", "lexicon" or "log-schema".
	Kind    string
	Version string // artifact version, e.g. "1.0"
	// Status is the publication status of an OSIRIS JSON Lexicon file,
	// such as "draft", and empty for other artifacts.
	Status string
	SHA256 string // lowercase hex digest of the artifact bytes
	// Source is the public URL the artifact was imported from, or
	// empty for an artifact maintained in this repository. For a
	// OSIRIS JSON Lexicon file it is the source tree at one commit.
	Source string
}

// A Bundle is a set of verified artifacts. It is immutable and safe
// for concurrent use.
type Bundle struct {
	artifacts map[artifactKey]artifact
}

type artifactKey struct{ kind, version string }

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
	return Load(sub)
}

// Load reads manifest.json from fsys and verifies every artifact it
// lists. [LoadEmbedded] calls it with the embedded assets; other
// callers are tests that need artifacts the SDK does not embed.
func Load(fsys fs.FS) (*Bundle, error) {
	raw, err := fs.ReadFile(fsys, "manifest.json")
	if err != nil {
		return nil, fmt.Errorf("bundle: read manifest: %w", err)
	}
	m, err := parseManifest(raw)
	if err != nil {
		return nil, err
	}
	b := &Bundle{artifacts: make(map[artifactKey]artifact)}
	for _, e := range m.Artifacts {
		if err := b.add(fsys, e); err != nil {
			return nil, err
		}
	}
	if err := b.checkLexiconSources(); err != nil {
		return nil, err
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
	switch e.Kind {
	case kindSchema:
		err = checkSchemaSource(e, data)
	case kindLexicon, kindLogSchema, kindLexiconDiagnostics,
		kindLogDiagnostics:
		err = checkLexiconFile(e, data)
	case kindDiagnostics:
		if e.Status != "" {
			err = fmt.Errorf("bundle: %s %s must not have a status",
				e.Kind, e.Version)
		}
	default:
		return fmt.Errorf("bundle: unsupported artifact kind %q", e.Kind)
	}
	if err != nil {
		return err
	}
	id := ArtifactIdentity{Kind: e.Kind, Version: e.Version,
		Status: e.Status, SHA256: got}
	if e.Source != nil {
		id.Source = e.Source.URL
	}
	key := artifactKey{e.Kind, e.Version}
	if _, dup := b.artifacts[key]; dup {
		return fmt.Errorf("bundle: duplicate %s version %s",
			e.Kind, e.Version)
	}
	b.artifacts[key] = artifact{id: id, data: data}
	return nil
}

// checkSchemaSource checks that a schema entry names its source URL and
// that the schema's $id matches it.
func checkSchemaSource(e manifestEntry, data []byte) error {
	if e.Status != "" {
		return fmt.Errorf("bundle: schema %s must not have a status",
			e.Version)
	}
	if e.Source == nil {
		return fmt.Errorf("bundle: schema %s has no source URL", e.Version)
	}
	if err := checkSchemaID(data, e.Source.URL); err != nil {
		return fmt.Errorf("bundle: schema %s: %w", e.Version, err)
	}
	return nil
}

// lexiconSource matches the source URL of an OSIRIS JSON Lexicon file:
// a tree of a repository at a full commit hash, so the source cannot
// change.
var lexiconSource = regexp.MustCompile(`/tree/[0-9a-f]{40}/`)

// lexiconContracts maps each kind of OSIRIS JSON Lexicon file that has
// a metadata object to the contract the object must name.
var lexiconContracts = map[string]string{
	kindLexicon:            "osirisjson-resource-lexicon",
	kindLexiconDiagnostics: "osirisjson-lexicon-authoring-codes",
	kindLogDiagnostics:     "osirisjson-log-record-codes",
}

// checkLexiconFile checks that the entry of an OSIRIS JSON Lexicon file
// names its status and its source tree at one commit, and that the file
// is the kind of file the entry says it is.
func checkLexiconFile(e manifestEntry, data []byte) error {
	name := e.Kind + " " + e.Version
	if e.Status == "" {
		return fmt.Errorf("bundle: %s has no status", name)
	}
	if e.Source == nil || !lexiconSource.MatchString(e.Source.URL) {
		return fmt.Errorf("bundle: %s source is not a tree at a full "+
			"commit hash", name)
	}
	if e.Kind == kindLogSchema {
		if err := checkSchemaID(data, "osiris.log.schema.json"); err != nil {
			return fmt.Errorf("bundle: %s: %w", name, err)
		}
		return nil
	}
	var doc struct {
		Metadata struct {
			Contract string `json:"contract"`
			Status   string `json:"status"`
			Spec     string `json:"specification_version"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("bundle: %s: decode: %w", name, err)
	}
	m := doc.Metadata
	switch {
	case m.Contract != lexiconContracts[e.Kind]:
		return fmt.Errorf("bundle: %s has contract %q", name, m.Contract)
	case m.Status != e.Status:
		return fmt.Errorf("bundle: %s has status %q, manifest %q",
			name, m.Status, e.Status)
	case !strings.HasPrefix(m.Spec, e.Version+"."):
		return fmt.Errorf("bundle: %s targets specification version %q",
			name, m.Spec)
	}
	return nil
}

// checkLexiconSources checks that the OSIRIS JSON Lexicon files of one
// version come from the same source, so one is not refreshed without
// the others.
func (b *Bundle) checkLexiconSources() error {
	kinds := []string{kindLexiconDiagnostics, kindLogDiagnostics,
		kindLexicon, kindLogSchema}
	for key, a := range b.artifacts {
		if !slices.Contains(kinds, key.kind) {
			continue
		}
		for _, kind := range kinds {
			o, ok := b.artifacts[artifactKey{kind, key.version}]
			if ok && o.id.Source != a.id.Source {
				return fmt.Errorf("bundle: the Lexicon %s files come from "+
					"different sources", key.version)
			}
		}
	}
	return nil
}

// Schema returns the bytes and identity of the topology schema with
// the given version. The returned slice must not be modified.
func (b *Bundle) Schema(version string) ([]byte, ArtifactIdentity, error) {
	return b.get(kindSchema, version)
}

// Diagnostics returns the bytes and identity of the diagnostic
// registry with the given version. The returned slice must not be
// modified.
func (b *Bundle) Diagnostics(version string) ([]byte, ArtifactIdentity, error) {
	return b.get(kindDiagnostics, version)
}

// LexiconDiagnostics returns the bytes and identity of the OSIRIS JSON
// Lexicon authoring diagnostic registry with the given version. The
// returned slice must not be modified.
func (b *Bundle) LexiconDiagnostics(version string) ([]byte, ArtifactIdentity, error) {
	return b.get(kindLexiconDiagnostics, version)
}

// LogDiagnostics returns the bytes and identity of the log record
// diagnostic registry with the given version. The returned slice must
// not be modified.
func (b *Bundle) LogDiagnostics(version string) ([]byte, ArtifactIdentity, error) {
	return b.get(kindLogDiagnostics, version)
}

// Lexicon returns the bytes and identity of the OSIRIS JSON Lexicon
// catalog, the generated registry.json, for the given OSIRIS JSON
// Specification version. The returned slice must not be modified.
func (b *Bundle) Lexicon(version string) ([]byte, ArtifactIdentity, error) {
	return b.get(kindLexicon, version)
}

// LogSchema returns the bytes and identity of the generated schema of
// one operational log record for the given OSIRIS JSON Specification
// version. The returned slice must not be modified.
func (b *Bundle) LogSchema(version string) ([]byte, ArtifactIdentity, error) {
	return b.get(kindLogSchema, version)
}

// get returns the artifact of the given kind and version, or an error
// that wraps ErrNotEmbedded.
func (b *Bundle) get(kind, version string) ([]byte, ArtifactIdentity, error) {
	a, ok := b.artifacts[artifactKey{kind, version}]
	if !ok {
		return nil, ArtifactIdentity{}, fmt.Errorf("bundle: %s version %q: %w",
			kind, version, ErrNotEmbedded)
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
