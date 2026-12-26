// OSIRIS JSON SDK - osirisjson validate json output.
//
// Each input produces one result envelope. A single input is printed
// as one indented JSON object; several inputs are printed as
// newline-delimited JSON (NDJSON), one compact object per line, so a
// stream can be filtered line by line.
//
// Each envelope stands alone: diagnostics carry the code title next to
// the finding, and the "codes" member holds the description and
// OSIRIS JSON Specification reference of every code present, once per
// code. Registry text is looked up at render time and never copied into
// engine diagnostics.
//
// Members are added, never removed or redefined, within one
// envelopeVersion. OSIRIS JSON Consumers should ignore unknown members.

package main

import (
	"encoding/json"
	"io"

	"go.osirisjson.org/sdk/validation"
)

// envelopeVersion identifies the shape of the json result envelope.
const envelopeVersion = "1.0"

type envelope struct {
	EnvelopeVersion  string              `json:"envelopeVersion"`
	File             string              `json:"file"`
	Status           string              `json:"status"`
	Valid            bool                `json:"valid"`
	Profile          validation.Profile  `json:"profile"`
	Complete         bool                `json:"complete"`
	LevelsRun        []int               `json:"levelsRun"`
	LevelsUnavail    []int               `json:"levelsUnavailable"`
	Counts           jsonCounts          `json:"counts"`
	Truncated        bool                `json:"truncated"`
	Diagnostics      *[]jsonDiagnostic   `json:"diagnostics,omitempty"`
	Codes            map[string]jsonCode `json:"codes,omitempty"`
	Report           *jsonReport         `json:"report,omitempty"`
	OperationalError *opError            `json:"operationalError,omitempty"`
}

type jsonCounts struct {
	Error   int `json:"error"`
	Warning int `json:"warning"`
	Info    int `json:"info"`
}

type jsonDiagnostic struct {
	Code          string              `json:"code"`
	Title         string              `json:"title"`
	Severity      validation.Severity `json:"severity"`
	Level         int                 `json:"level"`
	Pointer       string              `json:"pointer"`
	Message       string              `json:"message"`
	Keyword       string              `json:"keyword,omitempty"`
	SchemaPointer string              `json:"schemaPointer,omitempty"`
	Related       []jsonRelated       `json:"related,omitempty"`
}

type jsonRelated struct {
	Pointer string `json:"pointer"`
	Message string `json:"message"`
}

type jsonCode struct {
	Description string `json:"description"`
	SpecRef     string `json:"specRef,omitempty"`
	SpecURL     string `json:"specUrl,omitempty"`
}

// jsonReport records what produced the verdict.
type jsonReport struct {
	ContractVersion string        `json:"contractVersion"`
	EngineVersion   string        `json:"engineVersion"`
	InputSHA256     string        `json:"inputSha256"`
	DeclaredVersion string        `json:"declaredVersion"`
	Schema          jsonArtifact  `json:"schema"`
	Registry        jsonArtifact  `json:"registry"`
	Lexicon         *jsonArtifact `json:"lexicon,omitempty"`
}

type jsonArtifact struct {
	Kind    string `json:"kind"`
	Version string `json:"version"`
	Status  string `json:"status,omitempty"`
	SHA256  string `json:"sha256"`
	Source  string `json:"source,omitempty"`
	Local   bool   `json:"local,omitempty"`
}

func writeJSON(w io.Writer, eng *validation.Engine, profile validation.Profile, results []result) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if len(results) == 1 {
		enc.SetIndent("", "  ")
	}
	for _, r := range results {
		if err := enc.Encode(buildEnvelope(eng, profile, r)); err != nil {
			return err
		}
	}
	return nil
}

func buildEnvelope(eng *validation.Engine, profile validation.Profile, r result) envelope {
	env := envelope{
		EnvelopeVersion: envelopeVersion,
		File:            r.file,
		Status:          r.status(),
		Profile:         profile,
		LevelsRun:       []int{},
		LevelsUnavail:   []int{},
	}
	if r.opErr != nil {
		env.OperationalError = r.opErr
		return env
	}
	rep := r.report
	env.Valid = rep.Conforms
	env.Profile = rep.Profile
	env.Complete = rep.Complete
	env.LevelsRun = append(env.LevelsRun, rep.LevelsRun...)
	env.LevelsUnavail = append(env.LevelsUnavail, rep.LevelsUnavailable...)
	env.Counts = jsonCounts{rep.Counts.Errors, rep.Counts.Warnings, rep.Counts.Infos}
	env.Truncated = rep.Truncated
	env.Report = &jsonReport{
		ContractVersion: rep.ContractVersion,
		EngineVersion:   rep.EngineVersion,
		InputSHA256:     rep.InputSHA256,
		DeclaredVersion: rep.DeclaredVersion,
		Schema:          jsonArtifact(rep.Schema),
		Registry:        jsonArtifact(rep.Registry),
		Lexicon:         (*jsonArtifact)(rep.Lexicon),
	}
	diags := make([]jsonDiagnostic, 0, len(rep.Diagnostics))
	for _, d := range rep.Diagnostics {
		info, _ := eng.LookupCode(d.Code)
		jd := jsonDiagnostic{
			Code:          d.Code,
			Title:         info.Title,
			Severity:      d.Severity,
			Level:         d.Level,
			Pointer:       d.Pointer,
			Message:       d.Message,
			Keyword:       d.Keyword,
			SchemaPointer: d.SchemaPointer,
		}
		for _, rel := range d.Related {
			jd.Related = append(jd.Related, jsonRelated(rel))
		}
		diags = append(diags, jd)
		if env.Codes == nil {
			env.Codes = make(map[string]jsonCode)
		}
		env.Codes[d.Code] = jsonCode{
			Description: info.Description,
			SpecRef:     info.SpecRef,
			SpecURL:     info.SpecURL,
		}
	}
	env.Diagnostics = &diags
	return env
}
