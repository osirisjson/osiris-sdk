// OSIRIS JSON SDK - tests for Level 1 guards, version routing and
// diagnostic code classification.

package validation

import (
	"context"
	"strings"
	"testing"

	"go.osirisjson.org/sdk/internal/schema"
)

// diagCodes validates doc and returns the listed diagnostic codes.
func diagCodes(t *testing.T, e *Engine, doc string, opts Options) (Report, []string) {
	t.Helper()
	rep, err := e.Validate(context.Background(), []byte(doc), opts)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	codes := make([]string, 0, len(rep.Diagnostics))
	for _, d := range rep.Diagnostics {
		codes = append(codes, d.Code)
	}
	return rep, codes
}

// withTopology returns a document with the given version and topology
// JSON text.
func withTopology(version, topology string) string {
	return `{"version":"` + version + `","metadata":{"timestamp":` +
		`"2026-12-03T10:00:00Z"},"topology":` + topology + `}`
}

const okResource = `{"id":"r1","type":"network.switch","provider":{"name":"cisco"}}`

func TestLevel1Codes(t *testing.T) {
	e := newEngine(t)
	tests := []struct {
		name, doc, pointer string
		want               []string
	}{
		{"array document", `[]`, "", []string{"V-DOC-001"}},
		{"string document", `"x"`, "", []string{"V-DOC-001"}},
		{"missing version", `{"metadata":{},"topology":{}}`, "", []string{"V-DOC-002"}},
		{"numeric version", `{"version":1}`, "/version", []string{"V-DOC-003"}},
		{"non-semver version", `{"version":"1.0"}`, "/version", []string{"V-DOC-003"}},
		{"unsupported major", `{"version":"2.0.0"}`, "/version", []string{"V-DOC-004"}},
		{"major zero", `{"version":"0.9.0"}`, "/version", []string{"V-DOC-004"}},
		{"major with leading zero", withTopology("01.0.0", `{"resources":[]}`),
			"/version", []string{"V-DOC-004"}},
		{"schema not a URI",
			strings.Replace(withTopology("1.0.0", `{"resources":[]}`), `{"version"`,
				`{"$schema":"not a uri","version"`, 1),
			"/$schema", []string{"V-DOC-006"}},
		{"schema not a string",
			strings.Replace(withTopology("1.0.0", `{"resources":[]}`), `{"version"`,
				`{"$schema":5,"version"`, 1),
			"/$schema", []string{"V-DOC-006"}},
		{"schema unrelated URI",
			strings.Replace(withTopology("1.0.0", `{"resources":[]}`), `{"version"`,
				`{"$schema":"https://example.org/unrelated.schema.json","version"`, 1),
			"/$schema", []string{"V-DOC-006"}},
		{"schema zero-padded major",
			strings.Replace(withTopology("1.0.0", `{"resources":[]}`), `{"version"`,
				`{"$schema":"https://osirisjson.org/schema/v01.0/osiris.schema.json","version"`, 1),
			"/$schema", []string{"V-DOC-006"}},
		{"schema zero-padded minor",
			strings.Replace(withTopology("1.0.0", `{"resources":[]}`), `{"version"`,
				`{"$schema":"https://osirisjson.org/schema/v1.00/osiris.schema.json","version"`, 1),
			"/$schema", []string{"V-DOC-006"}},
		{"schema JSON Schema dialect",
			strings.Replace(withTopology("1.0.0", `{"resources":[]}`), `{"version"`,
				`{"$schema":"https://json-schema.org/draft/2020-12/schema","version"`, 1),
			"/$schema", []string{"V-DOC-006"}},
		{"unrelated object", `{"name":"LAB-RTR01"}`, "", []string{"V-DOC-002"}},
		{"missing metadata and topology", `{"version":"1.0.0"}`, "",
			[]string{"V-DOC-002", "V-DOC-002"}},
		{"missing timestamp",
			`{"version":"1.0.0","metadata":{},"topology":{"resources":[]}}`,
			"/metadata", []string{"V-META-001"}},
		{"bad timestamp",
			`{"version":"1.0.0","metadata":{"timestamp":"yesterday"},"topology":{"resources":[]}}`,
			"/metadata/timestamp", []string{"V-META-002", "V-META-002"}},
		{"timestamp not string",
			`{"version":"1.0.0","metadata":{"timestamp":1},"topology":{"resources":[]}}`,
			"/metadata/timestamp", []string{"V-META-001"}},
		{"metadata not object",
			`{"version":"1.0.0","metadata":[],"topology":{"resources":[]}}`,
			"/metadata", []string{"V-META-001"}},
		{"missing resources", withTopology("1.0.0", `{}`), "/topology",
			[]string{"V-TPGY-001"}},
		{"resources not array", withTopology("1.0.0", `{"resources":{}}`),
			"/topology/resources", []string{"V-TPGY-002"}},
		{"connections not array",
			withTopology("1.0.0", `{"resources":[],"connections":1}`),
			"/topology/connections", []string{"V-TPGY-003"}},
		{"groups not array",
			withTopology("1.0.0", `{"resources":[],"groups":"x"}`),
			"/topology/groups", []string{"V-TPGY-004"}},
		{"resource missing provider",
			withTopology("1.0.0", `{"resources":[{"id":"r1","type":"network.switch"}]}`),
			"/topology/resources/0", []string{"V-RES-001"}},
		{"resource bad type",
			withTopology("1.0.0", `{"resources":[{"id":"r1","type":"Switch","provider":{"name":"cisco"}}]}`),
			"/topology/resources/0/type", []string{"V-TYPE-006"}},
		{"resource empty type",
			withTopology("1.0.0", `{"resources":[{"id":"r1","type":"","provider":{"name":"cisco"}}]}`),
			"/topology/resources/0/type", []string{"V-RES-004"}},
		{"connection empty type",
			withTopology("1.0.0", `{"resources":[`+okResource+`],"connections":[{"id":"c1","type":"","source":"r1","target":"r1"}]}`),
			"/topology/connections/0/type", []string{"V-CONN-006"}},
		{"group empty type",
			withTopology("1.0.0", `{"resources":[],"groups":[{"id":"g1","type":""}]}`),
			"/topology/groups/0/type", []string{"V-GRP-004"}},
		{"connection bad type",
			withTopology("1.0.0", `{"resources":[`+okResource+`],"connections":[{"id":"c1","type":"Link","source":"r1","target":"r1"}]}`),
			"/topology/connections/0/type", []string{"V-TYPE-006"}},
		{"group bad type",
			withTopology("1.0.0", `{"resources":[],"groups":[{"id":"g1","type":"Site"}]}`),
			"/topology/groups/0/type", []string{"V-TYPE-006"}},
		{"provider not object",
			withTopology("1.0.0", `{"resources":[{"id":"r1","type":"network.switch","provider":"cisco"}]}`),
			"/topology/resources/0/provider", []string{"V-RES-007"}},
		{"connection missing fields",
			withTopology("1.0.0", `{"resources":[`+okResource+`],"connections":[{"id":"c1","type":"network.link","source":"r1"}]}`),
			"/topology/connections/0", []string{"V-CONN-001"}},
		{"group missing type",
			withTopology("1.0.0", `{"resources":[],"groups":[{"id":"g1"}]}`),
			"/topology/groups/0", []string{"V-GRP-001"}},
		{"resource empty extension key",
			withTopology("1.0.0", `{"resources":[{"id":"r1","type":"network.switch","provider":{"name":"cisco"},"extensions":{"":{}}}]}`),
			"/topology/resources/0/extensions/", []string{"V-EXT-001"}},
		{"connection empty extension key",
			withTopology("1.0.0", `{"resources":[`+okResource+`],"connections":[{"id":"c1","type":"network.link","source":"r1","target":"r1","extensions":{"":{}}}]}`),
			"/topology/connections/0/extensions/", []string{"V-EXT-001"}},
		{"group empty extension key",
			withTopology("1.0.0", `{"resources":[],"groups":[{"id":"g1","type":"logical.site","extensions":{"":{}}}]}`),
			"/topology/groups/0/extensions/", []string{"V-EXT-001"}},
		{"group members not array",
			withTopology("1.0.0", `{"resources":[],"groups":[{"id":"g1","type":"logical.site","members":"r1"}]}`),
			"/topology/groups/0/members", []string{"V-GRP-006"}},
		{"group children not array",
			withTopology("1.0.0", `{"resources":[],"groups":[{"id":"g1","type":"logical.site","children":{}}]}`),
			"/topology/groups/0/children", []string{"V-GRP-008"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep, codes := diagCodes(t, e, tt.doc, Options{})
			if strings.Join(codes, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("codes %v, want %v (%+v)", codes, tt.want,
					rep.Diagnostics)
			}
			if d := rep.Diagnostics[0]; d.Pointer != tt.pointer ||
				d.Level != 1 || d.Severity != SeverityError {
				t.Errorf("diagnostic %+v, want pointer %q", d, tt.pointer)
			}
			if !rep.Complete || rep.Conforms {
				t.Errorf("complete=%v conforms=%v", rep.Complete, rep.Conforms)
			}
		})
	}
}

