// OSIRIS JSON SDK - tests of the validation package exported identifiers.

package validation

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

const validDoc = `{
  "version": "1.0.0",
  "metadata": {"timestamp": "2026-12-03T10:00:00Z"},
  "topology": {
    "resources": [
      {"id": "r1", "type": "network.switch", "name": "LAB-SW01",
       "provider": {"name": "cisco"}}
    ]
  }
}`

func newEngine(t *testing.T) *Engine {
	t.Helper()
	e, err := New(Config{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return e
}

func TestValidateProfiles(t *testing.T) {
	e := newEngine(t)
	tests := []struct {
		profile  Profile
		complete bool
		levels   int
	}{
		{ProfileBasic, true, 1},
		{"", true, 2},
		{ProfileStrict, true, 2}, // Level 3 has no rules, listed as unavailable
	}
	for _, tt := range tests {
		rep, err := e.Validate(context.Background(), []byte(validDoc),
			Options{Profile: tt.profile})
		if err != nil {
			t.Fatalf("%q: %v", tt.profile, err)
		}
		if rep.Complete != tt.complete || rep.Conforms != tt.complete {
			t.Errorf("%q: complete=%v conforms=%v, want both %v",
				tt.profile, rep.Complete, rep.Conforms, tt.complete)
		}
		if len(rep.Diagnostics) != 0 || len(rep.LevelsRun) != tt.levels {
			t.Errorf("%q: unexpected report %+v", tt.profile, rep)
		}
		var unavail []int
		if tt.profile == ProfileStrict {
			unavail = []int{3}
		}
		if !reflect.DeepEqual(rep.LevelsUnavailable, unavail) {
			t.Errorf("%q: LevelsUnavailable = %v", tt.profile,
				rep.LevelsUnavailable)
		}
	}
}

func TestValidateReportIdentity(t *testing.T) {
	rep, err := newEngine(t).Validate(context.Background(),
		[]byte(validDoc), Options{Profile: ProfileBasic})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Schema.Kind != "schema" || rep.Schema.Version != "1.0" ||
		len(rep.Schema.SHA256) != 64 || rep.Schema.Source != "https://osirisjson.org/schema/v1.0/osiris.schema.json" {
		t.Errorf("schema identity %+v", rep.Schema)
	}
	if rep.Registry.Kind != "diagnostics" || rep.Registry.Version != "1.0" ||
		len(rep.Registry.SHA256) != 64 || rep.Registry.Source != "" {
		t.Errorf("registry identity %+v", rep.Registry)
	}
	if rep.DeclaredVersion != "1.0.0" || len(rep.InputSHA256) != 64 ||
		rep.ContractVersion != ContractVersion || rep.Profile != ProfileBasic {
		t.Errorf("report header %+v", rep)
	}
}

func TestValidateInvalidIsCompleteUnderAnyProfile(t *testing.T) {
	doc := strings.Replace(validDoc, `"network.switch"`, `"Switch"`, 1)
	for _, p := range []Profile{ProfileBasic, ProfileDefault, ProfileStrict} {
		rep, err := newEngine(t).Validate(context.Background(),
			[]byte(doc), Options{Profile: p})
		if err != nil {
			t.Fatal(err)
		}
		if !rep.Complete || rep.Conforms || rep.Counts.Errors != 1 {
			t.Fatalf("%s: %+v", p, rep)
		}
		d := rep.Diagnostics[0]
		if d.Pointer != "/topology/resources/0/type" || d.Keyword != "pattern" {
			t.Errorf("diagnostic %+v", d)
		}
		if strings.Contains(d.Message, "Switch") {
			t.Errorf("message leaks input value: %q", d.Message)
		}
	}
}

// manyBadResources returns a document with n resources missing "id".
func manyBadResources(n int) []byte {
	var b strings.Builder
	b.WriteString(`{"version":"1.0.0","metadata":{"timestamp":` +
		`"2026-12-03T10:00:00Z"},"topology":{"resources":[`)
	for i := range n {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"type":"network.switch","provider":{"name":"cisco"}}`)
	}
	b.WriteString(`]}}`)
	return []byte(b.String())
}

func TestTruncationPreservesVerdict(t *testing.T) {
	rep, err := newEngine(t).Validate(context.Background(),
		manyBadResources(12), Options{Limits: Limits{MaxDiagnostics: 3}})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Truncated || len(rep.Diagnostics) != 4 ||
		rep.Counts.Errors != 12 || rep.Conforms || !rep.Complete {
		t.Fatalf("report %+v", rep)
	}
	if last := rep.Diagnostics[3]; last.Code != "V-DIAG-001" ||
		last.Severity != SeverityWarning || last.Pointer != "" {
		t.Fatalf("cap notice %+v", last)
	}
}

func TestPerCodeCap(t *testing.T) {
	rep, err := newEngine(t).Validate(context.Background(),
		manyBadResources(60), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Truncated || len(rep.Diagnostics) != DefaultMaxPerCode+1 ||
		rep.Counts.Errors != 60 {
		t.Fatalf("listed %d, counts %+v, truncated %v",
			len(rep.Diagnostics), rep.Counts, rep.Truncated)
	}
	notice := rep.Diagnostics[DefaultMaxPerCode]
	if notice.Code != "V-RES-001" ||
		!strings.Contains(notice.Message, "suppressed") {
		t.Fatalf("suppression notice %+v", notice)
	}
}

func TestDiagnosticOrderIsNumeric(t *testing.T) {
	rep, err := newEngine(t).Validate(context.Background(),
		manyBadResources(12), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for i, d := range rep.Diagnostics {
		want := fmt.Sprintf("/topology/resources/%d", i)
		if d.Pointer != want {
			t.Fatalf("diagnostic %d pointer %q, want %q", i, d.Pointer, want)
		}
	}
}

func TestValidateErrors(t *testing.T) {
	e := newEngine(t)
	ctx := context.Background()

	var se *SyntaxError
	if _, err := e.Validate(ctx, []byte(`{"version":`), Options{}); !errors.As(err, &se) {
		t.Errorf("truncated input: got %v, want *SyntaxError", err)
	}
	if _, err := e.Validate(ctx, []byte(validDoc+"{}"), Options{}); !errors.As(err, &se) {
		t.Errorf("trailing value: got %v, want *SyntaxError", err)
	}
	if _, err := e.Validate(ctx, []byte(validDoc), Options{Profile: "full"}); err == nil {
		t.Error("unknown profile: want error")
	}
	if _, err := e.Validate(ctx, []byte(validDoc),
		Options{Limits: Limits{MaxSchemaSteps: 3}}); !errors.Is(err, ErrBudgetExceeded) {
		t.Errorf("budget: got %v, want ErrBudgetExceeded", err)
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := e.Validate(cctx, []byte(validDoc), Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: got %v, want context.Canceled", err)
	}
}

func TestConcurrentValidate(t *testing.T) {
	e := newEngine(t)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			rep, err := e.Validate(context.Background(),
				manyBadResources(50), Options{})
			if err != nil || rep.Counts.Errors != 50 {
				t.Errorf("err=%v errors=%d", err, rep.Counts.Errors)
			}
		})
	}
	wg.Wait()
}

// localSchema requires a top-level "extra" member that the embedded
// schema does not know.
const localSchema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "required": ["version", "extra"]
}`

func TestLocalSchemaReplacesEmbedded(t *testing.T) {
	e, err := New(Config{LocalSchema: &LocalSchema{
		Data: []byte(localSchema), Source: "draft/osiris.schema.json"}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	rep, err := e.Validate(context.Background(), []byte(validDoc),
		Options{Profile: ProfileBasic})
	if err != nil {
		t.Fatal(err)
	}
	want := ArtifactIdentity{Kind: "schema", Version: "1.0",
		SHA256: "", Source: "draft/osiris.schema.json", Local: true}
	got := rep.Schema
	got.SHA256 = ""
	if got != want || len(rep.Schema.SHA256) != 64 {
		t.Errorf("schema identity %+v", rep.Schema)
	}
	if rep.Registry.Local {
		t.Errorf("registry marked local: %+v", rep.Registry)
	}
	if rep.Conforms || rep.Counts.Errors != 1 ||
		rep.Diagnostics[0].Pointer != "" {
		t.Errorf("local schema not applied: %+v", rep)
	}
}

func TestLocalSchemaRejected(t *testing.T) {
	for _, data := range []string{
		`{`,
		`{"$schema": "https://json-schema.org/draft/2020-12/schema", "maxLength": 3}`,
	} {
		_, err := New(Config{LocalSchema: &LocalSchema{Data: []byte(data)}})
		if err == nil || !strings.Contains(err.Error(), "local schema") {
			t.Errorf("%s: err = %v", data, err)
		}
	}
}
