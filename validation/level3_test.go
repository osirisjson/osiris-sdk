// OSIRIS JSON SDK - tests for Level 3 domain advice.
//
// The tests use a synthetic catalog, so they do not depend on the
// embedded one. testdata/conformance covers the embedded catalog.

package validation

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"go.osirisjson.org/sdk/internal/catalog"
	"go.osirisjson.org/sdk/internal/schema"
)

const level3Catalog = `{"types":[
  {"kind":"resource","type":"network.vlan"},
  {"kind":"resource","type":"network.port","properties_schema":{
    "$schema":"https://json-schema.org/draft/2020-12/schema",
    "type":"object",
    "properties":{
      "mtu":{"type":"integer"},
      "a/b":{"type":"string"},
      "lanes":{"type":"array","items":{"type":"integer"}}}}},
  {"kind":"resource","type":"network.closed","properties_schema":{
    "type":"object","properties":{"id":{}},"additionalProperties":false}}
]}`

// level3Engine returns an engine that uses level3Catalog.
func level3Engine(t *testing.T) *Engine {
	t.Helper()
	e := newEngine(t)
	c, err := catalog.Parse([]byte(level3Catalog))
	if err != nil {
		t.Fatal(err)
	}
	e.catalog = c
	return e
}

// resProps returns a resource of the given type and properties value.
func resProps(id, typ, props string) string {
	return `{"id":"` + id + `","type":"` + typ +
		`","provider":{"name":"cisco"},"properties":` + props + `}`
}

func TestLevel3(t *testing.T) {
	const at = "/topology/resources/"
	tests := []struct {
		name      string
		resources []string
		want      []string // code and pointer
	}{
		{"known type", []string{resTyped("r1", "network.vlan")}, nil},
		{"known type without a profile", []string{resProps("r1", "network.vlan", `{"mtu":"x"}`)}, nil},
		{"unknown type of a covered category", []string{resTyped("r1", "network.vlans")},
			[]string{"V-DOM-001 " + at + "0/type"}},
		{"category without types", []string{resTyped("r1", "compute.vm")}, nil},
		{"custom type", []string{resTyped("r1", "osiris.example.widget")}, nil},
		{"matching and undeclared properties",
			[]string{resProps("r1", "network.port", `{"mtu":9000,"other":true}`)}, nil},
		{"undeclared property of a closed profile",
			[]string{resProps("r1", "network.closed", `{"other":true}`)},
			[]string{"V-DOM-004 " + at + "0/properties/other"}},
		{"nested and escaped properties in pointer order",
			[]string{resProps("r1", "network.port", `{"mtu":"1","lanes":[1,"2"],"a/b":3}`)},
			[]string{"V-DOM-004 " + at + "0/properties/a~1b",
				"V-DOM-004 " + at + "0/properties/lanes/1",
				"V-DOM-004 " + at + "0/properties/mtu"}},
		{"types before properties",
			[]string{resProps("r1", "network.port", `{"mtu":"1"}`), resTyped("r2", "network.vlans")},
			[]string{"V-DOM-001 " + at + "1/type", "V-DOM-004 " + at + "0/properties/mtu"}},
	}
	e := level3Engine(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep, _ := diagCodes(t, e, topo(tt.resources, nil, nil),
				Options{Profile: ProfileStrict})
			var got []string
			for _, d := range rep.Diagnostics {
				got = append(got, d.Code+" "+d.Pointer)
				if d.Level != 3 || d.Severity == SeverityError {
					t.Errorf("%s: level %d, severity %s", d.Code, d.Level, d.Severity)
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
			if !rep.Conforms || !rep.Complete ||
				!reflect.DeepEqual(rep.LevelsRun, []int{1, 2, 3}) {
				t.Errorf("report %+v", rep)
			}
		})
	}
}

func TestLevel3Diagnostic(t *testing.T) {
	rep, _ := diagCodes(t, level3Engine(t),
		topo([]string{resProps("r1", "network.port", `{"mtu":"TST-SECRET-01"}`)}, nil, nil),
		Options{Profile: ProfileStrict})
	want := []Diagnostic{{Code: "V-DOM-004", Level: 3, Severity: SeverityInfo,
		Pointer: "/topology/resources/0/properties/mtu", Keyword: "type",
		SchemaPointer: "/types/1/properties_schema/properties/mtu/type",
		Message: "differs from the property profile of network.port: " +
			"expected type integer"}}
	if !reflect.DeepEqual(rep.Diagnostics, want) {
		t.Errorf("got %+v, want %+v", rep.Diagnostics, want)
	}
}

// TestLevel3Runs checks which documents and profiles Level 3 runs for.
func TestLevel3Runs(t *testing.T) {
	unknown := resTyped("r1", "network.vlans")
	tests := []struct {
		name    string
		doc     string
		profile Profile
		codes   []string
		levels  []int
	}{
		{"default", topo([]string{unknown}, nil, nil), ProfileDefault, nil, []int{1, 2}},
		{"after a Level 2 error", topo([]string{unknown, unknown}, nil, nil), ProfileStrict,
			[]string{"V-ID-001", "V-DOM-001", "V-DOM-001"}, []int{1, 2, 3}},
		{"not after a Level 1 error", topo([]string{unknown, `{"id":"r2"}`}, nil, nil), ProfileStrict,
			[]string{"V-RES-001", "V-RES-001"}, []int{1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep, codes := diagCodes(t, level3Engine(t), tt.doc,
				Options{Profile: tt.profile})
			if len(codes)+len(tt.codes) > 0 && !reflect.DeepEqual(codes, tt.codes) ||
				!reflect.DeepEqual(rep.LevelsRun, tt.levels) ||
				rep.LevelsUnavailable != nil {
				t.Errorf("codes %v, report %+v", codes, rep)
			}
		})
	}
}

// TestLevel3NoVerdict checks that Level 3 fails closed when it cannot
// finish.
func TestLevel3NoVerdict(t *testing.T) {
	doc := topo([]string{resProps("r1", "network.port",
		`{"lanes":[`+strings.Repeat("1,", 5000)+`1]}`)}, nil, nil)
	e := level3Engine(t)
	parsed, err := decodeInput([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.level3(ctx, parsed, schema.Limits{}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: err = %v", err)
	}
	if _, err := e.level3(context.Background(), parsed, schema.Limits{MaxSteps: 100}); !errors.Is(err, ErrBudgetExceeded) {
		t.Errorf("budget: err = %v", err)
	}
}

// TestLevel3CodesAreAdvice checks that no Level 3 code is an error, so
// strict cannot reject a document the default profile accepts.
func TestLevel3CodesAreAdvice(t *testing.T) {
	e := newEngine(t)
	for _, code := range level3Codes {
		if info, ok := e.LookupCode(code); !ok || info.Severity == SeverityError {
			t.Errorf("%s: %+v", code, info)
		}
	}
}
