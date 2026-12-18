// OSIRIS JSON SDK - tests for diagnostic registry decoding.

package registry

import (
	"strings"
	"testing"

	"go.osirisjson.org/sdk/internal/bundle"
)

func TestParseEmbedded(t *testing.T) {
	b, err := bundle.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	data, _, err := b.Diagnostics("1.0")
	if err != nil {
		t.Fatal(err)
	}
	r, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if r.SpecVersion != "1.0" || len(r.Codes()) != 74 {
		t.Fatalf("spec %q, %d codes", r.SpecVersion, len(r.Codes()))
	}
	e, ok := r.Lookup("V-DOC-005")
	if !ok || e.Stage != 1 || e.DefaultSeverity != "warning" {
		t.Fatalf("V-DOC-005: %+v %v", e, ok)
	}
	if e, _ := r.Lookup("V-RES-003"); !e.Deprecated || e.ReplacedBy != "V-ID-001" {
		t.Fatalf("V-RES-003: %+v", e)
	}
}

func entry(fields string) string {
	return `{"specVersion":"1.0","codes":[{"code":"V-DOC-001","stage":1,` +
		`"defaultSeverity":"error","title":"t","description":"d",` +
		`"specUrl":"https://example.org/","tags":[]` + fields + `}]}`
}

func TestParseRejects(t *testing.T) {
	tests := []struct{ name, data, want string }{
		{"unknown field", entry(`,"extra":1`), "unknown field"},
		{"bad stage", strings.Replace(entry(""), `"stage":1`, `"stage":4`, 1), "stage"},
		{"bad severity", strings.Replace(entry(""), `"error"`, `"fatal"`, 1), "severity"},
		{"bad code", strings.Replace(entry(""), `V-DOC-001`, `X-1`, 1), "malformed"},
		{"missing replacement", entry(`,"deprecated":true,"replacedBy":"V-DOC-009"`), "invalid replacement"},
		{"self replacement", entry(`,"deprecated":true,"replacedBy":"V-DOC-001"`), "invalid replacement"},
		{"replacedBy alone", entry(`,"replacedBy":"V-DOC-001"`), "together"},
		{"http specUrl", strings.Replace(entry(""), "https://", "http://", 1), "https"},
		{"no codes", `{"specVersion":"1.0","codes":[]}`, "missing"},
		{"duplicate", `{"specVersion":"1.0","codes":[` +
			`{"code":"V-A-001","stage":1,"defaultSeverity":"error","title":"t"},` +
			`{"code":"V-A-001","stage":1,"defaultSeverity":"error","title":"t"}]}`, "duplicate"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.data))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want error containing %q", err, tt.want)
			}
		})
	}
}

func TestParseEmbeddedAuthoring(t *testing.T) {
	b, err := bundle.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	data, _, err := b.TaxonomyDiagnostics("1.1")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParseAuthoring(data)
	if err != nil {
		t.Fatalf("ParseAuthoring: %v", err)
	}
	if r.SpecVersion != "1.1" || len(r.Codes()) == 0 {
		t.Fatalf("spec %q, %d codes", r.SpecVersion, len(r.Codes()))
	}
	if _, err := Parse(data); err == nil {
		t.Fatal("Parse accepted a T-* registry")
	}
}

func authoring(fields string) string {
	return `{"specVersion":"1.1","codes":[{"code":"T-SRC-001",` +
		`"defaultSeverity":"error","title":"t","description":"d",` +
		`"tags":[]` + fields + `}]}`
}

func TestParseAuthoring(t *testing.T) {
	r, err := ParseAuthoring([]byte(authoring("")))
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := r.Lookup("T-SRC-001"); !ok || e.Stage != 0 {
		t.Fatalf("T-SRC-001: %+v %v", e, ok)
	}
	tests := []struct{ name, data, want string }{
		{"stage", authoring(`,"stage":1`), "stage"},
		{"V code", strings.Replace(authoring(""), "T-SRC-001", "V-DOC-001", 1), "malformed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseAuthoring([]byte(tt.data))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want error containing %q", err, tt.want)
			}
		})
	}
}
