// OSIRIS JSON SDK - embedded artifact files.
//
// The assets directory holds the governed OSIRIS JSON artifacts: the
// topology schema imported from its published location, the document
// diagnostic registry maintained in this repository and, imported from
// one commit of the OSIRIS JSON Lexicon, its authoring and log record
// diagnostic registries, generated catalog and log record schema. Every
// file below assets is compiled into the binary, so a test checks that
// manifest.json lists each one.

package bundle

import "embed"

//go:embed assets
var embedded embed.FS
