// OSIRIS JSON SDK - tests for multi-resource compilation, reference
// resolution, cycle rejection, combinators, numeric bounds, IP formats
// and the OSIRIS JSON Lexicon annotations.

package schema

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

const (
	baseURI      = "https://example.com/v1.1/"
	propsURI     = baseURI + "naming/properties.json"
	networkURI   = baseURI + "naming/resources.properties.network.json"
	unregistered = "https://example.com/elsewhere.json"
)

// sharedProps mirrors the shape of a shared naming schema: a
// recursive "#" reference through if/then and a units annotation.
const sharedProps = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "propertyNames": {"$ref": "#/$defs/propertyName"},
  "properties": {
    "size_gb": {"type": "number", "x_osiris_unit": "GB", "minimum": 0},
    "role": {"$ref": "#/$defs/nestedValue"}
  },
  "additionalProperties": {"$ref": "#/$defs/nestedValue"},
  "$defs": {
    "propertyName": {"pattern": "^[a-z][a-z0-9_]*$"},
    "nestedValue": {"if": {"type": "object"}, "then": {"$ref": "#"}}
  }
}`

// networkProps mirrors a category profile: a sibling-file reference, a
// pointer into "properties", combinators, IP formats and a proposals
// entry point.
const networkProps = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$ref": "#/$defs/network",
  "type": "object",
  "properties": {
    "ip_address": {"type": "string"},
    "vlan_id": {"type": "integer", "minimum": 1, "maximum": 4094}
  },
  "$defs": {
    "network": {
      "$ref": "properties.json",
      "properties": {
        "management_ip": {"$ref": "#/$defs/address"},
        "addresses": {"$ref": "#/$defs/addressOrList"},
        "interface_vlan": {"$ref": "#/properties/vlan_id"}
      }
    },
    "proposals": {
      "$ref": "#/$defs/network",
      "propertyNames": {
        "not": {"anyOf": [
          {"enum": ["mgmt_ip"], "x_osiris_replacement": "management_ip"}
        ]}
      }
    },
    "address": {"anyOf": [
      {"type": "string", "format": "ipv4"},
      {"type": "string", "format": "ipv6"}
    ]},
    "addressList": {"type": "array", "items": {"$ref": "#/$defs/address"}},
    "addressOrList": {"oneOf": [
      {"$ref": "#/$defs/address"},
      {"$ref": "#/$defs/addressList"}
    ]}
  }
}`

func newCompiler(t *testing.T, resources map[string]string) *Compiler {
	t.Helper()
	c := NewCompiler()
	for uri, doc := range resources {
		if err := c.AddResource(uri, []byte(doc)); err != nil {
			t.Fatalf("AddResource(%q): %v", uri, err)
		}
	}
	return c
}

func mustCompile(t *testing.T, c *Compiler, entry string) *Schema {
	t.Helper()
	s, err := c.Compile(entry)
	if err != nil {
		t.Fatalf("Compile(%q): %v", entry, err)
	}
	return s
}

func validate(t *testing.T, s *Schema, instance string) []Error {
	t.Helper()
	v, err := Decode([]byte(instance))
	if err != nil {
		t.Fatal(err)
	}
	errs, err := s.Validate(context.Background(), v, Limits{})
	if err != nil {
		t.Fatalf("Validate(%s): %v", instance, err)
	}
	return errs
}

func networkCompiler(t *testing.T) *Compiler {
	return newCompiler(t, map[string]string{
		propsURI: sharedProps, networkURI: networkProps})
}

