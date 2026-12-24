// OSIRIS JSON SDK - osirisjson taxonomy check text and json output.
//
// Text output starts with a header line naming the checked paths, the
// outcome and the mode, then a note naming the core schema read from
// disk, then each finding in check order. A finding shows its code,
// title, file and JSON Pointer, its message and, for a schema
// evaluation, the schema and the location of the failing keyword:
//
//	taxonomy/v1.1/resources/network: failed, 1 error (mode documented)
//	  note: core schema taxonomy/v1.1/../../schema/v1.1/osiris.schema.json (sha256 ...)
//	  error T-NAM-001 Property has no naming definition
//	    taxonomy/v1.1/resources/network/devices.json#/resources/0/...: message
//	    schema: taxonomy/v1.1/naming/resources.properties.network.json#/properties
//
// With --verbose each finding also shows its 1-based line and byte
// column and the source lines around it. A trailing "Rules" section
// prints the description of every code shown, once per code: what the
// rule requires and how to fix a finding. An operational error is
// reported on standard error only, as one "osirisjson: not checked:"
// line.
//
// The json output is one indented object. File paths are display
// paths, the root joined with the root-relative source path, so they
// can be opened from the working directory. Members are added, never
// removed or redefined, within one envelopeVersion.

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"go.osirisjson.org/sdk/internal/location"
	"go.osirisjson.org/sdk/internal/registry"
	"go.osirisjson.org/sdk/internal/taxonomy"
	"go.osirisjson.org/sdk/validation"
)

// taxonomyEnvelopeVersion identifies the shape of the taxonomy check
// json envelope.
const taxonomyEnvelopeVersion = "1.0"

type taxonomyEnvelope struct {
	EnvelopeVersion  string              `json:"envelopeVersion"`
	Command          string              `json:"command"`
	Root             string              `json:"root,omitempty"`
	Paths            []string            `json:"paths"`
	Mode             string              `json:"mode"`
	Status           string              `json:"status"`
	Passed           bool                `json:"passed"`
	Counts           jsonCounts          `json:"counts"`
	Findings         *[]jsonFinding      `json:"findings,omitempty"`
	Codes            map[string]jsonCode `json:"codes,omitempty"`
	Report           *taxonomyReport     `json:"report,omitempty"`
	OperationalError *opError            `json:"operationalError,omitempty"`
}

type jsonFinding struct {
	Code           string `json:"code"`
	Title          string `json:"title"`
	Severity       string `json:"severity"`
	File           string `json:"file"`
	Pointer        string `json:"pointer"`
	Line           int    `json:"line,omitempty"`
	Column         int    `json:"column,omitempty"`
	Schema         string `json:"schema,omitempty"`
	SchemaLocation string `json:"schemaLocation,omitempty"`
	Message        string `json:"message"`
}

// taxonomyReport records what produced the result.
type taxonomyReport struct {
	EngineVersion string       `json:"engineVersion"`
	CoreSchema    jsonArtifact `json:"coreSchema"`
	Registry      jsonArtifact `json:"registry"`
}

// lookup returns the registry entry of a T-* code. The codes of
// findings are always registered: the checker verifies this when it is
// built.
func (r *taxonomyResult) lookup(code string) registry.Entry {
	e, _ := r.reg.Lookup(code)
	return e
}

// schemaDisplay returns the display form of a finding's Schema: the
// core schema path, a source path joined with the root, or a
// meta-schema URI as is.
func (r *taxonomyResult) schemaDisplay(s string) string {
	switch {
	case s == "":
		return ""
	case s == taxonomy.CoreSchema:
		return r.core.Source
	case strings.Contains(s, ":"):
		return s
	}
	return r.display(s)
}

// position returns the 1-based line and byte column of f in its
// source, or zeros when the pointer cannot be located.
func (r *taxonomyResult) position(f taxonomy.Finding) (line, col int) {
	data := r.source(f.File)
	off, ok := location.Offset(data, f.Pointer)
	if data == nil || !ok {
		return 0, 0
	}
	return location.LineColumn(data, off)
}

