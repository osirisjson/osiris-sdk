// Package logvalidation checks the operational log that an OSIRIS JSON
// OSIRIS JSON Producer writes in JSON mode: JSON Lines, one record per
// line.
//
// A [Validator] is built once with [New]; it loads and verifies the log
// record schema and the L-* diagnostic registry embedded in the SDK,
// both from the OSIRIS JSON Lexicon. [Validator.Validate] then reads a
// log line by line and returns a [Report]. Validators are immutable and
// safe for concurrent use.
//
//	v, err := logvalidation.New()
//	if err != nil {
//		return err
//	}
//	rep, err := v.Validate(ctx, f, logvalidation.Options{})
//	if err != nil {
//		return err // the log could not be checked
//	}
//	if !rep.Conforms {
//		// inspect rep.Findings
//	}
//
// Three kinds of rules apply, in this order:
//
//	L-LIN-*  the line: one JSON value, no blank line, a newline after
//	         every record, no repeated member name
//	L-REC-*  the record: an object of the supported contract version,
//	         with the required, registered and valid attributes
//	L-EVT-*  the event: its attributes, message, severity, scope and
//	         constraints
//
// Records are checked one at a time. The order of events and the
// completeness of a run are not checked, because a log filtered by
// severity can lack events legitimately. For the same reason an empty
// log conforms; see [Report.Records].
//
// A log record finding says nothing about the validity of an OSIRIS
// JSON document, which package validation checks.
//
// Messages hold text defined by the schema only. Findings never quote
// values of the log, but their pointers can contain member names from
// it. The package performs no network access.
package logvalidation

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"go.osirisjson.org/sdk/internal/bundle"
	"go.osirisjson.org/sdk/internal/registry"
	"go.osirisjson.org/sdk/internal/schema"
	"go.osirisjson.org/sdk/validation"
)

// ContractVersion identifies the shape and semantics of [Report].
const ContractVersion = "0.1"

// lexiconVersion is the OSIRIS JSON Specification version of the
// embedded OSIRIS JSON Lexicon files the validator reads.
const lexiconVersion = "1.1"

// schemaURI is the registration URI of the log record schema, whose
// "$id" is relative.
const schemaURI = "file:///osiris.log.schema.json"

// ErrBudgetExceeded is returned when checking one record exceeds the
// evaluation budget.
var ErrBudgetExceeded = errors.New("logvalidation: budget exceeded")

// ErrLineTooLong is wrapped by the error returned for a line longer
// than [Limits].MaxLineBytes.
var ErrLineTooLong = errors.New("line too long")

// A Validator checks operational log records.
type Validator struct {
	schema     *schema.Schema
	rules      *rules
	schemaID   validation.ArtifactIdentity
	registry   *registry.Registry
	registryID validation.ArtifactIdentity
}

// New verifies the embedded log record schema and L-* registry,
// compiles the schema and checks that every code the validator can
// report is registered.
func New() (*Validator, error) {
	b, err := bundle.LoadEmbedded()
	if err != nil {
		return nil, fmt.Errorf("logvalidation: %w", err)
	}
	return build(b)
}

// build implements New with the artifacts of b.
func build(b *bundle.Bundle) (*Validator, error) {
	data, sid, err := b.LogSchema(lexiconVersion)
	if err != nil {
		return nil, fmt.Errorf("logvalidation: %w", err)
	}
	c := schema.NewCompiler()
	if err := c.AddResource(schemaURI, data); err != nil {
		return nil, fmt.Errorf("logvalidation: log schema: %w", err)
	}
	s, err := c.Compile(schemaURI)
	if err != nil {
		return nil, fmt.Errorf("logvalidation: log schema: %w", err)
	}
	r, err := newRules(data)
	if err != nil {
		return nil, fmt.Errorf("logvalidation: log schema: %w", err)
	}
	codes, rid, err := b.LogDiagnostics(lexiconVersion)
	if err != nil {
		return nil, fmt.Errorf("logvalidation: %w", err)
	}
	reg, err := registry.ParseLogRecords(codes)
	if err != nil {
		return nil, fmt.Errorf("logvalidation: %w", err)
	}
	for _, code := range emittedCodes {
		if _, ok := reg.Lookup(code); !ok {
			return nil, fmt.Errorf("logvalidation: code %s is not registered", code)
		}
	}
	return &Validator{schema: s, rules: r, schemaID: identity(sid),
		registry: reg, registryID: identity(rid)}, nil
}

// identity converts an embedded artifact identity.
func identity(id bundle.ArtifactIdentity) validation.ArtifactIdentity {
	return validation.ArtifactIdentity{Kind: id.Kind, Version: id.Version,
		Status: id.Status, SHA256: id.SHA256, Source: id.Source}
}

// LookupCode returns the registry entry of an L-* code. Its Level is 0:
// log records have no validation levels.
func (v *Validator) LookupCode(code string) (validation.CodeInfo, bool) {
	e, ok := v.registry.Lookup(code)
	if !ok {
		return validation.CodeInfo{}, false
	}
	return codeInfo(e), true
}

// Codes returns every registered L-* code, in registry order.
func (v *Validator) Codes() []validation.CodeInfo {
	var out []validation.CodeInfo
	for _, c := range v.registry.Codes() {
		e, _ := v.registry.Lookup(c)
		out = append(out, codeInfo(e))
	}
	return out
}

func codeInfo(e registry.Entry) validation.CodeInfo {
	return validation.CodeInfo{Code: e.Code,
		Severity: validation.Severity(e.DefaultSeverity),
		Title:    e.Title, Description: e.Description,
		Tags: append([]string(nil), e.Tags...)}
}

// Validate checks the log read from r until its end.
//
// Lines and records that break a rule are reported in the returned
// Report with Conforms false. A non-nil error means there is no
// verdict: invalid options, a read error, cancellation, a line that is
// too long ([ErrLineTooLong]) or an exceeded evaluation budget
// ([ErrBudgetExceeded]).
func (v *Validator) Validate(ctx context.Context, r io.Reader, opts Options) (Report, error) {
	lim, err := opts.Limits.withDefaults()
	if err != nil {
		return Report{}, err
	}
	hash := sha256.New()
	lines := &lineReader{r: bufio.NewReader(io.TeeReader(r, hash)),
		max: lim.MaxLineBytes}
	c := collector{v: v, lim: lim, perCode: make(map[string]int)}
	rep := Report{
		ContractVersion:    ContractVersion,
		EngineVersion:      validation.EngineVersion,
		LogContractVersion: v.rules.version,
		Schema:             v.schemaID,
		Registry:           v.registryID,
	}
	for n := 1; ; n++ {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		line, ended, err := lines.next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Report{}, fmt.Errorf("logvalidation: line %d: %w", n, err)
		}
		rep.Lines = n
		if !blank(line) {
			rep.Records++
		}
		found, err := v.checkLine(ctx, line, ended)
		if errors.Is(err, schema.ErrBudgetExceeded) {
			return Report{}, fmt.Errorf("%w at line %d", ErrBudgetExceeded, n)
		}
		if err != nil {
			return Report{}, err
		}
		c.add(n, line, found)
	}
	rep.InputSHA256 = hex.EncodeToString(hash.Sum(nil))
	rep.Counts, rep.Findings, rep.Truncated = c.counts, c.listed, c.truncated
	rep.Conforms = rep.Counts.Errors == 0
	return rep, nil
}

// A lineReader splits its input at newlines.
type lineReader struct {
	r   *bufio.Reader
	max int
	buf []byte
}

// next returns the next line without its newline, valid until the
// following call, and whether a newline ended it. It returns io.EOF
// when no byte is left.
func (l *lineReader) next() (line []byte, ended bool, err error) {
	l.buf = l.buf[:0]
	for {
		part, err := l.r.ReadSlice('\n')
		ended := err == nil
		if ended {
			part = part[:len(part)-1]
		}
		if len(l.buf)+len(part) > l.max {
			return nil, false, fmt.Errorf("%w: more than %d bytes",
				ErrLineTooLong, l.max)
		}
		l.buf = append(l.buf, part...)
		switch {
		case ended:
			return l.buf, true, nil
		case err == io.EOF && len(l.buf) > 0:
			return l.buf, false, nil
		case err != bufio.ErrBufferFull:
			return nil, false, err
		}
	}
}

// blank reports whether line holds only JSON whitespace.
func blank(line []byte) bool {
	return len(bytes.Trim(line, " \t\r")) == 0
}
