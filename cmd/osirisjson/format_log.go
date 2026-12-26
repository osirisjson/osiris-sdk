// OSIRIS JSON SDK - osirisjson log validate text and json output.
//
// Text output follows the layout of validate. Each log starts with a
// header line naming the file, the outcome and the number of records,
// followed by a note naming the log contract and its findings:
//
//	run.jsonl: invalid, 1 error, 42 records
//	  note: log contract 1.1.0-draft.1 (draft)
//	  error L-EVT-004 Message differs from the registered event message
//	    run.jsonl:7:92 /message in target_collected: value must be ...
//
// With --verbose each finding also shows the lines of the log around
// it. A trailing "Rules" section prints the description of every code
// shown, once per code. When several logs are validated a summary line
// closes the output. A log that could not be validated is reported on
// standard error only.
//
// The json output is one envelope per log, printed like the envelopes
// of validate: indented for a single log, one per line for several.
// Members are added, never removed or redefined, within one
// envelopeVersion.

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"go.osirisjson.org/sdk/logvalidation"
	"go.osirisjson.org/sdk/validation"
)

// logEnvelopeVersion identifies the shape of the log validate json
// envelope.
const logEnvelopeVersion = "1.0"

type logEnvelope struct {
	EnvelopeVersion  string              `json:"envelopeVersion"`
	Command          string              `json:"command"`
	File             string              `json:"file"`
	Status           string              `json:"status"`
	Valid            bool                `json:"valid"`
	Lines            int                 `json:"lines"`
	Records          int                 `json:"records"`
	Counts           jsonCounts          `json:"counts"`
	Truncated        bool                `json:"truncated"`
	Findings         *[]jsonLogFinding   `json:"findings,omitempty"`
	Codes            map[string]jsonCode `json:"codes,omitempty"`
	Report           *jsonLogReport      `json:"report,omitempty"`
	OperationalError *opError            `json:"operationalError,omitempty"`
}

type jsonLogFinding struct {
	Code          string              `json:"code"`
	Title         string              `json:"title"`
	Severity      validation.Severity `json:"severity"`
	Line          int                 `json:"line"`
	Column        int                 `json:"column"`
	Pointer       string              `json:"pointer"`
	Event         string              `json:"event,omitempty"`
	Message       string              `json:"message"`
	Keyword       string              `json:"keyword,omitempty"`
	SchemaPointer string              `json:"schemaPointer,omitempty"`
}

// jsonLogReport records what produced the verdict.
type jsonLogReport struct {
	ContractVersion    string       `json:"contractVersion"`
	EngineVersion      string       `json:"engineVersion"`
	InputSHA256        string       `json:"inputSha256"`
	LogContractVersion string       `json:"logContractVersion"`
	Schema             jsonArtifact `json:"schema"`
	Registry           jsonArtifact `json:"registry"`
}

func writeLogText(stdout, stderr io.Writer, v *logvalidation.Validator, f textFormat, results []logResult) error {
	var b strings.Builder
	seen := make(map[string]bool)
	counted := make(map[string]int) // logs per status
	for _, r := range results {
		name := r.file
		if name == "-" {
			name = "<stdin>"
		}
		counted[r.status()]++
		if r.opErr != nil {
			printf(stderr, "%s: not validated: %s\n", name, r.opErr.Message)
			continue
		}
		f.writeLog(&b, v, name, r)
		for _, fd := range r.report.Findings {
			seen[fd.Code] = true
		}
	}
	if len(seen) > 0 {
		b.WriteString("\nRules\n")
	}
	for _, c := range slices.Sorted(maps.Keys(seen)) {
		info, _ := v.LookupCode(c)
		fmt.Fprintf(&b, "  %s %s\n    %s\n", c, info.Title, info.Description)
	}
	if len(results) > 1 {
		fmt.Fprintf(&b, "\n%d logs: %d valid, %d invalid, %d not validated\n",
			len(results), counted[statusSuccess], counted[statusInvalid],
			counted[statusOperational])
	}
	_, err := io.WriteString(stdout, b.String())
	return err
}

