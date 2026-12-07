// OSIRIS JSON SDK - evaluator tests against the embedded OSIRIS JSON
// v1.0 schema, plus unit tests for formats, numbers and decoding.

package schema

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.osirisjson.org/sdk/internal/bundle"
)

func osirisSchema(t *testing.T) *Schema {
	t.Helper()
	b, err := bundle.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	data, _, err := b.Schema("1.0")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Compile(data)
	if err != nil {
		t.Fatalf("compile OSIRIS JSON v1.0 schema: %v", err)
	}
	return s
}

const validDoc = `{
  "version": "1.0.0",
  "metadata": {
    "timestamp": "2026-12-03T10:00:00Z",
    "generator": {"name": "test", "version": "0.0.1",
      "url": "https://example.com/producer"}
  },
  "topology": {
    "resources": [
      {"id": "r1", "type": "network.switch", "name": "LAB-SW01",
       "provider": {"name": "custom", "namespace": "osiris.com.example"},
       "extensions": {"osiris.com.example": {"serial": "TST0000001"}},
       "tags": {"site": "MXP"}},
      {"id": "r2", "type": "network.router",
       "provider": {"name": "cisco"}}
    ],
    "connections": [
      {"id": "c1", "type": "network", "source": "r1", "target": "r2",
       "direction": "bidirectional"}
    ],
    "groups": [
      {"id": "g1", "type": "physical.site", "members": ["r1", "r2"]}
    ]
  }
}`

func TestOSIRISSchemaValid(t *testing.T) {
	s := osirisSchema(t)
	inst, err := Decode([]byte(validDoc))
	if err != nil {
		t.Fatal(err)
	}
	errs, err := s.Validate(context.Background(), inst, Limits{})
	if err != nil || len(errs) != 0 {
		t.Fatalf("want valid, got err=%v errors=%+v", err, errs)
	}
}

func TestOSIRISSchemaInvalid(t *testing.T) {
	s := osirisSchema(t)
	tests := []struct {
		name   string
		mutate func(string) string
		want   Error
	}{
		{"missing topology",
			func(d string) string {
				return strings.Replace(d, `"topology"`, `"topologyX"`, 1)
			},
			Error{"", "/required", "required", "topology"}},
		{"bad version",
			func(d string) string {
				return strings.Replace(d, `"1.0.0"`, `"2.0.0"`, 1)
			},
			Error{"/version", "/properties/version/pattern", "pattern",
				`^1\.[0-9]+\.[0-9]+$`}},
		{"impossible date",
			func(d string) string {
				return strings.Replace(d, "2026-12-03", "2026-02-30", 1)
			},
			Error{"/metadata/timestamp",
				"/$defs/metadata/properties/timestamp/format", "format",
				"date-time"}},
		{"custom provider without namespace",
			func(d string) string {
				return strings.Replace(d,
					`, "namespace": "osiris.com.example"`, "", 1)
			},
			Error{"/topology/resources/0/provider",
				"/$defs/provider/allOf/0/then/required", "required",
				"namespace"}},
		{"bad resource type",
			func(d string) string {
				return strings.Replace(d, `"network.router"`, `"Router"`, 1)
			},
			Error{"/topology/resources/1/type",
				"/$defs/osirisType/pattern", "pattern",
				`^[a-z0-9]+(?:\.[a-z0-9]+)+$`}},
		{"extension namespace",
			func(d string) string {
				return strings.Replace(d, `{"osiris.com.example": {`,
					`{"com.example": {`, 1)
			},
			Error{"/topology/resources/0/extensions/com.example",
				"/$defs/extensions/propertyNames", "propertyNames", ""}},
		{"extension not object",
			func(d string) string {
				return strings.Replace(d, `{"serial": "TST0000001"}`,
					`[]`, 1)
			},
			Error{"/topology/resources/0/extensions/osiris.com.example",
				"/$defs/extensions/additionalProperties/type", "type",
				"object"}},
		{"duplicate group member",
			func(d string) string {
				return strings.Replace(d, `["r1", "r2"]`, `["r1", "r1"]`, 1)
			},
			Error{"/topology/groups/0/members",
				"/$defs/group/properties/members/uniqueItems",
				"uniqueItems", ""}},
		{"bad direction",
			func(d string) string {
				return strings.Replace(d, `"bidirectional"`, `"both"`, 1)
			},
			Error{"/topology/connections/0/direction",
				"/$defs/connectionDirection/enum", "enum", ""}},
		{"tag value not string",
			func(d string) string {
				return strings.Replace(d, `"MXP"`, `1`, 1)
			},
			Error{"/topology/resources/0/tags/site",
				"/$defs/tags/additionalProperties/type", "type", "string"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inst, err := Decode([]byte(tt.mutate(validDoc)))
			if err != nil {
				t.Fatal(err)
			}
			errs, err := s.Validate(context.Background(), inst, Limits{})
			if err != nil {
				t.Fatal(err)
			}
			if len(errs) != 1 || errs[0] != tt.want {
				t.Fatalf("got %+v\nwant [%+v]", errs, tt.want)
			}
		})
	}
}

