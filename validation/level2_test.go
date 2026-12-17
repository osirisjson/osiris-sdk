// OSIRIS JSON SDK - tests for Level 2 semantic validation: id
// uniqueness, references, group hierarchy cycles and custom types.

package validation

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func res(id string) string {
	return `{"id":"` + id + `","type":"network.switch","provider":{"name":"cisco"}}`
}

func resTyped(id, typ string) string {
	return `{"id":"` + id + `","type":"` + typ + `","provider":{"name":"cisco"}}`
}

func conn(id, src, dst string) string {
	return `{"id":"` + id + `","type":"network.link","source":"` + src +
		`","target":"` + dst + `"}`
}

// grp builds a group; members and children are JSON array texts or
// empty to omit them.
func grp(id, members, children string) string {
	s := `{"id":"` + id + `","type":"logical.site"`
	if members != "" {
		s += `,"members":` + members
	}
	if children != "" {
		s += `,"children":` + children
	}
	return s + `}`
}

// topo builds a document from resource, connection and group JSON
// object texts.
func topo(resources, connections, groups []string) string {
	t := `{"resources":[` + strings.Join(resources, ",") + `]`
	if connections != nil {
		t += `,"connections":[` + strings.Join(connections, ",") + `]`
	}
	if groups != nil {
		t += `,"groups":[` + strings.Join(groups, ",") + `]`
	}
	return withTopology("1.0.0", t+`}`)
}

func TestLevel2Rules(t *testing.T) {
	e := newEngine(t)
	tests := []struct {
		name     string
		doc      string
		want     []string
		pointers []string
	}{
		{"valid document",
			topo([]string{res("r1"), res("r2")},
				[]string{conn("c1", "r1", "r2")},
				[]string{grp("g1", `["r1","r2"]`, "")}),
			nil, nil},
		{"duplicate resource ids",
			topo([]string{res("r1"), res("r1"), res("r1")}, nil, nil),
			[]string{"V-ID-001", "V-ID-001"},
			[]string{"/topology/resources/1/id", "/topology/resources/2/id"}},
		{"duplicate connection ids",
			topo([]string{res("r1")},
				[]string{conn("c1", "r1", "r1"), conn("c1", "r1", "r1")}, nil),
			[]string{"V-ID-002"}, []string{"/topology/connections/1/id"}},
		{"duplicate group ids",
			topo([]string{res("r1")}, nil,
				[]string{grp("g1", "", ""), grp("g1", "", "")}),
			[]string{"V-ID-003"}, []string{"/topology/groups/1/id"}},
		{"same id across scopes is valid",
			topo([]string{res("x")}, []string{conn("x", "x", "x")},
				[]string{grp("x", `["x"]`, "")}),
			nil, nil},
		{"dangling source and target",
			topo([]string{res("r1")},
				[]string{conn("c1", "nope", "r1"), conn("c2", "r1", "nope"),
					conn("c3", "nope", "nope")}, nil),
			[]string{"V-REF-001", "V-REF-002", "V-REF-001", "V-REF-002"},
			[]string{"/topology/connections/0/source",
				"/topology/connections/1/target",
				"/topology/connections/2/source",
				"/topology/connections/2/target"}},
		{"endpoint naming a group is dangling",
			topo([]string{res("r1")}, []string{conn("c1", "r1", "g1")},
				[]string{grp("g1", "", "")}),
			[]string{"V-REF-002"}, []string{"/topology/connections/0/target"}},
		{"dangling member",
			topo([]string{res("r1")}, nil,
				[]string{grp("g1", `["r1","nope"]`, "")}),
			[]string{"V-REF-003"}, []string{"/topology/groups/0/members/1"}},
		{"dangling child",
			topo([]string{res("r1")}, nil,
				[]string{grp("g1", "", `["nope"]`)}),
			[]string{"V-REF-004"}, []string{"/topology/groups/0/children/0"}},
		{"self reference reported once",
			topo([]string{res("r1")}, nil,
				[]string{grp("g1", "", `["g1"]`)}),
			[]string{"V-REF-005"}, []string{"/topology/groups/0/children"}},
		{"two group cycle",
			topo([]string{res("r1")}, nil,
				[]string{grp("a", "", `["b"]`), grp("b", "", `["a"]`)}),
			[]string{"V-REF-005"}, []string{"/topology/groups/0/children"}},
		{"three group cycle below a root",
			topo([]string{res("r1")}, nil,
				[]string{grp("root", "", `["a"]`), grp("a", "", `["b"]`),
					grp("b", "", `["c"]`), grp("c", "", `["a"]`)}),
			[]string{"V-REF-005"}, []string{"/topology/groups/1/children"}},
		{"shared child is not a cycle",
			topo([]string{res("r1")}, nil,
				[]string{grp("a", "", `["b","c"]`), grp("b", "", `["d"]`),
					grp("c", "", `["d"]`), grp("d", "", "")}),
			nil, nil},
		{"custom types need three segments",
			topo([]string{resTyped("r1", "osiris.acme"),
				resTyped("r2", "osiris.acme.widget")},
				[]string{`{"id":"c1","type":"osiris.link","source":"r1","target":"r2"}`},
				[]string{`{"id":"g1","type":"osiris.site"}`}),
			[]string{"V-TYPE-007", "V-TYPE-007", "V-TYPE-007"},
			[]string{"/topology/resources/0/type",
				"/topology/connections/0/type", "/topology/groups/0/type"}},
		{"rules report in rule order",
			topo([]string{resTyped("r1", "osiris.x"), res("r1")},
				[]string{conn("c1", "r1", "nope")},
				[]string{grp("g1", `["nope"]`, `["g1"]`)}),
			[]string{"V-ID-001", "V-REF-002", "V-REF-005", "V-REF-003",
				"V-TYPE-007"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep, codes := diagCodes(t, e, tt.doc, Options{})
			checkLevel2Report(t, rep, codes, tt.want, tt.pointers)
		})
	}
}