// writeLog writes the header, notes and findings of one validated log.
func (f textFormat) writeLog(b *strings.Builder, v *logvalidation.Validator, name string, r logResult) {
	rep := r.report
	outcome := f.badge(badgeGreen, "valid")
	if !rep.Conforms {
		outcome = f.badge(badgeRed, "invalid")
	}
	records := "records"
	if rep.Records == 1 {
		records = "record"
	}
	fmt.Fprintf(b, "%s: %s%s, %d %s\n", name, outcome,
		countSuffix(rep.Counts), rep.Records, records)
	fmt.Fprintf(b, "  note: log contract %s (%s)\n",
		rep.LogContractVersion, rep.Schema.Status)
	if rep.Truncated {
		c := rep.Counts
		fmt.Fprintf(b, "  note: %d of %d findings listed, at most %d per code\n",
			len(rep.Findings), c.Errors+c.Warnings+c.Infos,
			logvalidation.DefaultMaxPerCode)
	}
	var lines []string
	if f.verbose {
		lines = splitLines(r.data)
	}
	for _, fd := range rep.Findings {
		info, _ := v.LookupCode(fd.Code)
		fmt.Fprintf(b, "  %s %s %s\n", f.severity(fd.Severity), fd.Code, info.Title)
		fmt.Fprintf(b, "    %s:%d:%d", name, fd.Line, fd.Column)
		if fd.Pointer != "" {
			fmt.Fprintf(b, " %s", fd.Pointer)
		}
		if fd.Event != "" {
			fmt.Fprintf(b, " in %s", fd.Event)
		}
		fmt.Fprintf(b, ": %s\n", fd.Message)
		if f.verbose {
			writeLines(b, lines, fd.Line, fd.Column)
		}
	}
}

func writeLogJSON(w io.Writer, v *logvalidation.Validator, results []logResult) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if len(results) == 1 {
		enc.SetIndent("", "  ")
	}
	for _, r := range results {
		if err := enc.Encode(buildLogEnvelope(v, r)); err != nil {
			return err
		}
	}
	return nil
}

func buildLogEnvelope(v *logvalidation.Validator, r logResult) logEnvelope {
	env := logEnvelope{EnvelopeVersion: logEnvelopeVersion,
		Command: "log validate", File: r.file, Status: r.status()}
	if r.opErr != nil {
		env.OperationalError = r.opErr
		return env
	}
	rep := r.report
	env.Valid = rep.Conforms
	env.Lines, env.Records = rep.Lines, rep.Records
	env.Counts = jsonCounts{rep.Counts.Errors, rep.Counts.Warnings, rep.Counts.Infos}
	env.Truncated = rep.Truncated
	env.Report = &jsonLogReport{
		ContractVersion:    rep.ContractVersion,
		EngineVersion:      rep.EngineVersion,
		InputSHA256:        rep.InputSHA256,
		LogContractVersion: rep.LogContractVersion,
		Schema:             jsonArtifact(rep.Schema),
		Registry:           jsonArtifact(rep.Registry),
	}
	findings := make([]jsonLogFinding, 0, len(rep.Findings))
	for _, f := range rep.Findings {
		info, _ := v.LookupCode(f.Code)
		findings = append(findings, jsonLogFinding{Code: f.Code,
			Title: info.Title, Severity: f.Severity, Line: f.Line,
			Column: f.Column, Pointer: f.Pointer, Event: f.Event,
			Message: f.Message, Keyword: f.Keyword,
			SchemaPointer: f.SchemaPointer})
		if env.Codes == nil {
			env.Codes = make(map[string]jsonCode)
		}
		env.Codes[f.Code] = jsonCode{Description: info.Description}
	}
	env.Findings = &findings
	return env
}
