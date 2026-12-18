// OSIRIS JSON SDK - embedded artifact files.
//
// The assets directory holds the governed OSIRIS JSON artifacts: the
// topology schema imported from its published location and the
// diagnostic registries, for documents and for taxonomy authoring,
// maintained in this repository. Only paths
// listed here are compiled into the binary, add the taxonomy
// directory when its first released catalog is imported.

package bundle

import "embed"

//go:embed assets/manifest.json assets/schema assets/diagnostics
var embedded embed.FS