func TestVersionRouting(t *testing.T) {
	e := newEngine(t)
	newer := withTopology("1.3.0", `{"resources":[`+okResource+`]}`)
	tests := []struct {
		name     string
		doc      string
		hint     string
		want     []string
		conforms bool
	}{
		{"current minor", withTopology("1.0.7", `{"resources":[]}`), "", nil, true},
		{"newer minor falls back", newer, "", []string{"V-DOC-005"}, true},
		{"huge minor falls back",
			withTopology("1.99999999999999999999.0", `{"resources":[]}`), "",
			[]string{"V-DOC-005"}, true},
		{"hint overrides version", newer, "1.0.0", nil, true},
		{"hint newer minor", withTopology("1.0.0", `{"resources":[]}`), "1.2.0",
			[]string{"V-DOC-005"}, true},
		{"non-semver hint", newer, "1.0", []string{"V-DOC-004"}, false},
		{"schema URI overrides version",
			strings.Replace(newer, `{"version"`,
				`{"$schema":"https://osirisjson.org/schema/v1.0/osiris.schema.json","version"`, 1),
			"", nil, true},
		{"schema URI unsupported major",
			strings.Replace(withTopology("1.0.0", `{"resources":[]}`), `{"version"`,
				`{"$schema":"https://osirisjson.org/schema/v2.0/osiris.schema.json","version"`, 1),
			"", []string{"V-DOC-004"}, false},
		{"schema URI cannot hide bad major",
			strings.Replace(withTopology("2.0.0", `{"resources":[]}`), `{"version"`,
				`{"$schema":"https://osirisjson.org/schema/v1.0/osiris.schema.json","version"`, 1),
			"", []string{"V-DOC-004"}, false},
		{"unrelated schema URI takes no part in routing",
			strings.Replace(newer, `{"version"`,
				`{"$schema":"https://example.org/v1.0/osiris.schema.json","version"`, 1),
			"", []string{"V-DOC-006", "V-DOC-005"}, false},
		{"schema URI two-digit minor",
			strings.Replace(withTopology("1.0.0", `{"resources":[]}`), `{"version"`,
				`{"$schema":"https://osirisjson.org/schema/v1.10/osiris.schema.json","version"`, 1),
			"", []string{"V-DOC-005"}, true},
		{"schema URI newer minor",
			strings.Replace(withTopology("1.0.0", `{"resources":[]}`), `{"version"`,
				`{"$schema":"https://osirisjson.org/schema/v1.2/osiris.schema.json","version"`, 1),
			"", []string{"V-DOC-005"}, true},
		{"hint keeps unrelated schema URI error",
			strings.Replace(withTopology("1.0.0", `{"resources":[]}`), `{"version"`,
				`{"$schema":"https://example.org/unrelated.schema.json","version"`, 1),
			"1.0.0", []string{"V-DOC-006"}, false},
		{"hint cannot hide bad major", withTopology("2.0.0", `{"resources":[]}`),
			"1.0.0", []string{"V-DOC-004"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep, codes := diagCodes(t, e, tt.doc,
				Options{Profile: ProfileBasic, SchemaHint: tt.hint})
			if strings.Join(codes, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("codes %v, want %v", codes, tt.want)
			}
			if rep.Conforms != tt.conforms {
				t.Errorf("conforms=%v, want %v", rep.Conforms, tt.conforms)
			}
		})
	}
}

func TestDocumentMessages(t *testing.T) {
	e := newEngine(t)
	tests := []struct{ name, doc, want string }{
		{"unrelated object", `{"name":"LAB-RTR01"}`,
			`expected an OSIRIS JSON document containing "version", "metadata" and "topology"`},
		{"missing version only", `{"metadata":{},"topology":{}}`,
			`missing required top-level property "version"`},
		{"unrelated schema URI",
			strings.Replace(withTopology("1.0.0", `{"resources":[]}`), `{"version"`,
				`{"$schema":"https://example.org/unrelated.schema.json","version"`, 1),
			`"$schema" does not identify an OSIRIS JSON schema; expected ` +
				`https://osirisjson.org/schema/vMAJOR.MINOR/osiris.schema.json`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep, _ := diagCodes(t, e, tt.doc, Options{})
			if len(rep.Diagnostics) != 1 || rep.Diagnostics[0].Message != tt.want {
				t.Fatalf("diagnostics %+v, want one with message %q",
					rep.Diagnostics, tt.want)
			}
		})
	}
}

func TestFallbackWarningPrecedesSchemaErrors(t *testing.T) {
	doc := withTopology("1.1.0", `{"resources":[{"id":"r1","type":"network.switch"}]}`)
	rep, codes := diagCodes(t, newEngine(t), doc, Options{})
	if len(codes) != 2 || codes[0] != "V-DOC-005" || codes[1] != "V-RES-001" {
		t.Fatalf("codes %v", codes)
	}
	if rep.Counts.Warnings != 1 || rep.Counts.Errors != 1 ||
		rep.Diagnostics[0].Severity != SeverityWarning {
		t.Fatalf("counts %+v", rep.Counts)
	}
}

func TestEmittedCodesAreRegistered(t *testing.T) {
	e := newEngine(t)
	for _, code := range level1Codes {
		info, ok := e.LookupCode(code)
		if !ok || info.Deprecated || info.Level != 1 || info.Title == "" {
			t.Errorf("%s: %+v %v", code, info, ok)
		}
		if code != codeOutputCapped &&
			!strings.HasPrefix(info.SpecURL, "https://osirisjson.org/") {
			t.Errorf("%s: spec URL %q", code, info.SpecURL)
		}
	}
	if _, ok := e.LookupCode("V-NOPE-001"); ok {
		t.Error("unknown code found")
	}
	if n := len(e.Codes()); n != 74 {
		t.Errorf("%d registered codes, want 74", n)
	}
}

func TestMessagesDoNotLeakValues(t *testing.T) {
	e := newEngine(t)
	for _, doc := range []string{
		`"SECRET-VALUE"`,
		`{"version":"SECRET-VALUE"}`,
		`{"version":"9.0.0-SECRET"}`,
		withTopology("1.0.0", `{"resources":[{"id":"r1","type":"SECRET-VALUE","provider":{"name":"cisco"}}]}`),
	} {
		rep, _ := diagCodes(t, e, doc, Options{})
		for _, d := range rep.Diagnostics {
			if strings.Contains(d.Message, "SECRET") {
				t.Errorf("message leaks input: %q", d.Message)
			}
		}
	}
}

func TestIsEmptyString(t *testing.T) {
	doc := map[string]any{
		"a/b": "",
		"m~n": map[string]any{"x": []any{"", "y"}},
		"s":   "z",
	}
	tests := []struct {
		pointer string
		want    bool
	}{
		{"/a~1b", true},
		{"/m~0n/x/0", true},
		{"/m~0n/x/1", false},
		{"/m~0n/x/2", false},
		{"/m~0n/x/-1", false},
		{"/m~0n/x/k", false},
		{"/s", false},
		{"/missing", false},
		{"/s/deeper", false},
		{"", false},
		{"relative", false},
	}
	for _, tt := range tests {
		if got := isEmptyString(doc, tt.pointer); got != tt.want {
			t.Errorf("isEmptyString(%q) = %v, want %v", tt.pointer, got, tt.want)
		}
	}
	if !isEmptyString("", "") {
		t.Error("root empty string not found")
	}
}

func TestClassifyVersionBackstop(t *testing.T) {
	for _, kw := range []string{"pattern", "type"} {
		got := classifySchemaError(schema.Error{InstanceLocation: "/version", Keyword: kw}, false)
		if got != "V-DOC-004" {
			t.Errorf("%s: got %s, want V-DOC-004", kw, got)
		}
	}
}
