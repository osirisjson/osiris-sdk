// OSIRIS JSON SDK - shared helpers for the OSIRIS JSON Lexicon source
// check tests.

package lexicon

import (
	"testing"

	"go.osirisjson.org/sdk/internal/bundle"
	"go.osirisjson.org/sdk/internal/registry"
)

// embeddedRegistry returns the embedded OSIRIS JSON Lexicon authoring
// registry.
func embeddedRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	b, err := bundle.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	data, _, err := b.LexiconDiagnostics("1.1")
	if err != nil {
		t.Fatal(err)
	}
	reg, err := registry.ParseAuthoring(data)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}
