// OSIRIS JSON SDK - tests for the derived log record schema.
//
// Records are the examples of testdata/valid/log/log.json, changed one
// way at a time, validated against the generated schema as an external
// caller would. The finding tests change the log contract so that the
// schema cannot be derived.

package lexicon

import (
	"context"
	"encoding/json"
	"testing"

	"go.osirisjson.org/sdk/internal/schema"
)

const logFile = "log/log.json"

func TestLogRecords(t *testing.T) {
	m := validTree(t)
	s, err := schema.Compile(generated(t, m)["osiris.log.schema.json"])
	if err == nil {
		t.Fatal("the relative $id must not compile without a base URI")
	}
	c := schema.NewCompiler()
	const uri = "file:///osiris.log.schema.json"
	if err := c.AddResource(uri, generated(t, m)["osiris.log.schema.json"]); err != nil {
		t.Fatal(err)
	}
	if s, err = c.Compile(uri); err != nil {
		t.Fatal(err)
	}
	const (
		run    = 0 // run scope, severity warn by its rule
		target = 1 // target scope, debug
		either = 2 // either scope, two severity rules
	)
	tests := []struct {
		name    string
		example int
		change  func(r map[string]any)
		valid   bool
	}{
		{"run", run, func(map[string]any) {}, true},
		{"target", target, func(map[string]any) {}, true},
		{"either", either, func(map[string]any) {}, true},
		{"optional envelope attribute", target, func(r map[string]any) { r["resource_id"] = "a" }, true},
		{"unknown event", run, func(r map[string]any) { r["event"] = "stopped" }, false},
		{"missing event", run, func(r map[string]any) { delete(r, "event") }, false},
		{"missing event attribute", run, func(r map[string]any) { delete(r, "targets") }, false},
		{"attribute of another event", target, func(r map[string]any) { r["verified"] = true }, false},
		{"unknown attribute", run, func(r map[string]any) { r["user"] = "admin" }, false},
		{"wrong message", run, func(r map[string]any) { r["message"] = "started" }, false},
		{"value outside registry", run, func(r map[string]any) { r["purpose"] = "test" }, false},
		{"wrong version", run, func(r map[string]any) { r["log_contract_version"] = "1.0.0" }, false},
		{"wrong type", run, func(r map[string]any) { r["targets"] = "2" }, false},
		{"constraint", run, func(r map[string]any) { r["targets"] = 1.5 }, false},
		{"missing object member", run, func(r map[string]any) { r["generator"] = map[string]any{} }, false},
		{"unknown object member", run, func(r map[string]any) { obj(r, "/generator")["os"] = "linux" }, false},
		{"target member in run scope", run, func(r map[string]any) { obj(r, "/scope")["host"] = "a" }, false},
		{"run member in target scope", target, func(r map[string]any) { obj(r, "/scope")["regions"] = []any{} }, false},
		{"run scope for either", either, func(r map[string]any) {
			r["scope"] = map[string]any{"providers": []any{}, "regions": []any{}}
		}, true},
		{"mixed scope for either", either, func(r map[string]any) { obj(r, "/scope")["regions"] = []any{} }, false},
		{"severity limited attribute", either, func(r map[string]any) { obj(r, "/scope")["tenant"] = "a" }, false},
		{"default severity ignored", either, func(r map[string]any) { r["severity"] = "warn" }, false},
		{"second rule", either, func(r map[string]any) { r["verified"], r["severity"] = false, "warn" }, true},
		{"second rule ignored", either, func(r map[string]any) { r["verified"] = false }, false},
		{"first rule wins", either, func(r map[string]any) {
			r["verified"], r["targets"], r["severity"] = false, 10, "debug"
		}, true},
		{"first rule ignored", either, func(r map[string]any) {
			r["verified"], r["targets"], r["severity"] = false, 10, "warn"
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := decodeJSON(t, m[logFile].Data)
			rec := at(doc, "/examples").([]any)[tt.example].(map[string]any)
			tt.change(rec)
			data, err := json.Marshal(rec)
			if err != nil {
				t.Fatal(err)
			}
			v, err := schema.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			errs, err := s.Validate(context.Background(), v, schema.Limits{})
			if err != nil {
				t.Fatal(err)
			}
			if (len(errs) == 0) != tt.valid {
				t.Errorf("valid %v, want %v: %+v", len(errs) == 0, tt.valid, errs)
			}
		})
	}
}