// checkLevel2Report compares the codes and leading pointers of a
// report that ran Levels 1 and 2 with the expectation. Every
// diagnostic must be a Level 2 error.
func checkLevel2Report(t *testing.T, rep Report, codes, want, pointers []string) {
	t.Helper()
	if !reflect.DeepEqual(codes, want) && len(codes)+len(want) > 0 {
		t.Fatalf("codes = %v, want %v", codes, want)
	}
	for i, p := range pointers {
		if rep.Diagnostics[i].Pointer != p {
			t.Errorf("diagnostic %d pointer = %q, want %q",
				i, rep.Diagnostics[i].Pointer, p)
		}
	}
	for _, d := range rep.Diagnostics {
		if d.Level != 2 || d.Severity != SeverityError {
			t.Errorf("%s: level %d severity %s", d.Code, d.Level, d.Severity)
		}
	}
	ok := len(want) == 0
	if !rep.Complete || rep.Conforms != ok ||
		!reflect.DeepEqual(rep.LevelsRun, []int{1, 2}) {
		t.Errorf("complete=%v conforms=%v levels=%v",
			rep.Complete, rep.Conforms, rep.LevelsRun)
	}
}

func TestDuplicateRelatesToFirstOccurrence(t *testing.T) {
	rep, _ := diagCodes(t, newEngine(t),
		topo([]string{res("r1"), res("r2"), res("r1")}, nil, nil), Options{})
	want := []Related{{Pointer: "/topology/resources/0/id",
		Message: "first occurrence"}}
	if len(rep.Diagnostics) != 1 ||
		!reflect.DeepEqual(rep.Diagnostics[0].Related, want) {
		t.Fatalf("diagnostics = %+v", rep.Diagnostics)
	}
}

