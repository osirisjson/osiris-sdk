// OSIRIS JSON SDK - tests for log record validation.
//
// Records are built from one valid target_collected record, changed one
// way per test, so each case shows which code a single mistake gets.
// They are checked against the log record schema and the L-* registry
// embedded in the SDK.

package logvalidation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"go.osirisjson.org/sdk/validation"
)

// collected is a valid record.
const collected = `{"timestamp":"2026-12-12T09:30:00.000Z","severity":"info",` +
	`"event":"target_collected","message":"target collected",` +
	`"log_contract_version":"1.1.0-draft.1",` +
	`"run_id":"01a26470-21c0-7d3e-9f1a-2c4b6d8e0f12",` +
	`"generator":{"name":"osirisjson-producer-example","version":"0.7.0"},` +
	`"scope":{"providers":["example"],"host":"192.0.2.10"},` +
	`"purpose":"documentation","discovered":130,"resources":128,` +
	`"connections":240,"groups":12,"outcome":"complete","elapsed":21524}`

func newValidator(t testing.TB) *Validator {
	t.Helper()
	v, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func validate(t *testing.T, v *Validator, log string) Report {
	t.Helper()
	rep, err := v.Validate(context.Background(), strings.NewReader(log), Options{})
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

// edit returns collected with old replaced by text; old must occur.
func edit(t *testing.T, pairs ...string) string {
	t.Helper()
	s := collected
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(s, pairs[i]) {
			t.Fatalf("record does not contain %q", pairs[i])
		}
		s = strings.Replace(s, pairs[i], pairs[i+1], 1)
	}
	return s
}

// event returns a record of the named event with the given extra
// members instead of the ones of target_collected.
func event(t *testing.T, name, message, severity, extra string) string {
	t.Helper()
	i := strings.Index(collected, `,"discovered"`)
	s := collected[:i] + extra + "}"
	return strings.NewReplacer(`"event":"target_collected"`, `"event":"`+name+`"`,
		`"message":"target collected"`, `"message":"`+message+`"`,
		`"severity":"info"`, `"severity":"`+severity+`"`).Replace(s)
}

// summary renders findings as "code pointer" entries.
func summary(fs []Finding) string {
	var out []string
	for _, f := range fs {
		out = append(out, strings.TrimSpace(f.Code+" "+f.Pointer))
	}
	return strings.Join(out, ", ")
}

func TestRecordRules(t *testing.T) {
	v := newValidator(t)
	written := func(extra string) string {
		return event(t, "document_written", "OSIRIS JSON document written", "info",
			`,"bytes":1,"resources":1,"connections":0,"groups":0`+extra)
	}
	tests := []struct{ name, record, want string }{
		{"valid", collected, ""},
		{"valid file destination", written(`,"destination":"file","path":"a.json"`), ""},

		{"array", `[]`, "L-REC-001"},
		{"null", `null`, "L-REC-001"},
		{"scalar", `1`, "L-REC-001"},

		{"other version", edit(t, "1.1.0-draft.1", "1.0.0", `"purpose"`, `"foo":1,"purpose"`),
			"L-REC-002 /log_contract_version"},
		{"other prerelease", edit(t, "1.1.0-draft.1", "1.1.0-draft.2"), "L-REC-002 /log_contract_version"},
		{"malformed version", edit(t, "1.1.0-draft.1", "v1"), "L-REC-005 /log_contract_version"},
		{"short version", edit(t, "1.1.0-draft.1", "1.1"), "L-REC-005 /log_contract_version"},
		{"leading zero", edit(t, "1.1.0-draft.1", "1.01.0"), "L-REC-005 /log_contract_version"},
		{"numeric version", edit(t, `"1.1.0-draft.1"`, "1"), "L-REC-005 /log_contract_version"},
		{"no version", edit(t, `"log_contract_version":"1.1.0-draft.1",`, ""), "L-REC-003"},

		{"empty object", `{}`, strings.Repeat("L-REC-003, ", 8) + "L-REC-003"},
		{"no purpose", edit(t, `"purpose":"documentation",`, ""), "L-REC-003"},
		{"no event", edit(t, `"event":"target_collected",`, ""), "L-REC-003"},
		{"no generator name", edit(t, `"name":"osirisjson-producer-example",`, ""), "L-REC-003 /generator"},
		{"no providers", edit(t, `"providers":["example"],`, ""), "L-REC-003 /scope"},

		{"unknown attribute", edit(t, `"purpose"`, `"foo":1,"purpose"`), "L-REC-004 /foo"},
		{"unknown attribute name escaped", edit(t, `"purpose"`, `"a/b~c":1,"purpose"`), "L-REC-004 /a~1b~0c"},
		{"empty attribute name", edit(t, `"purpose"`, `"":1,"purpose"`), "L-REC-004 /"},
		{"alias", edit(t, `"purpose"`, `"provider":"x","purpose"`), "L-REC-004 /provider"},
		{"unknown scope attribute", edit(t, `"host"`, `"vrf"`), "L-REC-004 /scope/vrf"},
		{"unknown generator attribute", edit(t, `"name"`, `"url":"x","name"`), "L-REC-004 /generator/url"},
		{"two unknown attributes", edit(t, `"purpose"`, `"b":1,"a":1,"purpose"`), "L-REC-004 /a, L-REC-004 /b"},

		{"wrong type", edit(t, "130", `"x"`), "L-REC-005 /discovered"},
		{"below minimum", edit(t, "130", "-1"), "L-REC-005 /discovered"},
		{"nanosecond timestamp", edit(t, "00.000Z", "00.000000000Z"), "L-REC-005 /timestamp"},
		{"calendar", edit(t, "2026-12-12", "2026-02-30"), "L-REC-005 /timestamp"},
		{"UUIDv4", edit(t, "-7d3e-", "-4d3e-"), "L-REC-005 /run_id"},
		{"scope not an object", edit(t, `{"providers":["example"],"host":"192.0.2.10"}`, `"x"`), "L-REC-005 /scope"},
		{"event not a string", edit(t, `"event":"target_collected"`, `"event":1`), "L-REC-005 /event"},

		{"unknown event", edit(t, `"event":"target_collected"`, `"event":"done"`), "L-EVT-001 /event"},
		{"required by event", edit(t, `"discovered":130,`, ""), "L-EVT-002"},
		{"two required by event", edit(t, `"discovered":130,"resources":128,`, ""), "L-EVT-002, L-EVT-002"},
		{"attribute of another event", edit(t, `"purpose"`, `"bytes":1,"purpose"`), "L-EVT-003 /bytes"},
		{"message", edit(t, `"message":"target collected"`, `"message":"done"`), "L-EVT-004 /message"},
		{"message not a string", edit(t, `"message":"target collected"`, `"message":1`), "L-EVT-004 /message"},
		{"severity", edit(t, `"info"`, `"error"`), "L-EVT-005 /severity"},
		{"severity rule", edit(t, `"complete"`, `"partial"`), "L-EVT-005 /severity"},
		{"unregistered severity", edit(t, `"info"`, `"INFO"`), "L-EVT-005 /severity"},
		{"severity of an attribute", edit(t, `"host":"192.0.2.10"`, `"tenant":"t"`), "L-EVT-005 /severity"},
		{"run scope in target event", edit(t, `"host":"192.0.2.10"`, `"sites":["a"]`), "L-EVT-006 /scope/sites"},
		{"mixed scope", strings.Replace(event(t, "config_warning", "configuration warning", "warn",
			`,"option":"x"`), `"host":`, `"sites":["a"],"host":`, 1), "L-EVT-006 /scope"},
		{"attribute enum of event", edit(t, `"complete"`, `"failed"`), "L-EVT-007 /outcome"},
		{"no path for file", written(`,"destination":"file"`), "L-EVT-007"},
		{"path for stdout", written(`,"destination":"stdout","path":"a.json"`), "L-EVT-007"},
		{"alternatives", event(t, "secret_redacted", "secret redacted", "warn", `,"rule":"r"`), "L-EVT-007"},

		{"unknown attribute with other problems", edit(t, `"purpose"`, `"foo":1,"purpose"`, "130", `"x"`,
			`"info"`, `"error"`), "L-REC-005 /discovered, L-REC-004 /foo, L-EVT-005 /severity"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := validate(t, v, tt.record+"\n")
			if got := summary(rep.Findings); got != tt.want {
				t.Fatalf("got  %s\nwant %s\n%+v", got, tt.want, rep.Findings)
			}
			if rep.Conforms != (tt.want == "") || rep.Records != 1 || rep.Lines != 1 {
				t.Errorf("unexpected report %+v", rep)
			}
		})
	}
}