func TestLogSchemaFindings(t *testing.T) {
	const run = "/events/run_started"
	tests := []struct {
		name    string
		change  func(d map[string]any)
		code    string
		pointer string
	}{
		{"unsupported keyword", func(d map[string]any) {
			obj(d, "/attributes/targets/schema")["multipleOf"] = 2
		}, "T-LOG-003", "/attributes/targets/schema/multipleOf"},
		{"nested registry", func(d map[string]any) {
			obj(d, "/attributes/scope.regions/schema")["items"] =
				map[string]any{"registry": "phases"}
		}, "T-LOG-003", "/attributes/scope.regions/schema/items/registry"},
		{"registry and enum", func(d map[string]any) {
			obj(d, "/attributes/purpose/schema")["enum"] = []any{"audit"}
		}, "T-LOG-003", "/attributes/purpose/schema/enum"},
		{"invalid condition", func(d map[string]any) {
			obj(d, run+"/severity_rules/0/when")["required"] = []any{"targets", "targets"}
		}, "T-LOG-003", run + "/severity_rules/0/when/required"},
		{"invalid constraint", func(d map[string]any) {
			obj(d, run+"/constraints/0")["type"] = "record"
		}, "T-LOG-003", run + "/constraints/0/type"},
		{"example fails", func(d map[string]any) {
			at(d, "/examples").([]any)[0].(map[string]any)["targets"] = "2"
		}, "T-LOG-004", "/examples/0/targets"},
		{"examples not an array", func(d map[string]any) {
			d["examples"] = map[string]any{}
		}, "T-LOG-001", "/examples"},
		{"event not required", func(d map[string]any) {
			obj(d, "/record")["required"] = []any{"timestamp", "severity",
				"message", "generator", "scope"}
		}, "T-LOG-001", "/record/required"},
		{"event without registry", func(d map[string]any) {
			delete(obj(d, "/attributes/event/schema"), "registry")
		}, "T-LOG-001", "/attributes/event/schema/registry"},
		{"version mismatch", func(d map[string]any) {
			obj(d, "/metadata")["version"] = "1.1.0-test.2"
		}, "T-LOG-002", "/attributes/log_contract_version/schema/const"},
		{"unknown location", func(d map[string]any) {
			obj(d, "/attributes/verified")["location"] = "target"
		}, "T-LOG-002", "/attributes/verified/location"},
		{"name outside location", func(d map[string]any) {
			obj(d, "/attributes/verified")["location"] = "generator"
		}, "T-LOG-002", "/attributes/verified/location"},
		{"object attribute on an event", func(d map[string]any) {
			obj(d, run)["optional_attributes"] = []any{"scope.host"}
		}, "T-LOG-002", run + "/optional_attributes/0"},
		{"unknown event scope", func(d map[string]any) {
			obj(d, run)["scope"] = "site"
		}, "T-LOG-002", run + "/scope"},
		{"unknown attribute scope", func(d map[string]any) {
			obj(d, "/scope_attributes/host")["scope"] = "site"
		}, "T-LOG-002", "/scope_attributes/host/scope"},
		{"scope attribute without class", func(d map[string]any) {
			delete(obj(d, "/scope_attributes"), "host")
		}, "T-LOG-002", "/attributes/scope.host"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := validTree(t)
			edit(t, m, logFile, tt.change)
			fs, err := newChecker(t).Check(context.Background(), m, Options{})
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, f := range fs {
				t.Logf("%s %s#%s %s", f.Code, f.File, f.Pointer, f.Message)
				found = found || f.Code == tt.code && f.File == logFile &&
					f.Pointer == tt.pointer
			}
			if !found {
				t.Errorf("no %s at %s", tt.code, tt.pointer)
			}
		})
	}
}