func TestCycleRelatedPath(t *testing.T) {
	rep, _ := diagCodes(t, newEngine(t),
		topo([]string{res("r1")}, nil, []string{
			grp("standalone", "", ""), grp("a", "", `["b"]`),
			grp("b", "", `["c"]`), grp("c", "", `["a"]`)}), Options{})
	if len(rep.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %+v", rep.Diagnostics)
	}
	var got []string
	for _, r := range rep.Diagnostics[0].Related {
		got = append(got, r.Pointer)
	}
	want := []string{"/topology/groups/1/id", "/topology/groups/2/id",
		"/topology/groups/3/id"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("related = %v, want %v", got, want)
	}
}

// TestDeepHierarchy checks that the iterative search handles a long
// chain of groups and finds the cycle that closes it.
func TestDeepHierarchy(t *testing.T) {
	const n = 5000
	groups := make([]string, n)
	for i := range groups {
		next := fmt.Sprintf(`["g%d"]`, i+1)
		if i == n-1 {
			next = `["g0"]`
		}
		groups[i] = grp(fmt.Sprintf("g%d", i), "", next)
	}
	rep, codes := diagCodes(t, newEngine(t),
		topo([]string{res("r1")}, nil, groups), Options{})
	if !reflect.DeepEqual(codes, []string{"V-REF-005"}) ||
		len(rep.Diagnostics[0].Related) != n {
		t.Fatalf("codes = %v", codes)
	}
}

func TestLevel2SkippedWhenNotRequired(t *testing.T) {
	e := newEngine(t)
	dup := topo([]string{res("r1"), res("r1")}, nil, nil)
	rep, codes := diagCodes(t, e, dup, Options{Profile: ProfileBasic})
	if len(codes) != 0 || !rep.Conforms ||
		!reflect.DeepEqual(rep.LevelsRun, []int{1}) {
		t.Errorf("basic: codes=%v report=%+v", codes, rep)
	}

	// A Level 1 error stops validation before Level 2.
	bad := withTopology("1.0.0", `{"resources":[`+res("r1")+`,`+res("r1")+
		`,{"id":"r2"}]}`)
	rep, codes = diagCodes(t, e, bad, Options{})
	if !reflect.DeepEqual(codes, []string{"V-RES-001", "V-RES-001"}) ||
		!reflect.DeepEqual(rep.LevelsRun, []int{1}) || !rep.Complete {
		t.Errorf("level 1 failure: codes=%v report=%+v", codes, rep)
	}
}

func TestLevel2Strict(t *testing.T) {
	rep, codes := diagCodes(t, newEngine(t),
		topo([]string{res("r1"), res("r1")}, nil, nil),
		Options{Profile: ProfileStrict})
	if !reflect.DeepEqual(codes, []string{"V-ID-001"}) || !rep.Complete ||
		rep.Conforms || !reflect.DeepEqual(rep.LevelsRun, []int{1, 2}) ||
		!reflect.DeepEqual(rep.LevelsUnavailable, []int{3}) {
		t.Errorf("codes=%v complete=%v conforms=%v",
			codes, rep.Complete, rep.Conforms)
	}
}

func TestLevel2Cancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := newEngine(t).Validate(ctx, []byte(validDoc), Options{})
	if err == nil {
		t.Fatal("cancelled validation returned a report")
	}
}

func TestLevel2MessagesDoNotLeakValues(t *testing.T) {
	const secret = "TST-SECRET-01"
	doc := topo([]string{res(secret), res(secret), resTyped("r2", "osiris.tst")},
		[]string{conn(secret, secret, "missing-"+secret)},
		[]string{grp(secret, `["missing-`+secret+`"]`, `["`+secret+`","x`+secret+`"]`),
			grp("a", "", `["b"]`), grp("b", "", `["a"]`)})
	rep, codes := diagCodes(t, newEngine(t), doc, Options{})
	if len(codes) < 6 {
		t.Fatalf("codes = %v", codes)
	}
	for _, d := range rep.Diagnostics {
		text := d.Message
		for _, r := range d.Related {
			text += r.Message
		}
		if strings.Contains(text, "TST") || strings.Contains(text, "tst") {
			t.Errorf("%s message quotes a document value: %q", d.Code, text)
		}
	}
}