func TestSiblingResources(t *testing.T) {
	c := networkCompiler(t)
	documented := mustCompile(t, c, networkURI)
	proposals := mustCompile(t, c, networkURI+"#/$defs/proposals")

	tests := []struct {
		name      string
		instance  string
		want      []Error
		proposals []Error
	}{
		{"valid", `{"management_ip": "192.0.2.1", "vlan_id": 100,
			"addresses": ["2001:db8::1", "198.51.100.7"],
			"nested": {"size_gb": 1.5}, "mgmt_ip": "x"}`,
			nil,
			[]Error{{"/mgmt_ip", networkURI,
				"/$defs/proposals/propertyNames", "propertyNames", ""}}},
		{"shared schema error keeps its resource", `{"size_gb": -1}`,
			[]Error{{"/size_gb", propsURI, "/properties/size_gb/minimum",
				"minimum", "0"}}, nil},
		{"recursion through if/then", `{"nested": {"deeper": {"Bad": 1}}}`,
			[]Error{{"/nested/deeper/Bad", propsURI, "/propertyNames",
				"propertyNames", ""}}, nil},
		{"pointer into properties", `{"interface_vlan": 4095}`,
			[]Error{{"/interface_vlan", networkURI,
				"/properties/vlan_id/maximum", "maximum", "4094"}}, nil},
		{"anyOf", `{"management_ip": "192.0.2.256"}`,
			[]Error{{"/management_ip", networkURI,
				"/$defs/address/anyOf", "anyOf", ""}}, nil},
		{"oneOf none", `{"addresses": 7}`,
			[]Error{{"/addresses", networkURI,
				"/$defs/addressOrList/oneOf", "oneOf", "none"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validate(t, documented, tt.instance); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("documented = %+v, want %+v", got, tt.want)
			}
			want := append(append([]Error(nil), tt.want...), tt.proposals...)
			if got := validate(t, proposals, tt.instance); !reflect.DeepEqual(got, want) {
				t.Errorf("proposals = %+v, want %+v", got, want)
			}
		})
	}
}

