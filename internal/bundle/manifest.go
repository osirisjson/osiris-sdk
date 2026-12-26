// OSIRIS JSON SDK - bundle manifest types.
//
// manifest.json lists every embedded artifact with its version, path
// and SHA-256 digest. An artifact published elsewhere, such as the
// topology schema, also records the public URL it was imported from. A
// file of the OSIRIS JSON Lexicon records its status and the source
// tree at one commit. An artifact maintained in this repository, such
// as the document diagnostic registry, has no source. The
// loader in load.go verifies the entries, this file only declares the
// decoded shape.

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
// artifact maintained in this repository. Status is set only for a
// OSIRIS JSON Lexicon file and repeats the status of its sources, such
// as "draft".
type manifestEntry struct {
	Kind    string          `json:"kind"`
	Version string          `json:"version"`
	Status  string          `json:"status,omitempty"`
	Path    string          `json:"path"`
	SHA256  string          `json:"sha256"`
	Source  *manifestSource `json:"source,omitempty"`
}

// manifestSource records the public location the artifact was
// imported from. For a schema, URL must equal the schema's "$id". For a
// OSIRIS JSON Lexicon file it is the OSIRIS JSON Lexicon root at a full
// commit hash, such as
// https://github.com/osirisjson/osiris/tree/<commit>/lexicon/v1.1.
type manifestSource struct {
	URL string `json:"url"`
}

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }
