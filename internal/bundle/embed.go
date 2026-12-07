// OSIRIS JSON SDK - embedded artifact files.
//
// The assets directory holds generated copies of governed OSIRIS JSON
// releases. Only paths listed here are compiled into the binary; add
// the diagnostics and taxonomy directories when their first released
// artifact is imported.

package bundle

import "embed"

//go:embed assets/manifest.json assets/schema
var embedded embed.FS
