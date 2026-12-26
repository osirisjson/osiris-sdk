// OSIRIS JSON SDK - tests for the OSIRIS JSON Lexicon catalog reader.

package catalog

import (
	"context"
	"strings"
	"testing"

	"go.osirisjson.org/sdk/internal/bundle"
	"go.osirisjson.org/sdk/internal/schema"
)

const portProfile = `{"$schema":"https://json-schema.org/draft/2020-12/schema",` +
	`"type":"object","properties":{"mtu":{"type":"integer"}}}`

func TestParse(t *testing.T) {
	c, err := Parse([]byte(`{"types":[` +
		`{"kind":"resource","type":"network.vlan"},` +
		`{"kind":"resource","type":"network.switch.port","properties_schema":` +
		portProfile + `}]}`))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name            string
		known, covered  bool
		profileLocation string
	}{
		{"network.switch.port", true, true, "/types/1/properties_schema"},
		{"network.vlan", true, true, ""},
		{"network.vnet", false, true, ""},
		{"network", false, true, ""},
		{"compute.vm", false, false, ""},
		{"osiris.network.vlan", false, false, ""},
		{"", false, false, ""},
	}
	for _, tt := range tests {
		def, known := c.Lookup(tt.name)
		if known != tt.known || c.Covers(tt.name) != tt.covered {
			t.Errorf("%q: known=%v covered=%v, want %v, %v", tt.name,
				known, c.Covers(tt.name), tt.known, tt.covered)
		}
		if def.ProfileLocation != tt.profileLocation ||
			(def.Profile != nil) != (tt.profileLocation != "") {
			t.Errorf("%q: definition %+v", tt.name, def)
		}
	}
}

func TestParseRejects(t *testing.T) {
	tests := []struct{ name, types, want string }{
		{"kind", `{"kind":"group","type":"network.vpc"}`, "unsupported kind"},
		{"one segment", `{"kind":"resource","type":"network"}`, "malformed name"},
		{"duplicate", `{"kind":"resource","type":"a.b"},{"kind":"resource","type":"a.b"}`,
			"duplicate type"},
		{"profile", `{"kind":"resource","type":"a.b","properties_schema":{"type":"text"}}`,
			"property profile of a.b"},
		{"syntax", `{`, "decode"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(`{"types":[` + tt.types + `]}`))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

// TestEmbeddedCatalog checks that the embedded catalog parses and that
// every profile accepts an empty properties object, so a type match
// alone never causes a property finding.
func TestEmbeddedCatalog(t *testing.T) {
	b, err := bundle.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	data, _, err := b.Lexicon("1.1")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.types) == 0 || !c.Covers("network.switch") {
		t.Fatalf("%d types, categories %v", len(c.types), c.categories)
	}
	for name, def := range c.types {
		if def.Profile == nil {
			continue
		}
		errs, err := def.Profile.Validate(context.Background(),
			map[string]any{}, schema.Limits{})
		if err != nil || len(errs) > 0 {
			t.Errorf("%s: empty properties: %v, %v", name, errs, err)
		}
	}
}