func writeTaxonomyText(stdout, stderr io.Writer, f textFormat, res *taxonomyResult) error {
	if res.opErr != nil {
		printf(stderr, "osirisjson: not checked: %s\n", res.opErr.Message)
		return nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: ", strings.Join(res.paths, ", "))
	c := res.counts()
	suffix := countSuffix(validation.Counts{Errors: c.Error,
		Warnings: c.Warning, Infos: c.Info})
	if res.status() == statusInvalid {
		b.WriteString(f.paint(sgrRed, "failed"))
	} else {
		b.WriteString(f.paint(sgrGreen, "passed"))
	}
	fmt.Fprintf(&b, "%s (mode %s)\n", suffix, res.mode)
	fmt.Fprintf(&b, "  note: core schema %s (sha256 %s)\n",
		res.core.Source, res.core.SHA256)

	seen := make(map[string]bool)
	for _, fd := range res.findings {
		seen[fd.Code] = true
		e := res.lookup(fd.Code)
		name := res.display(fd.File)
		fmt.Fprintf(&b, "  %s %s %s\n",
			f.severity(validation.Severity(fd.Severity)), fd.Code, e.Title)
		fmt.Fprintf(&b, "    %s#%s: %s\n", name, fd.Pointer, fd.Message)
		if fd.Schema != "" {
			fmt.Fprintf(&b, "    schema: %s#%s\n",
				res.schemaDisplay(fd.Schema), fd.SchemaLocation)
		}
		if f.verbose {
			if data := res.source(fd.File); data != nil {
				writeExcerpt(&b, name, data, fd.Pointer)
			}
		}
	}
	writeTaxonomyRules(&b, res, seen)
	_, err := io.WriteString(stdout, b.String())
	return err
}

// writeTaxonomyRules writes the "Rules" section: the description of
// every code in seen, once per code.
func writeTaxonomyRules(b *strings.Builder, res *taxonomyResult, seen map[string]bool) {
	if len(seen) == 0 {
		return
	}
	codes := make([]string, 0, len(seen))
	for c := range seen {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	b.WriteString("\nRules\n")
	for _, c := range codes {
		e := res.lookup(c)
		fmt.Fprintf(b, "  %s %s\n    %s\n", c, e.Title, e.Description)
		if ref := joinNonEmpty(", ", e.SpecRef, e.SpecURL); ref != "" {
			fmt.Fprintf(b, "    %s\n", ref)
		}
	}
}

func writeTaxonomyJSON(w io.Writer, res *taxonomyResult) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(buildTaxonomyEnvelope(res))
}

func buildTaxonomyEnvelope(res *taxonomyResult) taxonomyEnvelope {
	env := taxonomyEnvelope{
		EnvelopeVersion: taxonomyEnvelopeVersion,
		Command:         "taxonomy check",
		Root:            res.root,
		Paths:           res.paths,
		Mode:            res.mode,
		Status:          res.status(),
	}
	if res.opErr != nil {
		env.OperationalError = res.opErr
		return env
	}
	env.Passed = res.status() == statusSuccess
	env.Counts = res.counts()
	env.Report = &taxonomyReport{
		EngineVersion: validation.EngineVersion,
		CoreSchema:    jsonArtifact{Kind: res.core.Kind, Version: res.core.Version, SHA256: res.core.SHA256, Source: res.core.Source, Local: true},
		Registry:      jsonArtifact{Kind: res.registry.Kind, Version: res.registry.Version, SHA256: res.registry.SHA256},
	}
	findings := make([]jsonFinding, 0, len(res.findings))
	for _, f := range res.findings {
		e := res.lookup(f.Code)
		line, col := res.position(f)
		findings = append(findings, jsonFinding{
			Code:           f.Code,
			Title:          e.Title,
			Severity:       f.Severity,
			File:           res.display(f.File),
			Pointer:        f.Pointer,
			Line:           line,
			Column:         col,
			Schema:         res.schemaDisplay(f.Schema),
			SchemaLocation: f.SchemaLocation,
			Message:        f.Message,
		})
		if env.Codes == nil {
			env.Codes = make(map[string]jsonCode)
		}
		env.Codes[f.Code] = jsonCode{Description: e.Description,
			SpecRef: e.SpecRef, SpecURL: e.SpecURL}
	}
	env.Findings = &findings
	return env
}
