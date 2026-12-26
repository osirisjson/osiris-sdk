// OSIRIS JSON SDK - osirisjson lexicon generate text and json output.
//
// Text output starts with a header line naming the root, the outcome
// and the number of files in each state, then a note naming the core
// schema used, by path or published URL, then one line per file:
//
//	lexicon/v1.1: out of date, 1 changed, 5 unchanged
//	  note: core schema lexicon/v1.1/../../schema/v1.1/osiris.schema.json (sha256 ...)
//	  changed    lexicon/v1.1/registry.json
//
// When the sources have error findings, the findings follow in place
// of the files, as in the lexicon check output. Warnings do not stop
// generation and are only counted.
//
// The json output is one indented object with the members of the
// lexicon check envelope, plus "check" and "files". Members are added,
// never removed or redefined, within one envelopeVersion.

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

type generateEnvelope struct {
	lexiconEnvelope
	Check bool                 `json:"check"`
	Files *[]jsonGeneratedFile `json:"files,omitempty"`
}

type jsonGeneratedFile struct {
	File   string `json:"file"`
	State  string `json:"state"`
	SHA256 string `json:"sha256,omitempty"`
}

func writeGenerateText(stdout, stderr io.Writer, f textFormat, res *generateResult) error {
	if res.opErr != nil {
		printf(stderr, "osirisjson: not generated: %s\n", res.opErr.Message)
		return nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: ", res.root)
	if res.files == nil {
		b.WriteString(f.badge(badgeRed, "not generated"))
		b.WriteString(findingSuffix(res.lexiconResult) + "\n")
		writeCoreNote(&b, res.lexiconResult)
		writeLexiconFindings(&b, f, res.lexiconResult)
		_, err := io.WriteString(stdout, b.String())
		return err
	}
	switch {
	case res.status() == statusSuccess && res.count(stateWritten) > 0:
		b.WriteString(f.badge(badgeGreen, "generated"))
	case res.status() == statusSuccess:
		b.WriteString(f.badge(badgeGreen, "up to date"))
	default:
		b.WriteString(f.badge(badgeRed, "out of date"))
	}
	for _, s := range []string{stateWritten, stateMissing, stateChanged,
		stateUnexpected, stateUnchanged} {
		if n := res.count(s); n > 0 {
			fmt.Fprintf(&b, ", %d %s", n, s)
		}
	}
	b.WriteByte('\n')
	writeCoreNote(&b, res.lexiconResult)
	if s := findingSuffix(res.lexiconResult); s != "" {
		fmt.Fprintf(&b, "  note: the sources have%s; run \"osirisjson "+
			"lexicon check %s\"\n", strings.TrimPrefix(s, ","), res.root)
	}
	for _, file := range res.files {
		fmt.Fprintf(&b, "  %-10s %s\n", file.state, res.display(file.name))
	}
	if res.count(stateMissing)+res.count(stateChanged) > 0 {
		fmt.Fprintf(&b, "Run \"osirisjson lexicon generate %s\" and commit "+
			"the result.\n", res.root)
	}
	if res.count(stateUnexpected) > 0 {
		b.WriteString("Remove or move the unexpected files; JSON files at " +
			"the OSIRIS JSON Lexicon root are generated.\n")
	}
	_, err := io.WriteString(stdout, b.String())
	return err
}

func writeGenerateJSON(w io.Writer, res *generateResult) error {
	env := generateEnvelope{Check: res.check,
		lexiconEnvelope: buildLexiconEnvelope(res.lexiconResult)}
	env.Command = "lexicon generate"
	env.Status = res.status()
	env.Passed = env.Status == statusSuccess
	if res.opErr == nil && res.files != nil {
		files := make([]jsonGeneratedFile, 0, len(res.files))
		for _, f := range res.files {
			files = append(files, jsonGeneratedFile{File: res.display(f.name),
				State: f.state, SHA256: f.sha256})
		}
		env.Files = &files
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(env)
}
