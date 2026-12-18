// OSIRIS JSON SDK - shared helpers for the taxonomy source check tests.

package taxonomy

import (
	"testing"

	"go.osirisjson.org/sdk/internal/bundle"
	"go.osirisjson.org/sdk/internal/registry"
)

// embeddedRegistry returns the embedded taxonomy authoring registry.
func embeddedRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	b, err := bundle.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	data, _, err := b.TaxonomyDiagnostics("1.1")
	if err != nil {
		t.Fatal(err)
	}
	reg, err := registry.ParseAuthoring(data)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}
