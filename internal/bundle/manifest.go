// OSIRIS JSON SDK - bundle manifest types.
//
// manifest.json lists every embedded artifact with its version, path
// and SHA-256 digest. An artifact published elsewhere, such as the
// topology schema, also records the public URL it was imported from,
// an artifact maintained in this repository, such as the diagnostic
// registry, has no source. The loader in load.go verifies the digests
// this file only declares the decoded shape.

package bundle

import (
	"bytes"
	"io"
)

// manifest is the decoded form of assets/manifest.json.
type manifest struct {
	ManifestVersion int             `json:"manifestVersion"`
	Artifacts       []manifestEntry `json:"artifacts"`
}

// manifestEntry describes one embedded artifact. Source is nil for an
// artifact maintained in this repository.
type manifestEntry struct {
	Kind    string          `json:"kind"`
	Version string          `json:"version"`
	Path    string          `json:"path"`
	SHA256  string          `json:"sha256"`
	Source  *manifestSource `json:"source,omitempty"`
}

// manifestSource records the public location the artifact was
// imported from. For a schema, URL must equal the schema's "$id".
type manifestSource struct {
	URL string `json:"url"`
}

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }
