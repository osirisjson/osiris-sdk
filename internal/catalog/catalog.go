// Package catalog reads the OSIRIS JSON Lexicon catalog, the generated
// registry.json, for Level 3 domain validation.
//
// A [Catalog] answers two questions about a resource type: whether the
// OSIRIS JSON Lexicon defines it, with its property profile, and
// whether the OSIRIS JSON Lexicon covers its category at all. The
// second matters because a catalog may hold only some categories: a
// type of a category it does not cover is undecided, not unknown.
//
// [Parse] compiles every property profile, so a catalog that cannot be
// used is rejected as a whole. It does not check the authoring rules of
// the OSIRIS JSON Lexicon sources; package lexicon does that before the
// catalog is generated.
package catalog

import (
	"encoding/json"
	"fmt"
	"strings"

	"go.osirisjson.org/sdk/internal/schema"
)

// kindResource is the only kind of type the catalog may define.
const kindResource = "resource"

// A Catalog holds the resource types of the OSIRIS JSON Lexicon. It is
// immutable and safe for concurrent use.
type Catalog struct {
	types      map[string]Type
	categories map[string]bool
}

// A Type is one resource type definition.
type Type struct {
	// Name is the type, such as "network.switch.port".
	Name string
	// Profile is the compiled property profile, or nil when the
	// definition has none. It describes the properties object of a
	// resource and is advisory.
	Profile *schema.Schema
	// ProfileLocation is the JSON Pointer of the profile in the
	// catalog.
	ProfileLocation string
}

// file is the part of registry.json that Parse reads.
type file struct {
	Types []struct {
		Kind    string          `json:"kind"`
		Type    string          `json:"type"`
		Profile json.RawMessage `json:"properties_schema"`
	} `json:"types"`
}

// Parse decodes a catalog and compiles its property profiles. It
// rejects a kind other than resource, so a catalog that also defines
// connection or group types is not used without rules for them.
func Parse(data []byte) (*Catalog, error) {
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("catalog: decode: %w", err)
	}
	c := &Catalog{types: make(map[string]Type, len(f.Types)),
		categories: make(map[string]bool)}
	for i, t := range f.Types {
		if t.Kind != kindResource {
			return nil, fmt.Errorf("catalog: type %d has unsupported kind %q",
				i, t.Kind)
		}
		category, _, ok := strings.Cut(t.Type, ".")
		if !ok || category == "" {
			return nil, fmt.Errorf("catalog: type %d has malformed name %q",
				i, t.Type)
		}
		if _, dup := c.types[t.Type]; dup {
			return nil, fmt.Errorf("catalog: duplicate type %q", t.Type)
		}
		def := Type{Name: t.Type}
		if len(t.Profile) > 0 {
			p, err := schema.Compile(t.Profile)
			if err != nil {
				return nil, fmt.Errorf("catalog: property profile of %s: %w",
					t.Type, err)
			}
			def.Profile = p
			def.ProfileLocation = fmt.Sprintf("/types/%d/properties_schema", i)
		}
		c.types[t.Type] = def
		c.categories[category] = true
	}
	return c, nil
}

// Lookup returns the definition of the resource type called name.
func (c *Catalog) Lookup(name string) (Type, bool) {
	t, ok := c.types[name]
	return t, ok
}

// Covers reports whether the catalog defines at least one resource type
// in the category of name, its first segment. A custom type is never
// covered, because its first segment is "osiris".
func (c *Catalog) Covers(name string) bool {
	category, _, _ := strings.Cut(name, ".")
	return c.categories[category]
}
