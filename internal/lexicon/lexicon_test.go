// OSIRIS JSON SDK - tests for the OSIRIS JSON Lexicon source checks.
//
// testdata/valid is a small synthetic OSIRIS JSON Lexicon root that
// passes every check in both modes. Each case copies it into memory,
// changes one file and expects an exact set of findings, so a check
// that reports more than it should fails as well as one that misses a
// problem. testdata/core.schema.json stands in for the OSIRIS JSON core
// schema.

package lexicon

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"go.osirisjson.org/sdk/internal/registry"
	"go.osirisjson.org/sdk/internal/schema"
)

// validTree returns testdata/valid as an in-memory file system.
func validTree(t *testing.T) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	root := os.DirFS("testdata/valid")
	err := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(root, p)
		m[p] = &fstest.MapFile{Data: data}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func newChecker(t *testing.T) *Checker {
	t.Helper()
	core, err := os.ReadFile("testdata/core.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := New(embeddedRegistry(t), core)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// edit decodes the JSON file p of m, applies f and stores the result.
func edit(t *testing.T, m fstest.MapFS, p string, f func(doc map[string]any)) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(m[p].Data, &doc); err != nil {
		t.Fatal(err)
	}
	f(doc)
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	m[p].Data = data
}

// at returns the value at the slash-separated path of object keys and
// array indexes below doc.
func at(doc any, path string) any {
	cur := doc
	for _, tok := range strings.Split(strings.Trim(path, "/"), "/") {
		switch v := cur.(type) {
		case map[string]any:
			cur = v[tok]
		case []any:
			i := 0
			for _, c := range tok {
				i = i*10 + int(c-'0')
			}
			cur = v[i]
		}
	}
	return cur
}

// obj returns the object at path below doc.
func obj(doc any, path string) map[string]any {
	return at(doc, path).(map[string]any)
}

const (
	devices    = "resources/network/devices.json"
	interfaces = "resources/network/interfaces.json"
	netNaming  = "naming/resources.properties.network.json"
	router     = "/resources/0"
	routerPS   = "/resources/0/properties_schema"
	routerEx   = "/resources/0/osiris_example_resource"
)

// proposeArrays declares ip_address on the router port with the
// proposed array form, which only the network proposals accept.
func proposeArrays(d map[string]any) {
	obj(d, routerPS+"/properties")["ip_address"] = map[string]any{
		"anyOf": []any{
			map[string]any{"type": "string", "format": "ipv4"},
			map[string]any{"type": "array",
				"items": map[string]any{"type": "string", "format": "ipv4"}},
		},
		"examples": []any{[]any{"198.51.100.1"}},
	}
}

// addCompute adds a compute category: a module copied from the router
// entry, with only shared properties, and a naming schema that defines
// routing_protocol as def.
func addCompute(t *testing.T, m fstest.MapFS, def map[string]any) {
	t.Helper()
	const mod = "resources/compute/servers.json"
	m[mod] = &fstest.MapFile{Data: m[devices].Data}
	edit(t, m, mod, func(d map[string]any) {
		e := obj(d, router)
		d["family"], d["resources"] = "compute", []any{e}
		e["type"], e["related_types"] = "compute.server", []any{}
		for _, p := range []string{"/properties_schema/properties",
			"/osiris_example_resource/properties"} {
			delete(obj(e, p), "ip_address")
			delete(obj(e, p), "routing_protocol")
		}
		obj(e, "/osiris_example_resource")["type"] = "compute.server"
	})
	data, err := json.Marshal(map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$ref":    "#/$defs/compute",
		"$defs": map[string]any{"compute": map[string]any{
			"$ref":       "properties.json",
			"properties": map[string]any{"routing_protocol": def},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	m["naming/resources.properties.compute.json"] = &fstest.MapFile{Data: data}
}

// key identifies a finding in expectations.
type key struct{ code, file, ptr string }

func keys(fs []Finding) []key {
	out := make([]key, 0, len(fs))
	for _, f := range fs {
		out = append(out, key{f.Code, f.File, f.Pointer})
	}
	return sortKeys(out)
}

// sortKeys sorts k by file, pointer and code, and returns it.
func sortKeys(k []key) []key {
	sort.Slice(k, func(i, j int) bool {
		a, b := k[i], k[j]
		if a.file != b.file {
			return a.file < b.file
		}
		if a.ptr != b.ptr {
			return a.ptr < b.ptr
		}
		return a.code < b.code
	})
	return k
}

func check(t *testing.T, m fstest.MapFS, mode Mode) []Finding {
	t.Helper()
	fs, err := newChecker(t).Check(context.Background(), m,
		Options{Mode: mode})
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func TestValidTree(t *testing.T) {
	for _, mode := range []Mode{Documented, Draft} {
		if fs := check(t, validTree(t), mode); len(fs) != 0 {
			t.Errorf("mode %d: %+v", mode, fs)
		}
	}
}

func TestFindings(t *testing.T) {
	tests := []struct {
		name   string
		mode   Mode
		change func(t *testing.T, m fstest.MapFS)
		want   []key
	}{
		{"invalid JSON", Documented, func(t *testing.T, m fstest.MapFS) {
			m[interfaces].Data = []byte(`{"family":`)
		}, []key{{"T-SRC-001", interfaces, ""}}},
		{"duplicate member", Documented, func(t *testing.T, m fstest.MapFS) {
			m[interfaces].Data = []byte(strings.Replace(
				string(m[interfaces].Data), `"family": "network",`,
				`"family": "network", "family": "network",`, 1))
		}, []key{{"T-SRC-002", interfaces, "/family"}}},
		{"missing log", Documented, func(t *testing.T, m fstest.MapFS) {
			delete(m, "log/log.json")
		}, []key{{"T-SRC-003", "log/log.json", ""}}},
		{"missing type naming", Documented, func(t *testing.T, m fstest.MapFS) {
			delete(m, "naming/resources.json")
		}, []key{{"T-SRC-003", "naming/resources.json", ""}}},
		{"no modules", Documented, func(t *testing.T, m fstest.MapFS) {
			delete(m, devices)
			delete(m, interfaces)
		}, []key{{"T-SRC-003", "resources/", ""}}},
		{"naming without dialect", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, "naming/resources.json", func(d map[string]any) {
				delete(d, "$schema")
			})
		}, []key{{"T-SCH-006", "naming/resources.json", ""}}},
		{"profile without dialect", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				delete(obj(d, routerPS), "$schema")
			})
		}, []key{{"T-SCH-006", devices, routerPS}}},
		{"invalid profile", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerPS)["minProperties"] = "x"
			})
		}, []key{{"T-SCH-002", devices, routerPS + "/minProperties"}}},
		{"invalid keyword value", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerPS+"/properties/model")["minLength"] = "x"
			})
		}, []key{{"T-SCH-001", devices, routerPS + "/properties/model/minLength"}}},
		{"unresolved naming ref", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, netNaming, func(d map[string]any) {
				obj(d, "/$defs/network")["$ref"] = "missing.json"
			})
		}, []key{{"T-SCH-003", netNaming, "/$defs/network/$ref"}}},
		{"meta-schema violation", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, "naming/resources.json", func(d map[string]any) {
				d["title"] = 5
			})
		}, []key{{"T-SCH-005", "naming/resources.json", "/title"}}},
		{"metadata field missing", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				delete(obj(d, "/metadata"), "version")
			})
		}, []key{{"T-META-001", interfaces, "/metadata/version"}}},
		{"metadata differs", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				obj(d, "/metadata")["version"] = "1.1.0-test.2"
			})
		}, []key{{"T-META-002", interfaces, "/metadata/version"}}},
		{"wrong dialect", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				obj(d, "/metadata")["schema_dialect"] =
					"http://json-schema.org/draft-07/schema#"
			})
		}, []key{{"T-META-002", interfaces, "/metadata/schema_dialect"},
			{"T-META-003", interfaces, "/metadata/schema_dialect"}}},
		{"wrong schema file", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, "log/log.json", func(d map[string]any) {
				obj(d, "/metadata")["schema_file"] = "osiris.log.schema.json"
			})
		}, []key{{"T-META-004", "log/log.json", "/metadata/schema_file"}}},
		{"module without category", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				delete(d, "category")
			})
		}, []key{{"T-MOD-001", interfaces, "/category"}}},
		{"family mismatch", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				d["family"] = "compute"
			})
		}, []key{{"T-MOD-002", interfaces, "/family"}}},
		{"entry without title", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				delete(obj(d, router), "title")
			})
		}, []key{{"T-CAT-001", devices, router + "/title"}}},
		{"duplicate type", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				obj(d, router)["type"] = "network.router"
				obj(d, routerEx)["type"] = "network.router"
			})
		}, []key{{"T-CAT-002", interfaces, router + "/type"}}},
		{"wrong kind", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, router)["kind"] = "group"
			})
		}, []key{{"T-CAT-003", devices, router + "/kind"}}},
		{"type spelling", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, router)["type"] = "network.Router"
				obj(d, routerEx)["type"] = "network.Router"
			})
		}, []key{{"T-CAT-004", devices, router + "/type"},
			{"T-CAT-007", devices, "/resources/1/related_types/0"},
			{"T-CAT-007", interfaces, router + "/related_types/0"}}},
		{"type outside category", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				obj(d, router)["type"] = "compute.port"
				obj(d, routerEx)["type"] = "compute.port"
			})
		}, []key{{"T-CAT-005", interfaces, router + "/type"}}},
		{"unknown domain", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, router)["domains"] = []any{"it", "cloud"}
			})
		}, []key{{"T-CAT-006", devices, router + "/domains/1"}}},
		{"undefined related type", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				obj(d, router)["related_types"] = []any{"network.missing"}
			})
		}, []key{{"T-CAT-007", interfaces, router + "/related_types/0"}}},
		{"property without naming", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerPS+"/properties")["uptime_seconds"] =
					map[string]any{"type": "integer", "examples": []any{60}}
			})
		}, []key{{"T-NAM-001", devices, routerPS + "/properties/uptime_seconds"}}},
		{"proposal-only value", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				proposeArrays(d)
				obj(d, routerEx+"/properties")["ip_address"] =
					[]any{"198.51.100.1"}
			})
		}, []key{
			{"T-NAM-002", interfaces, routerPS + "/properties/ip_address"},
			{"T-NAM-002", interfaces, routerPS + "/properties/ip_address/examples/0"},
			{"T-NAM-002", interfaces, routerEx + "/properties/ip_address"}}},
		{"proposal-only value in draft mode", Draft, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				proposeArrays(d)
				obj(d, routerEx+"/properties")["ip_address"] =
					[]any{"198.51.100.1"}
			})
		}, nil},
		{"shared proposals apply with category naming", Draft, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, "naming/properties.json", func(d map[string]any) {
				obj(d, "/$defs/proposals")["propertyNames"] = map[string]any{
					"not": map[string]any{"enum": []any{"serial", "serial_no"}}}
			})
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerEx+"/properties")["serial_no"] = "TST0000001"
			})
		}, []key{{"T-NAM-003", devices, routerEx + "/properties/serial_no"}}},
		{"shared proposals are opt-in in documented mode", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, "naming/properties.json", func(d map[string]any) {
				obj(d, "/$defs/proposals")["propertyNames"] = map[string]any{
					"not": map[string]any{"enum": []any{"serial", "serial_no"}}}
			})
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerEx+"/properties")["serial_no"] = "TST0000001"
			})
		}, nil},
		{"declared type differs", Draft, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerPS+"/properties")["serial_number"] =
					map[string]any{"type": "integer"}
			})
		}, []key{
			{"T-EXM-003", devices, routerEx + "/properties/serial_number"},
			{"T-NAM-004", devices, routerPS + "/properties/serial_number"}}},
		{"declared type through anyOf and ref", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerPS)["$defs"] = map[string]any{
					"text": map[string]any{"type": "string"}}
				obj(d, routerPS+"/properties")["serial_number"] = map[string]any{
					"anyOf": []any{map[string]any{"$ref": "#/$defs/text"},
						map[string]any{"type": "null"}}}
			})
		}, []key{{"T-NAM-004", devices, routerPS + "/properties/serial_number"}}},
		{"integer beside string through allOf", Draft, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				p := obj(d, routerPS+"/properties/serial_number")
				p["allOf"] = []any{map[string]any{"type": "integer"}}
				delete(p, "examples")
				delete(obj(d, routerEx+"/properties"), "serial_number")
			})
		}, []key{{"T-NAM-004", devices, routerPS + "/properties/serial_number"}}},
		{"integer beside string through ref", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerPS)["$defs"] = map[string]any{
					"count": map[string]any{"type": "integer"}}
				p := obj(d, routerPS+"/properties/serial_number")
				p["$ref"] = "#/$defs/count"
				delete(p, "examples")
				delete(obj(d, routerEx+"/properties"), "serial_number")
			})
		}, []key{{"T-NAM-004", devices, routerPS + "/properties/serial_number"}}},
		{"nested items declaration", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				p := obj(d, routerPS+"/properties/routing_protocol")
				p["items"] = map[string]any{"type": "integer"}
				delete(p, "examples")
				delete(obj(d, routerEx+"/properties"), "routing_protocol")
			})
		}, []key{{"T-NAM-004", devices, routerPS + "/properties/routing_protocol/items"}}},
		{"nested items declaration through ref", Draft, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerPS)["$defs"] = map[string]any{
					"codes": map[string]any{"type": "integer"}}
				p := obj(d, routerPS+"/properties/routing_protocol")
				p["items"] = map[string]any{"$ref": "#/$defs/codes"}
				delete(p, "examples")
				delete(obj(d, routerEx+"/properties"), "routing_protocol")
			})
		}, []key{{"T-NAM-004", devices, routerPS + "/properties/routing_protocol/items"}}},
		{"example inside referenced defs", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerPS)["$defs"] = map[string]any{
					"serial": map[string]any{"type": "string",
						"examples": []any{5}}}
				p := obj(d, routerPS+"/properties/serial_number")
				p["$ref"] = "#/$defs/serial"
			})
		}, []key{
			{"T-EXM-004", devices, routerPS + "/$defs/serial/examples/0"},
			{"T-NAM-003", devices, routerPS + "/$defs/serial/examples/0"}}},
		{"example inside unreferenced defs", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerPS)["$defs"] = map[string]any{
					"spare": map[string]any{"type": "string",
						"examples": []any{5}}}
			})
		}, []key{{"T-EXM-004", devices, routerPS + "/$defs/spare/examples/0"}}},
		{"recursive profile", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerPS)["$defs"] = map[string]any{
					"tree": map[string]any{"type": "array",
						"items": map[string]any{"$ref": "#/$defs/tree"}}}
				obj(d, routerPS+"/properties")["routing_protocol"] =
					map[string]any{"$ref": "#/$defs/tree"}
				delete(obj(d, routerEx+"/properties"), "routing_protocol")
			})
		}, []key{{"T-NAM-004", devices, routerPS + "/$defs/tree/items"}}},
		{"untyped declaration", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerPS+"/properties")["serial_number"] =
					map[string]any{"description": "Serial."}
			})
		}, []key{{"T-NAM-004", devices, routerPS + "/properties/serial_number"}}},
		{"integer fits number", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				obj(d, routerPS+"/properties/speed_mbps")["type"] = "number"
			})
		}, nil},
		{"number does not fit integer", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, netNaming, func(d map[string]any) {
				obj(d, "/$defs/network/properties/speed_mbps")["type"] = "integer"
			})
			edit(t, m, interfaces, func(d map[string]any) {
				obj(d, routerPS+"/properties/speed_mbps")["type"] = "number"
			})
		}, []key{{"T-NAM-004", interfaces, routerPS + "/properties/speed_mbps"}}},
		{"unit differs", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				obj(d, routerPS+"/properties/speed_mbps")["x_osiris_unit"] = "Kbps"
			})
		}, []key{{"T-NAM-005", interfaces, routerPS + "/properties/speed_mbps"}}},
		{"unit missing", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				delete(obj(d, routerPS+"/properties/speed_mbps"), "x_osiris_unit")
			})
		}, []key{{"T-NAM-005", interfaces, routerPS + "/properties/speed_mbps"}}},
		{"nested example fails definition", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerPS+"/properties/routing_protocol/items")["examples"] =
					[]any{5}
			})
		}, []key{
			{"T-EXM-004", devices, routerPS + "/properties/routing_protocol/items/examples/0"},
			{"T-NAM-003", devices, routerPS + "/properties/routing_protocol/items/examples/0"}}},
		{"nested example fails naming only", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				items := obj(d, routerPS+"/properties/routing_protocol/items")
				delete(items, "type")
				items["examples"] = []any{5}
			})
		}, []key{
			{"T-NAM-003", devices, routerPS + "/properties/routing_protocol/items/examples/0"},
			{"T-NAM-004", devices, routerPS + "/properties/routing_protocol/items"}}},
		{"null naming schema", Documented, func(t *testing.T, m fstest.MapFS) {
			m[netNaming].Data = []byte("null")
		}, []key{{"T-SCH-001", netNaming, ""}, {"T-SCH-006", netNaming, ""}}},
		{"null shared naming", Documented, func(t *testing.T, m fstest.MapFS) {
			m["naming/properties.json"].Data = []byte("null")
			edit(t, m, devices, func(d map[string]any) {
				obj(d, router)["type"] = "network.Router"
				obj(d, routerEx)["type"] = "network.Router"
			})
		}, []key{
			{"T-SCH-001", "naming/properties.json", ""},
			{"T-SCH-006", "naming/properties.json", ""},
			{"T-SCH-003", netNaming, "/$defs/network/$ref"},
			// the type naming schema still applies
			{"T-CAT-004", devices, router + "/type"},
			{"T-CAT-007", devices, "/resources/1/related_types/0"},
			{"T-CAT-007", interfaces, router + "/related_types/0"}}},
		{"null module", Documented, func(t *testing.T, m fstest.MapFS) {
			m["resources/network/zz.json"] = &fstest.MapFile{Data: []byte("null")}
		}, []key{{"T-MOD-001", "resources/network/zz.json", ""}}},
		{"null log", Documented, func(t *testing.T, m fstest.MapFS) {
			m["log/log.json"].Data = []byte("null")
		}, []key{{"T-LOG-001", "log/log.json", ""}}},
		{"value fails naming", Draft, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, interfaces, func(d map[string]any) {
				obj(d, routerEx+"/properties")["ip_address"] = "TEST-RTR01"
			})
		}, []key{
			{"T-EXM-003", interfaces, routerEx + "/properties/ip_address"},
			{"T-NAM-003", interfaces, routerEx + "/properties/ip_address"}}},
		{"nested key spelling", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerEx+"/properties")["model"] =
					map[string]any{"Name": "TEST-RTR"}
				obj(d, routerPS+"/properties")["model"] =
					map[string]any{"type": "object"}
			})
		}, []key{{"T-NAM-003", devices, routerEx + "/properties/model/Name"}}},
		{"example fails core", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				delete(obj(d, routerEx), "provider")
			})
		}, []key{{"T-EXM-001", devices, routerEx}}},
		{"example type differs", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerEx)["type"] = "network.switch"
			})
		}, []key{{"T-EXM-002", devices, routerEx + "/type"}}},
		{"example fails profile", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerEx+"/properties")["model"] = 5
			})
		}, []key{{"T-EXM-003", devices, routerEx + "/properties/model"}}},
		{"property example fails definition", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, devices, func(d map[string]any) {
				obj(d, routerPS+"/properties/model")["examples"] = []any{5}
			})
		}, []key{{"T-EXM-004", devices, routerPS + "/properties/model/examples/0"}}},
		{"log section missing", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, "log/log.json", func(d map[string]any) {
				delete(d, "outcomes")
				delete(obj(d, "/events/run_started"), "message")
			})
		}, []key{{"T-LOG-001", "log/log.json", "/events/run_started/message"},
			{"T-LOG-001", "log/log.json", "/outcomes"}}},
		{"log field types", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, "log/log.json", func(d map[string]any) {
				obj(d, "/families")["run"] = "lifecycle"
				obj(d, "/reasons/auth")["category"] = ""
				obj(d, "/value_sets")["purpose"] = []any{}
				a := obj(d, "/attributes/targets")
				a["unit"] = 1
				a["prohibited_aliases"] = "target"
				delete(a, "schema")
				obj(d, "/attributes/purpose/schema")["registry"] = "metadata"
				obj(d, "/scope_attributes")["site"] = "scope.site"
				obj(d, "/record")["objects"] = []any{}
				ev := obj(d, "/events/run_started")
				ev["severity_rules"] = []any{map[string]any{"severity": "warn"}}
				ev["constraints"] = []any{"none"}
				obj(d, "/reserved_keys/prohibited")["user"] = 1
			})
		}, []key{
			{"T-LOG-001", "log/log.json", "/attributes/targets/prohibited_aliases"},
			{"T-LOG-001", "log/log.json", "/attributes/targets/schema"},
			{"T-LOG-001", "log/log.json", "/attributes/targets/unit"},
			{"T-LOG-001", "log/log.json", "/events/run_started/constraints/0"},
			{"T-LOG-001", "log/log.json", "/events/run_started/severity_rules/0"},
			{"T-LOG-001", "log/log.json", "/families/run"},
			{"T-LOG-001", "log/log.json", "/reasons/auth/category"},
			{"T-LOG-001", "log/log.json", "/record/objects"},
			{"T-LOG-001", "log/log.json", "/reserved_keys/prohibited/user"},
			{"T-LOG-001", "log/log.json", "/scope_attributes/site"},
			{"T-LOG-001", "log/log.json", "/value_sets/purpose"},
			{"T-LOG-002", "log/log.json", "/attributes/purpose/schema/registry"}}},
		{"log condition attributes", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, "log/log.json", func(d map[string]any) {
				ev := obj(d, "/events/run_started")
				ev["severity_rules"] = []any{map[string]any{"severity": "warn",
					"when": map[string]any{"anyOf": []any{
						map[string]any{"required": []any{"failed"}},
						map[string]any{"required": []any{"targets"}}}}}}
				ev["constraints"] = []any{
					map[string]any{"properties": map[string]any{
						"total": map[string]any{"type": "integer"}}},
					map[string]any{"if": map[string]any{"required": []any{"targets"}},
						"then": map[string]any{"properties": map[string]any{
							// members of the scope record object
							"scope": map[string]any{"required": []any{"host", "site"}},
							// an attribute value, not searched
							"targets": map[string]any{"required": []any{"x"}}}}}}
			})
		}, []key{
			{"T-LOG-002", "log/log.json", "/events/run_started/constraints/0/properties/total"},
			{"T-LOG-002", "log/log.json", "/events/run_started/constraints/1/then/properties/scope/required/1"},
			{"T-LOG-002", "log/log.json", "/events/run_started/severity_rules/0/when/anyOf/0/required/0"}}},
		{"log references", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, "log/log.json", func(d map[string]any) {
				ev := obj(d, "/events/run_started")
				ev["family"] = "session"
				ev["default_severity"] = "fatal"
				ev["required_attributes"] = []any{"count"}
				obj(d, "/events/run_started/severity_rules/0")["severity"] = "trace"
				obj(d, "/attributes/purpose/schema")["registry"] = "value_sets.stages"
				obj(d, "/attributes/severity")["allowed_severities"] = []any{"error"}
				obj(d, "/scope_attributes/host")["attribute"] = "scope.site"
				obj(d, "/record")["required"] = []any{"timestamp", "run_id"}
				obj(d, "/record/objects/generator")["required"] = []any{"generator.version"}
			})
		}, []key{
			{"T-LOG-002", "log/log.json", "/attributes/purpose/schema/registry"},
			{"T-LOG-002", "log/log.json", "/attributes/severity/allowed_severities/0"},
			{"T-LOG-002", "log/log.json", "/events/run_started/default_severity"},
			{"T-LOG-002", "log/log.json", "/events/run_started/family"},
			{"T-LOG-002", "log/log.json", "/events/run_started/required_attributes/0"},
			{"T-LOG-002", "log/log.json", "/events/run_started/severity_rules/0/severity"},
			{"T-LOG-002", "log/log.json", "/record/objects/generator/required/0"},
			{"T-LOG-002", "log/log.json", "/record/required/1"},
			{"T-LOG-002", "log/log.json", "/scope_attributes/host/attribute"}}},
		{"category repeats shared definition", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, netNaming, func(d map[string]any) {
				obj(d, "/$defs/network/properties")["manufacturer"] =
					map[string]any{"type": "string"}
			})
		}, []key{{"T-NAM-006", netNaming, "/$defs/network/properties/manufacturer"}}},
		{"category rewords shared definition", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, netNaming, func(d map[string]any) {
				obj(d, "/$defs/network/properties")["manufacturer"] =
					map[string]any{"type": "string", "description": "Vendor."}
			})
		}, []key{{"T-NAM-006", netNaming, "/$defs/network/properties/manufacturer"}}},
		{"category contradicts shared type", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, netNaming, func(d map[string]any) {
				obj(d, "/$defs/network/properties")["manufacturer"] =
					map[string]any{"type": "integer"}
			})
		}, []key{{"T-NAM-007", netNaming, "/$defs/network/properties/manufacturer"},
			{"T-NAM-003", devices, routerEx + "/properties/manufacturer"},
			{"T-NAM-003", devices, routerPS + "/properties/manufacturer/examples/0"},
			{"T-NAM-004", devices, routerPS + "/properties/manufacturer"}}},
		{"category overrides shared definition without its ref", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, netNaming, func(d map[string]any) {
				network := obj(d, "/$defs/network")
				delete(network, "$ref")
				obj(network, "/properties")["serial_number"] =
					map[string]any{"type": "integer"}
			})
		}, []key{{"T-NAM-006", netNaming, "/$defs/network/properties/serial_number"},
			{"T-NAM-003", devices, routerEx + "/properties/serial_number"},
			{"T-NAM-003", devices, routerPS + "/properties/serial_number/examples/0"},
			{"T-NAM-004", devices, routerPS + "/properties/serial_number"},
			{"T-NAM-003", devices, "/resources/1/osiris_example_resource/properties/serial_number"},
			{"T-NAM-003", devices, "/resources/1/properties_schema/properties/serial_number/examples/0"},
			{"T-NAM-004", devices, "/resources/1/properties_schema/properties/serial_number"}}},
		{"category repeats itself", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, netNaming, func(d map[string]any) {
				obj(d, "/properties")["routing_protocol"] =
					at(d, "/$defs/network/properties/routing_protocol")
			})
		}, []key{{"T-NAM-006", netNaming, "/$defs/network/properties/routing_protocol"}}},
		{"category contradicts its own unit", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, netNaming, func(d map[string]any) {
				obj(d, "/properties")["speed_mbps"] =
					map[string]any{"type": "number", "x_osiris_unit": "Gbps"}
			})
		}, []key{{"T-NAM-007", netNaming, "/$defs/network/properties/speed_mbps"},
			{"T-NAM-002", interfaces, routerPS + "/properties/speed_mbps"}}},
		{"proposal repeats documented definition", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, netNaming, func(d map[string]any) {
				obj(d, "/$defs/proposals/properties")["speed_mbps"] =
					at(d, "/$defs/network/properties/speed_mbps")
			})
		}, []key{{"T-NAM-006", netNaming, "/$defs/proposals/properties/speed_mbps"}}},
		{"shared proposal repeats shared definition", Documented, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, sharedNaming, func(d map[string]any) {
				obj(d, "/$defs/proposals/properties")["manufacturer"] =
					at(d, "/properties/manufacturer")
			})
		}, []key{{"T-NAM-006", sharedNaming, "/$defs/proposals/properties/manufacturer"}}},
		{"two categories repeat a definition", Documented, func(t *testing.T, m fstest.MapFS) {
			addCompute(t, m, map[string]any{"type": "array",
				"items": map[string]any{"type": "string"}})
		}, []key{{"T-NAM-006", netNaming, "/$defs/network/properties/routing_protocol"}}},
		{"two categories define a name differently", Documented, func(t *testing.T, m fstest.MapFS) {
			addCompute(t, m, map[string]any{"type": "string"})
		}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := validTree(t)
			tt.change(t, m)
			got := check(t, m, tt.mode)
			want := sortKeys(append([]key{}, tt.want...))
			if g := keys(got); !reflect.DeepEqual(g, want) {
				for _, f := range got {
					t.Logf("%s %s#%s %s %s", f.Code, f.File, f.Pointer,
						f.SchemaLocation, f.Message)
				}
				t.Fatalf("got %v\nwant %v", g, want)
			}
			for _, f := range got {
				if f.Severity == "" || f.Message == "" {
					t.Errorf("incomplete finding %+v", f)
				}
			}
		})
	}
}