func TestValidateCancelledContext(t *testing.T) {
	s := osirisSchema(t)
	inst, _ := Decode([]byte(validDoc))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Validate(ctx, inst, Limits{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}

func TestValidateBudget(t *testing.T) {
	s := osirisSchema(t)
	inst, _ := Decode([]byte(validDoc))
	_, err := s.Validate(context.Background(), inst, Limits{MaxSteps: 5})
	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("got %v, want ErrBudgetExceeded", err)
	}
}

func TestRefCycleWithoutProgress(t *testing.T) {
	s, err := Compile([]byte(`{"$defs":{"a":{"$ref":"#/$defs/b"},
		"b":{"$ref":"#/$defs/a"}},"$ref":"#/$defs/a"}`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Validate(context.Background(), "x", Limits{})
	if !errors.Is(err, ErrRefCycle) {
		t.Fatalf("got %v, want ErrRefCycle", err)
	}
}

func TestCompileRejects(t *testing.T) {
	tests := []struct {
		schema string
		want   error
	}{
		{`{"maxLength": 3}`, ErrUnsupported},
		{`{"format": "email"}`, ErrUnsupported},
		{`{"$ref": "https://example.com/other.json"}`, ErrUnsupported},
		{`{"$ref": "#anchor"}`, ErrUnsupported},
		{`{"$schema": "http://json-schema.org/draft-07/schema#"}`, ErrUnsupported},
		{`{"properties": {"a": {"$id": "https://example.com/a"}}}`, ErrUnsupported},
		{`{"pattern": "(?=x)"}`, ErrUnsupported},
		{`{"type": "text"}`, ErrInvalidSchema},
		{`{"minLength": -1}`, ErrInvalidSchema},
		{`{"$ref": "#/$defs/missing"}`, ErrInvalidSchema},
		{`[]`, ErrInvalidSchema},
	}
	for _, tt := range tests {
		if _, err := Compile([]byte(tt.schema)); !errors.Is(err, tt.want) {
			t.Errorf("Compile(%s) = %v, want %v", tt.schema, err, tt.want)
		}
	}
}

func TestDateTime(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"2026-12-03T10:00:00Z", true},
		{"2026-12-03t10:00:00z", true},
		{"2026-12-03T10:00:00.123456+01:00", true},
		{"2024-02-29T00:00:00Z", true},
		{"2000-02-29T00:00:00Z", true},
		{"1900-02-29T00:00:00Z", false},
		{"2026-04-31T00:00:00Z", false},
		{"2026-13-01T00:00:00Z", false},
		{"2026-12-03T24:00:00Z", false},
		{"2026-12-03T10:00:00", false},
		{"2026-12-03T10:00:00.Z", false},
		{"2026-12-03 10:00:00Z", false},
		{"2026-12-03T10:00:00+0100", false},
		{"2026-12-03T10:00:00+24:00", false},
		{"1998-12-31T23:59:60Z", true},
		{"1998-12-31T15:59:60-08:00", true},
		{"1998-12-31T23:58:60Z", false},
		{"2026-12-03T10:00:00٠Z", false},
	}
	for _, tt := range tests {
		if got := isDateTime(tt.in); got != tt.want {
			t.Errorf("isDateTime(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestURI(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"https://example.com/producer", true},
		{"https://json-schema.org/draft/2020-12/schema#", true},
		{"urn:example:osiris", true},
		{"mailto:admin@example.com", true},
		{"http://[2001:db8::1]:8080/a?b=c#d", true},
		{"http://[v1.2001:db8::1]/", true},
		{"http://192.0.2.1/", true},
		{"https://user:secret@example.com:443/", true},
		{"file:///tmp/x", true},
		{"http://example.com/%41", true},
		{"/relative/path", false},
		{"example.com", false},
		{"1http://example.com", false},
		{"http://example.com/a b", false},
		{"http://example.com/%zz", false},
		{"http://[2001:db8::1%25eth0]/", false},
		{"http://[192.0.2.1]/", false},
		{"http://example.com:80a/", false},
		{"http://exämple.com/", false},
		{"http://example.com/\\", false},
	}
	for _, tt := range tests {
		if got := isURI(tt.in); got != tt.want {
			t.Errorf("isURI(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestCanonicalNumber(t *testing.T) {
	same := [][]string{
		{"1", "1.0", "1e0", "10e-1", "0.1e1", "1.000"},
		{"0", "-0", "0.0", "0e10", "-0.0e-5"},
		{"-120", "-1.2e2", "-1200e-1"},
		{"1e999999999999999999999", "10e999999999999999999998"},
	}
	for _, group := range same {
		want := canonicalNumber(group[0])
		for _, n := range group[1:] {
			if got := canonicalNumber(n); got != want {
				t.Errorf("canonical(%s) = %s, want %s", n, got, want)
			}
		}
	}
	if canonicalNumber("1") == canonicalNumber("1.0000000000000000001") {
		t.Error("distinct numbers compared equal")
	}
}

func TestDecode(t *testing.T) {
	tests := []struct {
		in    string
		valid bool
	}{
		{`{"a":1}`, true},
		{" \n{\"a\":1}\n ", true},
		{`{"a":1} {}`, false},
		{`{"a":1}x`, false},
		{`{"a":`, false},
		{"\xef\xbb\xbf{}", false},
		{"{\"a\":\"\xff\"}", false},
		{``, false},
	}
	for _, tt := range tests {
		_, err := Decode([]byte(tt.in))
		if (err == nil) != tt.valid {
			t.Errorf("Decode(%q) err = %v, want valid=%v", tt.in, err, tt.valid)
		}
		var se *SyntaxError
		if err != nil && !errors.As(err, &se) {
			t.Errorf("Decode(%q) err type %T, want *SyntaxError", tt.in, err)
		}
	}
}