func TestLineRules(t *testing.T) {
	v := newValidator(t)
	ok := collected + "\n"
	tests := []struct {
		name, log string
		want      string
		records   int
	}{
		{"empty", "", "", 0},
		{"one", ok, "", 1},
		{"two", ok + ok, "", 2},
		{"CRLF", collected + "\r\n", "", 1},
		{"blank between", ok + "\n" + ok, "2:1 L-LIN-002", 2},
		{"whitespace", ok + " \t\r\n", "2:1 L-LIN-002", 1},
		{"blank first", "\n" + ok, "1:1 L-LIN-002", 1},
		{"whitespace without newline", ok + "  ", "2:1 L-LIN-002", 1},
		{"no final newline", ok + collected, fmt.Sprintf("2:%d L-LIN-003", len(collected)+1), 2},
		{"cut off", ok + `{"event":"run_f`, "2:1 L-LIN-001", 2},
		{"text", "collecting...\n" + ok, "1:2 L-LIN-001", 2},
		{"two values", "{} {}\n", "1:5 L-LIN-001", 1},
		{"byte order mark", "\xef\xbb\xbf" + ok, "1:1 L-LIN-001", 1},
		{"invalid UTF-8", "\"a\xff\"\n", "1:3 L-LIN-001", 1},
		{"pretty printed", "{\n}\n", "1:1 L-LIN-001, 2:2 L-LIN-001", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep := validate(t, v, tt.log)
			var got []string
			for _, f := range rep.Findings {
				got = append(got, fmt.Sprintf("%d:%d %s", f.Line, f.Column, f.Code))
			}
			if s := strings.Join(got, ", "); s != tt.want || rep.Records != tt.records {
				t.Errorf("got %q with %d records, want %q with %d",
					s, rep.Records, tt.want, tt.records)
			}
			sum := sha256.Sum256([]byte(tt.log))
			if rep.InputSHA256 != hex.EncodeToString(sum[:]) {
				t.Error("digest does not cover the input")
			}
		})
	}
}