func TestFindingDetails(t *testing.T) {
	m := validTree(t)
	edit(t, m, devices, func(d map[string]any) {
		obj(d, routerEx+"/properties")["model"] = 5
	})
	got := check(t, m, Documented)
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	f := got[0]
	if f.Severity != "error" || f.Schema != devices ||
		f.SchemaLocation != routerPS+"/properties/model/type" ||
		f.Message != "value must be of type string" {
		t.Fatalf("got %+v", f)
	}
	m = validTree(t)
	edit(t, m, interfaces, func(d map[string]any) {
		proposeArrays(d)
	})
	for _, f := range check(t, m, Documented) {
		if f.Code != "T-NAM-002" || f.Severity != "warning" {
			t.Fatalf("got %+v", f)
		}
	}
	m = validTree(t)
	edit(t, m, devices, func(d map[string]any) {
		delete(obj(d, routerEx), "provider")
	})
	if got := check(t, m, Documented); len(got) != 1 ||
		got[0].Schema != CoreSchema ||
		got[0].SchemaLocation != "/$defs/resource/required" {
		t.Fatalf("got %+v", got)
	}
}

func TestCheckErrors(t *testing.T) {
	c := newChecker(t)
	if _, err := c.Check(context.Background(), validTree(t),
		Options{Mode: Mode(7)}); err == nil {
		t.Error("unknown mode: expected error")
	}
	if _, err := c.Check(context.Background(), validTree(t),
		Options{Limits: schema.Limits{MaxSteps: 1}}); !errors.Is(err,
		schema.ErrBudgetExceeded) {
		t.Errorf("budget: got %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Check(ctx, validTree(t), Options{}); err == nil {
		t.Error("cancelled: expected error")
	}
}

func TestNewErrors(t *testing.T) {
	core, err := os.ReadFile("testdata/core.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	partial, err := registry.ParseAuthoring([]byte(`{"metadata":{"specification_version":"1.1.0"},` +
		`"codes":{"T-SRC-001":{"default_severity":"error","title":"t"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(partial, core); err == nil ||
		!strings.Contains(err.Error(), "not registered") {
		t.Errorf("partial registry: %v", err)
	}
	if _, err := New(embeddedRegistry(t), []byte(`{"$defs":{}}`)); err == nil {
		t.Error("core without #/$defs/resource: expected error")
	}
}

func TestDuplicateMembers(t *testing.T) {
	data := `{"a":1,"b":[{"x":1,"x":2},[{"y/~":0,"y/~":1}]],"a":{"":1,"":2}}`
	got := schema.DuplicateMembers([]byte(data))
	want := []string{"/b/0/x", "/b/1/0/y~1~0", "/a", "/a/"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// TestSources checks that Sources lists exactly the files a check
// reads: misplaced and non-JSON files are left out, as are directories
// named like modules and categories without modules.
func TestSources(t *testing.T) {
	fsys := fstest.MapFS{
		"naming/properties.json":                   {},
		"naming/resources.json":                    {},
		"naming/README.md":                         {},
		"naming/sub/extra.json":                    {},
		"resources/routers.json":                   {},
		"resources/network/devices.json":           {},
		"resources/network/README.md":              {},
		"resources/network/sub/nested.json":        {},
		"resources/network/dir.json/x":             {},
		"resources/empty/notes.txt":                {},
		"log/log.json":                             {},
		"log/other.json":                           {},
		"registry.json":                            {},
		"naming/resources.properties.network.json": {},
	}
	got, err := Sources(fsys)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"log/log.json",
		"naming/properties.json",
		"naming/resources.json",
		"naming/resources.properties.network.json",
		"resources/network/devices.json",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Sources = %q, want %q", got, want)
	}
}