func TestOneOfMultiple(t *testing.T) {
	s, err := Compile([]byte(`{"oneOf": [{"type": "integer"}, {"minimum": 0}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []Error{{"", "", "/oneOf", "oneOf", "multiple"}}
	if got := validate(t, s, `5`); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := validate(t, s, `-5.5`); !reflect.DeepEqual(got,
		[]Error{{"", "", "/oneOf", "oneOf", "none"}}) {
		t.Errorf("got %+v, want none", got)
	}
	if got := validate(t, s, `0.5`); len(got) != 0 {
		t.Errorf("got %+v, want valid", got)
	}
}

func TestCombinatorBranchErrorsNotReported(t *testing.T) {
	s, err := Compile([]byte(`{"properties": {"a": {
		"anyOf": [{"required": ["x"]}, {"type": "string"}],
		"not": {"required": ["y"]}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []Error{
		{"/a", "", "/properties/a/anyOf", "anyOf", ""},
		{"/a", "", "/properties/a/not", "not", ""},
	}
	if got := validate(t, s, `{"a": {"y": 1}}`); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestAnnotationsHaveNoEffect(t *testing.T) {
	s, err := Compile([]byte(`{"type": "integer",
		"x_osiris_unit": "Mbps",
		"x_osiris_suggested_values": ["a", {"not": "a schema"}],
		"x_osiris_replacement": {"type": "string"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := validate(t, s, `3`); len(got) != 0 {
		t.Errorf("3: %+v", got)
	}
	if got := validate(t, s, `"x"`); len(got) != 1 || got[0].Keyword != "type" {
		t.Errorf(`"x": %+v`, got)
	}
}

func TestCompileErrors(t *testing.T) {
	tests := []struct {
		name      string
		resources map[string]string
		entry     string
		want      error
		resource  string
		location  string
		keyword   string
	}{
		{"unknown annotation-like keyword",
			map[string]string{"": `{"x_osiris_other": 1}`}, "",
			ErrUnsupported, "", "", "x_osiris_other"},
		{"unregistered resource is never fetched",
			map[string]string{"": `{"$ref": "` + unregistered + `"}`}, "",
			ErrUnresolvedRef, "", "", "$ref"},
		{"file URI is never read",
			map[string]string{"": `{"$ref": "file:///etc/hostname"}`}, "",
			ErrUnresolvedRef, "", "", "$ref"},
		{"relative reference without base URI",
			map[string]string{"": `{"$ref": "properties.json"}`}, "",
			ErrUnresolvedRef, "", "", "$ref"},
		{"missing pointer target",
			map[string]string{"": `{"$ref": "#/$defs/missing"}`}, "",
			ErrUnresolvedRef, "", "", "$ref"},
		{"unused definition is resolved",
			map[string]string{propsURI: `{"$defs": {"unused":
				{"$ref": "other.json"}}}`}, propsURI,
			ErrUnresolvedRef, propsURI, "/$defs/unused", "$ref"},
		{"unused definition in another resource is resolved",
			map[string]string{propsURI: `{}`,
				networkURI: `{"$defs": {"a": {"$ref": "#/$defs/b"}}}`},
			propsURI, ErrUnresolvedRef, networkURI, "/$defs/a", "$ref"},
		{"undefined anchor", map[string]string{"": `{"$ref": "#anchor"}`}, "",
			ErrUnresolvedRef, "", "", "$ref"},
		{"$anchor stays unsupported", map[string]string{"": `{"$defs":
			{"a": {"$anchor": "a"}}, "$ref": "#a"}`}, "",
			ErrUnsupported, "", "/$defs/a", "$anchor"},
		{"entry not registered", map[string]string{propsURI: `{}`},
			networkURI, ErrUnresolvedRef, networkURI, "", ""},
		{"entry pointer missing", map[string]string{propsURI: `{}`},
			propsURI + "#/$defs/proposals", ErrUnresolvedRef, propsURI, "", ""},
		{"malformed minimum", map[string]string{"": `{"minimum": "1"}`},
			"", ErrInvalidSchema, "", "", "minimum"},
		{"exclusiveMaximum stays unsupported",
			map[string]string{"": `{"exclusiveMaximum": 1}`}, "",
			ErrUnsupported, "", "", "exclusiveMaximum"},
		{"empty anyOf", map[string]string{"": `{"anyOf": []}`}, "",
			ErrInvalidSchema, "", "", "anyOf"},
		{"$schema below root",
			map[string]string{"": `{"not": {"$schema": "` + Dialect + `"}}`},
			"", ErrUnsupported, "", "/not", "$schema"},
		{"reference to an examples entry",
			map[string]string{"": `{"examples": [false], "$ref": "#/examples/0"}`},
			"", ErrInvalidSchema, "", "", "$ref"},
		{"reference to a keyword value",
			map[string]string{"": `{"required": ["a"], "$ref": "#/required"}`},
			"", ErrInvalidSchema, "", "", "$ref"},
		{"reference to an annotation",
			map[string]string{"": `{"x_osiris_replacement": {"type": "string"},
				"$ref": "#/x_osiris_replacement"}`},
			"", ErrInvalidSchema, "", "", "$ref"},
		{"entry at an examples entry",
			map[string]string{propsURI: `{"examples": [{}]}`},
			propsURI + "#/examples/0", ErrInvalidSchema, propsURI, "", ""},
		{"pointer escape ~2", map[string]string{"": `{"$defs": {"a~2b": true},
			"$ref": "#/$defs/a~2b"}`}, "", ErrInvalidSchema, "", "", "$ref"},
		{"pointer ending in ~", map[string]string{"": `{"$defs": {"a~": true},
			"$ref": "#/$defs/a~"}`}, "", ErrInvalidSchema, "", "", "$ref"},
		{"array index +0", map[string]string{"": `{"allOf": [true],
			"$ref": "#/allOf/+0"}`}, "", ErrUnresolvedRef, "", "", "$ref"},
		{"array index -0", map[string]string{"": `{"allOf": [true],
			"$ref": "#/allOf/-0"}`}, "", ErrUnresolvedRef, "", "", "$ref"},
		{"array index 00", map[string]string{"": `{"allOf": [true],
			"$ref": "#/allOf/00"}`}, "", ErrUnresolvedRef, "", "", "$ref"},
		{"$id collision", map[string]string{
			propsURI:   `{"$id": "resources.properties.network.json"}`,
			networkURI: `{}`}, propsURI, ErrInvalidSchema, propsURI, "", "$id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newCompiler(t, tt.resources).Compile(tt.entry)
			checkCompileError(t, err, tt.want, tt.resource, tt.location,
				tt.keyword)
		})
	}
}

func checkCompileError(t *testing.T, err, want error, resource, location, keyword string) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
	var ce *CompileError
	if !errors.As(err, &ce) {
		t.Fatalf("got %T, want *CompileError", err)
	}
	if ce.Resource != resource || ce.Location != location || ce.Keyword != keyword {
		t.Errorf("at (%q, %q, %q), want (%q, %q, %q)", ce.Resource,
			ce.Location, ce.Keyword, resource, location, keyword)
	}
}

func TestCompileErrorMessage(t *testing.T) {
	_, err := newCompiler(t, map[string]string{
		propsURI: `{"$defs": {"a": {"maxLength": 1}}}`}).Compile(propsURI)
	want := `unsupported schema feature: keyword "maxLength" at ` +
		propsURI + `#/$defs/a/maxLength`
	if err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}
}

func TestRefCyclesRejected(t *testing.T) {
	tests := []struct {
		name     string
		schema   string
		location string
	}{
		{"root to itself", `{"$ref": "#"}`, ""},
		{"through definitions", `{"$ref": "#/$defs/a", "$defs": {
			"a": {"$ref": "#/$defs/b"}, "b": {"$ref": "#/$defs/a"}}}`,
			"/$defs/b"},
		{"through allOf", `{"allOf": [{"$ref": "#"}]}`, "/allOf/0"},
		{"through anyOf", `{"anyOf": [{"type": "null"}, {"$ref": "#"}]}`,
			"/anyOf/1"},
		{"through oneOf", `{"oneOf": [{"$ref": "#"}]}`, "/oneOf/0"},
		{"through not", `{"not": {"$ref": "#"}}`, "/not"},
		{"through if", `{"if": {"$ref": "#"}}`, "/if"},
		{"through then", `{"if": true, "then": {"$ref": "#"}}`, "/then"},
		{"through else", `{"if": false, "else": {"$ref": "#"}}`, "/else"},
		{"in an unused definition", `{"$defs": {"a": {"not": {
			"$ref": "#/$defs/a"}}}}`, "/$defs/a/not"},
		{"empty reference", `{"allOf": [{"$ref": ""}]}`, "/allOf/0"},
		{"empty reference at the root", `{"$ref": ""}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Compile([]byte(tt.schema))
			checkCompileError(t, err, ErrRefCycle, "", tt.location, "$ref")
		})
	}
}

func TestValidPointerReferences(t *testing.T) {
	tests := []struct{ schema, valid, invalid string }{
		{`{"properties": {"$id": {"type": "string"},
			"copy": {"$ref": "#/properties/$id"}}}`, `{"copy": "a"}`, `{"copy": 1}`},
		{`{"$defs": {"a/b~c": {"type": "string"}}, "$ref": "#/$defs/a~1b~0c"}`,
			`"a"`, `1`},
		{`{"$defs": {"a b": {"type": "string"}}, "$ref": "#/$defs/a%20b"}`,
			`"a"`, `1`},
		{`{"allOf": [true, {"type": "string"}], "$ref": "#/allOf/1"}`, `"a"`, `1`},
		{`{"examples": [{"type": "string"}], "$defs": {"s": {"type": "string"}},
			"$ref": "#/$defs/s"}`, `"a"`, `1`},
	}
	for _, tt := range tests {
		s, err := Compile([]byte(tt.schema))
		if err != nil {
			t.Errorf("Compile(%s): %v", tt.schema, err)
			continue
		}
		if got := validate(t, s, tt.valid); len(got) != 0 {
			t.Errorf("%s with %s: %+v", tt.schema, tt.valid, got)
		}
		if got := validate(t, s, tt.invalid); len(got) == 0 {
			t.Errorf("%s with %s: want an error", tt.schema, tt.invalid)
		}
	}
}

func TestBranchesWithoutEffectAreNotCycles(t *testing.T) {
	for _, schema := range []string{
		`{"then": {"$ref": "#"}}`,
		`{"else": {"$ref": "#"}}`,
		`{"then": {"$ref": "#"}, "else": {"$ref": "#"}}`,
		`{"if": true, "else": {"$ref": "#"}}`,
		`{"if": false, "then": {"$ref": "#"}}`,
	} {
		s, err := Compile([]byte(schema))
		if err != nil {
			t.Errorf("Compile(%s): %v", schema, err)
			continue
		}
		if got := validate(t, s, `{"a": [1]}`); len(got) != 0 {
			t.Errorf("%s: %+v", schema, got)
		}
	}
}

func TestRefCycleAcrossResources(t *testing.T) {
	c := newCompiler(t, map[string]string{
		propsURI:   `{"anyOf": [{"$ref": "resources.properties.network.json"}]}`,
		networkURI: `{"allOf": [{"$ref": "properties.json"}]}`,
	})
	_, err := c.Compile(propsURI)
	checkCompileError(t, err, ErrRefCycle, networkURI, "/allOf/0", "$ref")
}

func TestRecursionWithProgressAccepted(t *testing.T) {
	for _, schema := range []string{
		`{"properties": {"child": {"$ref": "#"}}, "required": ["v"]}`,
		`{"items": {"$ref": "#"}, "minItems": 1}`,
		`{"additionalProperties": {"$ref": "#"}, "required": ["v"]}`,
		`{"propertyNames": {"$ref": "#/$defs/n"}, "$defs": {"n": {"minLength": 2}}}`,
		`{"anyOf": [{"type": "integer"}, {"items": {"$ref": "#"}}]}`,
	} {
		if _, err := Compile([]byte(schema)); err != nil {
			t.Errorf("Compile(%s): %v", schema, err)
		}
	}
	s, _ := Compile([]byte(`{"anyOf": [{"type": "integer"}, {"type": "array", "items": {"$ref": "#"}}]}`))
	if got := validate(t, s, `[1, [2, [3]]]`); len(got) != 0 {
		t.Errorf("nested arrays: %+v", got)
	}
	if got := validate(t, s, `[1, [2, ["x"]]]`); len(got) != 1 {
		t.Errorf("nested string: %+v", got)
	}
}

func TestIDAliases(t *testing.T) {
	c := newCompiler(t, map[string]string{
		"https://example.com/registered.json": `{"$id": "https://example.com/real.json",
			"$defs": {"n": {"type": "integer"}}, "$ref": "sibling.json"}`,
		"https://example.com/sibling.json": `{"minimum": 1}`,
		"":                                 `{"$ref": "https://example.com/real.json#/$defs/n"}`,
	})
	s := mustCompile(t, c, "")
	if got := validate(t, s, `"x"`); len(got) != 1 || got[0].SchemaResource !=
		"https://example.com/registered.json" {
		t.Errorf("got %+v", got)
	}
	s = mustCompile(t, c, "https://example.com/real.json")
	if got := validate(t, s, `0`); len(got) != 1 || got[0].Keyword != "minimum" {
		t.Errorf("got %+v", got)
	}
}

func TestAddResourceErrors(t *testing.T) {
	c := NewCompiler()
	for _, uri := range []string{"relative.json", "https://example.com/a.json#/x", "::"} {
		if err := c.AddResource(uri, []byte(`{}`)); !errors.Is(err, ErrInvalidSchema) {
			t.Errorf("AddResource(%q) = %v, want ErrInvalidSchema", uri, err)
		}
	}
	if err := c.AddResource(propsURI, []byte(`{`)); !errors.Is(err, ErrInvalidSchema) {
		t.Errorf("bad JSON: %v", err)
	}
	if err := c.AddResource(propsURI+"#", []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if err := c.AddResource(propsURI, []byte(`{}`)); !errors.Is(err, ErrInvalidSchema) {
		t.Errorf("duplicate: %v", err)
	}
}

func TestCompileAgainAfterAddResource(t *testing.T) {
	c := newCompiler(t, map[string]string{propsURI: `{"$ref": "resources.properties.network.json"}`})
	if _, err := c.Compile(propsURI); !errors.Is(err, ErrUnresolvedRef) {
		t.Fatalf("got %v", err)
	}
	if err := c.AddResource(networkURI, []byte(`{"type": "object"}`)); err != nil {
		t.Fatal(err)
	}
	s := mustCompile(t, c, propsURI)
	if got := validate(t, s, `1`); len(got) != 1 || got[0].SchemaResource != networkURI {
		t.Errorf("got %+v", got)
	}
}

func TestNumericBounds(t *testing.T) {
	tests := []struct {
		schema, instance string
		valid            bool
	}{
		{`{"minimum": 1}`, `1`, true},
		{`{"minimum": 1}`, `1.0`, true},
		{`{"minimum": 1}`, `0.99999999999999999999999`, false},
		{`{"minimum": 1e999999999}`, `1e999999998`, false},
		{`{"minimum": 1e999999999}`, `10e999999998`, true},
		{`{"maximum": -1e-999999999}`, `0`, false},
		{`{"maximum": -1e-999999999}`, `-2e-999999999`, true},
		{`{"maximum": 18446744073709551615}`, `18446744073709551616`, false},
		{`{"maximum": 18446744073709551615}`, `18446744073709551615.0`, true},
		{`{"minimum": -0}`, `0`, true},
		{`{"minimum": 0}`, `-0.0`, true},
		{`{"minimum": 0}`, `"text"`, true},
		{`{"maximum": 0}`, `[1]`, true},
	}
	for _, tt := range tests {
		s, err := Compile([]byte(tt.schema))
		if err != nil {
			t.Fatal(err)
		}
		if got := len(validate(t, s, tt.instance)) == 0; got != tt.valid {
			t.Errorf("%s with %s: valid = %v, want %v", tt.schema,
				tt.instance, got, tt.valid)
		}
	}
}

func TestCompareCanonical(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"0", "0", 0}, {"1", "0", 1}, {"-1", "0", -1}, {"-1", "1", -1},
		{"1.5", "1.25", 1}, {"1.25", "1.5", -1}, {"10", "9.99", 1},
		{"-10", "-9.99", -1}, {"1e10", "10000000000", 0},
		{"123", "1.23e2", 0}, {"1.2300001e2", "123", 1},
		{"1e-999999999", "0", 1}, {"-1e999999999", "-1e999999998", -1},
	}
	for _, tt := range tests {
		got := compareCanonical(canonicalNumber(tt.a), canonicalNumber(tt.b))
		if got != tt.want {
			t.Errorf("compare(%s, %s) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestIPFormats(t *testing.T) {
	tests := []struct {
		format, value string
		valid         bool
	}{
		{"ipv4", "192.0.2.1", true},
		{"ipv4", "203.0.113.255", true},
		{"ipv4", "192.0.2.256", false},
		{"ipv4", "192.0.2.01", false},
		{"ipv4", "192.0.2", false},
		{"ipv4", "198.51.100.1/24", false},
		{"ipv4", "2001:db8::1", false},
		{"ipv4", "::ffff:192.0.2.1", false},
		{"ipv4", " 192.0.2.1", false},
		{"ipv6", "2001:db8::1", true},
		{"ipv6", "2001:DB8:0:0:0:0:0:1", true},
		{"ipv6", "::", true},
		{"ipv6", "::ffff:192.0.2.1", true},
		{"ipv6", "2001:db8::1%eth0", false},
		{"ipv6", "2001:db8::1/64", false},
		{"ipv6", "192.0.2.1", false},
		{"ipv6", "2001:db8:::1", false},
	}
	for _, tt := range tests {
		if got := checkFormat(tt.format, tt.value); got != tt.valid {
			t.Errorf("%s %q = %v, want %v", tt.format, tt.value, got, tt.valid)
		}
	}
}

// countingContext reports cancellation after a number of Err calls,
// so cancellation can be observed in the middle of an evaluation.
type countingContext struct {
	context.Context
	calls, after int
}

func (c *countingContext) Err() error {
	if c.calls++; c.calls > c.after {
		return context.Canceled
	}
	return nil
}

// wideSchema evaluates many subschemas per instance value inside the
// combinator under test.
func wideSchema(combinator string) string {
	branch := `{"items": {"items": {"items": {"type": "string"}}}}`
	switch combinator {
	case "not":
		return `{"not": ` + branch + `}`
	case "if":
		return `{"if": ` + branch + `, "then": false}`
	}
	return `{"` + combinator + `": [` + branch + `]}`
}

func wideInstance() any {
	inner := make([]any, 64)
	for i := range inner {
		inner[i] = "s"
	}
	mid := make([]any, 64)
	for i := range mid {
		mid[i] = inner
	}
	return []any{mid, mid, mid, mid}
}

func TestFatalErrorsAreNotCombinatorOutcomes(t *testing.T) {
	for _, comb := range []string{"anyOf", "oneOf", "not", "allOf", "if"} {
		s, err := Compile([]byte(wideSchema(comb)))
		if err != nil {
			t.Fatal(err)
		}
		t.Run(comb+" budget", func(t *testing.T) {
			errs, err := s.Validate(context.Background(), wideInstance(),
				Limits{MaxSteps: 100})
			if !errors.Is(err, ErrBudgetExceeded) || errs != nil {
				t.Errorf("got errs=%+v err=%v, want ErrBudgetExceeded", errs, err)
			}
		})
		t.Run(comb+" cancel", func(t *testing.T) {
			ctx := &countingContext{Context: context.Background(), after: 1}
			errs, err := s.Validate(ctx, wideInstance(), Limits{})
			if !errors.Is(err, context.Canceled) || errs != nil {
				t.Errorf("got errs=%+v err=%v, want context.Canceled", errs, err)
			}
		})
	}
}

// TestRuntimeCycleInsideCombinator checks the evaluation-time guard
// on a cycle built directly, bypassing the compile-time check.
func TestRuntimeCycleInsideCombinator(t *testing.T) {
	r := &resource{uri: propsURI}
	for _, comb := range []string{"anyOf", "oneOf", "not"} {
		root := &node{res: r}
		ref := &node{res: r, loc: "/x", hasRef: true, ref: "#"}
		ref.target = root
		switch comb {
		case "anyOf":
			root.anyOf = []*node{ref}
		case "oneOf":
			root.oneOf = []*node{ref}
		case "not":
			root.not = ref
		}
		errs, err := (&Schema{root: root}).Validate(context.Background(), "v", Limits{})
		if !errors.Is(err, ErrRefCycle) || errs != nil {
			t.Errorf("%s: got errs=%+v err=%v, want ErrRefCycle", comb, errs, err)
		}
		if err != nil && !strings.Contains(err.Error(), propsURI+"#") {
			t.Errorf("%s: error %q does not name the resource", comb, err)
		}
	}
}