func TestDuplicateMembers(t *testing.T) {
	v := newValidator(t)
	rep := validate(t, v, edit(t, `"host":`, `"host":"192.0.2.9","host":`,
		`"severity":"info"`, `"severity":"info","severity":"info"`)+"\n")
	if got, want := summary(rep.Findings), "L-LIN-004 /severity, L-LIN-004 /scope/host"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// TestFindingDetails checks the fields callers show or filter on.
func TestFindingDetails(t *testing.T) {
	v := newValidator(t)
	tests := []struct {
		record string
		want   Finding
	}{
		{edit(t, `"message":"target collected"`, `"message":"done"`), Finding{
			Code: "L-EVT-004", Pointer: "/message", Event: "target_collected", Keyword: "const",
			SchemaPointer: "/$defs/event.target_collected/properties/message/const",
			Message:       `value must be "target collected"`}},
		{edit(t, `"discovered":130,`, ""), Finding{
			Code: "L-EVT-002", Event: "target_collected", Keyword: "required",
			SchemaPointer: "/$defs/event.target_collected/required",
			Message:       `event target_collected requires attribute "discovered"`}},
		{edit(t, `"event":"target_collected"`, `"event":"done"`), Finding{
			Code: "L-EVT-001", Pointer: "/event", Keyword: "enum",
			SchemaPointer: "/properties/event/enum", Message: "event name is not registered"}},
		{edit(t, "1.1.0-draft.1", "2.0.0"), Finding{
			Code: "L-REC-002", Pointer: "/log_contract_version",
			Message: "only version 1.1.0-draft.1 is supported; the record was not checked further"}},
	}
	for _, tt := range tests {
		rep := validate(t, v, collected+"\n"+tt.record+"\n")
		if len(rep.Findings) != 1 {
			t.Fatalf("findings %+v", rep.Findings)
		}
		tt.want.Severity, tt.want.Line = validation.SeverityError, 2
		tt.want.Column = rep.Findings[0].Column
		if rep.Findings[0] != tt.want {
			t.Errorf("got  %+v\nwant %+v", rep.Findings[0], tt.want)
		}
		if p := tt.want.Pointer; p != "" {
			key := `"` + p[1:] + `":`
			if want := strings.Index(tt.record, key) + len(key) + 1; tt.want.Column != want {
				t.Errorf("%s: column %d, want %d", p, tt.want.Column, want)
			}
		}
	}
}

// TestMessagesHoldNoValues checks that findings never quote the log.
func TestMessagesHoldNoValues(t *testing.T) {
	v := newValidator(t)
	const secret = "s3cr3t-value"
	var doc map[string]any
	if err := json.Unmarshal([]byte(collected), &doc); err != nil {
		t.Fatal(err)
	}
	for name := range doc {
		doc[name] = secret
		line, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range validate(t, v, string(line)+"\n"+secret+"\n").Findings {
			if strings.Contains(fmt.Sprintf("%+v", f), secret) {
				t.Errorf("%s: finding quotes the log: %+v", name, f)
			}
		}
	}
}

func TestLimits(t *testing.T) {
	v := newValidator(t)
	bad := edit(t, `"purpose"`, `"foo":1,"purpose"`, `"message":"target collected"`, `"message":"x"`) + "\n"
	log := strings.Repeat(bad, 100)
	rep, err := v.Validate(context.Background(), strings.NewReader(log),
		Options{Limits: Limits{MaxPerCode: 3, MaxFindings: 5}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Findings) != 5 || rep.Counts.Errors != 200 || !rep.Truncated || rep.Conforms {
		t.Errorf("listed %d of %+v, truncated %v", len(rep.Findings), rep.Counts, rep.Truncated)
	}
	if rep = validate(t, v, log); len(rep.Findings) != 2*DefaultMaxPerCode || !rep.Truncated {
		t.Errorf("default limits list %d findings", len(rep.Findings))
	}
	if _, err := v.Validate(context.Background(), strings.NewReader(""),
		Options{Limits: Limits{MaxPerCode: -1}}); err == nil {
		t.Error("negative limit accepted")
	}
}

func TestNoVerdict(t *testing.T) {
	v := newValidator(t)
	ctx := context.Background()
	exact := Options{Limits: Limits{MaxLineBytes: len(collected)}}
	if rep, err := v.Validate(ctx, strings.NewReader(collected+"\n"), exact); err != nil || !rep.Conforms {
		t.Errorf("line at the limit: %v %+v", err, rep)
	}
	_, err := v.Validate(ctx, strings.NewReader(collected+" \n"), exact)
	if !errors.Is(err, ErrLineTooLong) || !strings.Contains(err.Error(), "line 1") {
		t.Errorf("long line: %v", err)
	}
	broken := errors.New("broken")
	r := io.MultiReader(strings.NewReader(collected+"\n"), iotest.ErrReader(broken))
	if _, err := v.Validate(ctx, r, Options{}); !errors.Is(err, broken) {
		t.Errorf("read error: %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := v.Validate(canceled, strings.NewReader(collected), Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
}

// TestSmallReads checks that lines longer than the read buffer and
// one-byte reads give the same result.
func TestSmallReads(t *testing.T) {
	v := newValidator(t)
	long := edit(t, `"host":"192.0.2.10"`, `"host":"`+strings.Repeat("a", 10000)+`"`)
	log := long + "\n" + edit(t, "130", `"x"`) + "\n"
	want := validate(t, v, log)
	got, err := v.Validate(context.Background(), iotest.OneByteReader(strings.NewReader(log)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", want) || summary(got.Findings) != "L-REC-005 /discovered" {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestCodes(t *testing.T) {
	v := newValidator(t)
	var codes []string
	for _, c := range v.Codes() {
		codes = append(codes, c.Code)
		if got, ok := v.LookupCode(c.Code); !ok || got.Title == "" || got.Description == "" {
			t.Errorf("%s: %+v", c.Code, got)
		}
	}
	if !slices.Equal(codes, emittedCodes) {
		t.Errorf("registry %v\nemitted  %v", codes, emittedCodes)
	}
	if _, ok := v.LookupCode("V-DOC-001"); ok {
		t.Error("V-DOC-001 found")
	}
}

// ExampleValidator_Validate checks a log held in memory.
func ExampleValidator_Validate() {
	v, err := New()
	if err != nil {
		panic(err)
	}
	log := strings.NewReader(`{"log_contract_version":"1.0.0"}` + "\n")
	rep, err := v.Validate(context.Background(), log, Options{})
	if err != nil {
		panic(err)
	}
	for _, f := range rep.Findings {
		fmt.Printf("line %d: %s %s\n", f.Line, f.Code, f.Pointer)
	}
	// Output: line 1: L-REC-002 /log_contract_version
}
