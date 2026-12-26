// Package validation validates OSIRIS JSON documents.
//
// An [Engine] is built once with [New]; it loads and verifies the
// governed artifacts embedded in the SDK, the topology schema, the
// diagnostic code registry and the OSIRIS JSON Lexicon catalog, and
// compiles the schema and the property profiles of the catalog.
// [Engine.Validate] then checks the exact input bytes and returns a
// [Report]. Engines are immutable and safe for concurrent use.
//
//	eng, err := validation.New(validation.Config{})
//	if err != nil {
//		return err
//	}
//	rep, err := eng.Validate(ctx, data, validation.Options{})
//	if err != nil {
//		return err // the document could not be validated
//	}
//	if !rep.Conforms {
//		// inspect rep.Diagnostics
//	}
//
// OSIRIS JSON validation levels:
//
//	Level 1  structural: document guards, version routing and JSON
//	         Schema Draft 2020-12 with format checks
//	Level 2  semantic: id uniqueness, references, group hierarchy
//	         cycles and custom type naming
//	Level 3  domain advice: resource types and property values
//	         compared with the OSIRIS JSON Lexicon catalog
//
// Profile basic runs Level 1, default Levels 1 and 2, and strict all
// three. Levels 2 and 3 run only when Level 1 found no errors. Level 3
// findings are warnings and info, so strict always reaches the same
// verdict as default. [Report.Lexicon] names the catalog and its
// status, which may be draft.
//
// Every diagnostic carries an OSIRIS JSON V-* code from the registry.
// See [Engine.LookupCode] for a code's meaning.
//
// The outcome is fail closed. Validate returns an error, never a
// conforming report, when the input is not well-formed JSON or when
// evaluation is cancelled or exceeds its budget. A report is only a
// positive assertion when both Complete and Conforms are true.
//
// The package performs no network access, never fetches schemas
// named by the input and never modifies the input.
package validation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"

	"go.osirisjson.org/sdk/internal/bundle"
	"go.osirisjson.org/sdk/internal/catalog"
	"go.osirisjson.org/sdk/internal/registry"
	"go.osirisjson.org/sdk/internal/schema"
)

// ContractVersion identifies the shape and semantics of [Report].
//
// Version 0.2 added [Report.LevelsUnavailable], so that a strict report
// without errors is complete and conforming instead of incomplete and
// [ArtifactIdentity.Local]. Version 0.3 added [Report.Lexicon] and
// [ArtifactIdentity.Status].
const ContractVersion = "0.3"

// lexiconVersion is the OSIRIS JSON Specification version of the OSIRIS
// JSON Lexicon catalog the engine reads.
const lexiconVersion = "1.1"

// EngineVersion is the SDK engine version recorded in every report
// and printed by "osirisjson --version". Release builds of the
// command set it with -ldflags -X. Otherwise it is filled in when the
// package is initialized from the version of the
// go.osirisjson.org/sdk module recorded in the program's build
// information, without the leading "v": "0.1.0" for a program that
// requires v0.1.0, a commit-based pseudo-version for a build from a
// git checkout, and "(devel)" when no version is recorded.
var EngineVersion string

func init() {
	if EngineVersion == "" {
		info, ok := debug.ReadBuildInfo()
		EngineVersion = moduleVersion(info, ok)
	}
}

// Config configures an [Engine]. The zero value uses the artifacts
// embedded in the SDK.
type Config struct {
	// LocalSchema, when set, replaces the embedded OSIRIS JSON v1.0
	// topology schema, for example to test a draft schema or to use
	// a mirrored copy. Document guards and version routing are
	// unchanged: the local schema takes the place of the 1.0 schema.
	// Reports name it with [ArtifactIdentity.Local] set, and such a
	// report is not a canonical OSIRIS JSON verdict.
	LocalSchema *LocalSchema
}

// A LocalSchema is a topology schema supplied by the caller instead
// of the embedded one. It must use JSON Schema Draft 2020-12 and only
// the keywords the engine supports; [New] rejects anything else.
type LocalSchema struct {
	Data []byte // the schema document; New keeps no reference to it
	// Source names where Data came from, such as a file path. It is
	// recorded as-is in [ArtifactIdentity.Source].
	Source string
}

// An Engine validates OSIRIS JSON documents.
type Engine struct {
	schema     *schema.Schema
	schemaID   ArtifactIdentity
	registry   *registry.Registry
	registryID ArtifactIdentity
	catalog    *catalog.Catalog  // nil when no catalog is embedded
	lexiconID  *ArtifactIdentity // identity of catalog, or nil
}

// New verifies the embedded artifacts, compiles the schema and the
// property profiles of the OSIRIS JSON Lexicon catalog, and checks that
// every code the engine can emit is registered and current.
func New(cfg Config) (*Engine, error) {
	b, err := bundle.LoadEmbedded()
	if err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	return build(b, cfg)
}

// build implements New with the artifacts of b.
func build(b *bundle.Bundle, cfg Config) (*Engine, error) {
	data, bid, err := b.Schema("1.0")
	if err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	id := identity(bid)
	if ls := cfg.LocalSchema; ls != nil {
		data = ls.Data
		sum := sha256.Sum256(data)
		id = ArtifactIdentity{Kind: id.Kind, Version: id.Version,
			SHA256: hex.EncodeToString(sum[:]), Source: ls.Source,
			Local: true}
	}
	s, err := schema.Compile(data)
	if err != nil {
		if id.Local {
			return nil, fmt.Errorf("validation: compile local schema: %w", err)
		}
		return nil, fmt.Errorf("validation: compile schema %s: %w",
			id.Version, err)
	}
	rdata, rid, err := b.Diagnostics("1.0")
	if err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	reg, err := registry.Parse(rdata)
	if err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	if err := checkCodes(reg, 1, level1Codes); err != nil {
		return nil, err
	}
	if err := checkCodes(reg, 2, level2Codes); err != nil {
		return nil, err
	}
	if err := checkCodes(reg, 3, level3Codes); err != nil {
		return nil, err
	}
	e := &Engine{
		schema:     s,
		schemaID:   id,
		registry:   reg,
		registryID: identity(rid),
	}
	ldata, lid, err := b.Lexicon(lexiconVersion)
	if errors.Is(err, bundle.ErrNotEmbedded) {
		return e, nil
	}
	if err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	if e.catalog, err = catalog.Parse(ldata); err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	lex := identity(lid)
	e.lexiconID = &lex
	return e, nil
}

// identity converts an embedded artifact identity.
func identity(id bundle.ArtifactIdentity) ArtifactIdentity {
	return ArtifactIdentity{Kind: id.Kind, Version: id.Version,
		Status: id.Status, SHA256: id.SHA256, Source: id.Source}
}

// Validate checks input, the exact bytes of one OSIRIS JSON document.
//
// Ordinary conformance failures are reported in the returned Report
// with Conforms false. A non-nil error means no validation verdict
// exists: invalid options, a [*SyntaxError], cancellation or an
// exceeded budget ([ErrBudgetExceeded]).
func (e *Engine) Validate(ctx context.Context, input []byte, opts Options) (Report, error) {
	opts, err := opts.withDefaults()
	if err != nil {
		return Report{}, err
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	doc, err := decodeInput(input)
	if err != nil {
		return Report{}, err
	}
	sum := sha256.Sum256(input)
	rep := Report{
		ContractVersion: ContractVersion,
		EngineVersion:   EngineVersion,
		InputSHA256:     hex.EncodeToString(sum[:]),
		DeclaredVersion: declaredVersion(doc),
		Schema:          e.schemaID,
		Registry:        e.registryID,
		Profile:         opts.Profile,
	}

	diags, err := e.level1(ctx, doc, opts)
	if err != nil {
		return Report{}, err
	}
	rep.LevelsRun = []int{1}

	// Level 1 errors stop validation: later levels assume a
	// structurally valid document and cannot change the verdict.
	l1Failed := countDiagnostics(diags).Errors > 0
	if !l1Failed && opts.Profile != ProfileBasic {
		d2, err := e.level2(ctx, doc)
		if err != nil {
			return Report{}, err
		}
		diags = append(diags, d2...)
		rep.LevelsRun = append(rep.LevelsRun, 2)
	}
	switch {
	case opts.Profile != ProfileStrict:
	case e.catalog == nil:
		rep.LevelsUnavailable = []int{3}
	default:
		lex := *e.lexiconID // the caller may modify the report
		rep.Lexicon = &lex
		if l1Failed {
			break
		}
		// Level 2 errors do not stop Level 3: its rules do not
		// depend on ids or references.
		d3, err := e.level3(ctx, doc,
			schema.Limits{MaxSteps: opts.Limits.MaxSchemaSteps})
		if err != nil {
			return Report{}, err
		}
		diags = append(diags, d3...)
		rep.LevelsRun = append(rep.LevelsRun, 3)
	}
	rep.Counts = countDiagnostics(diags)

	// Every available level ran, or a Level 1 failure decided the
	// outcome, so the verdict is final. Level 3 reports no errors, so
	// it does not hold the verdict back when it is unavailable.
	// Warnings never fail a document.
	rep.Complete = true
	rep.Conforms = rep.Counts.Errors == 0

	rep.Diagnostics, rep.Truncated = e.capDiagnostics(diags,
		opts.Limits.MaxPerCode, opts.Limits.MaxDiagnostics)
	return rep, nil
}

// decodeInput decodes the document bytes, reporting malformed JSON as a
// [*SyntaxError].
func decodeInput(input []byte) (any, error) {
	doc, err := schema.Decode(input)
	var se *schema.SyntaxError
	if errors.As(err, &se) {
		return nil, &SyntaxError{Offset: se.Offset, err: se}
	}
	return doc, err
}

// level1 runs the document guards and, when they pass, the schema.
func (e *Engine) level1(ctx context.Context, doc any, opts Options) ([]Diagnostic, error) {
	diags, run := e.level1Guards(doc, opts.SchemaHint)
	if !run {
		return diags, nil
	}
	errs, err := e.schema.Validate(ctx, doc,
		schema.Limits{MaxSteps: opts.Limits.MaxSchemaSteps})
	if errors.Is(err, schema.ErrBudgetExceeded) {
		return nil, ErrBudgetExceeded
	}
	if err != nil {
		return nil, err
	}
	found := e.schemaDiagnostics(doc, errs)
	if slices.ContainsFunc(diags, isSchemaValue) {
		// The guards already reported "$schema"; a format error on
		// the same string adds nothing.
		found = slices.DeleteFunc(found, isSchemaValue)
	}
	return append(diags, found...), nil
}

// isSchemaValue reports whether d is a V-DOC-006 "$schema" error.
func isSchemaValue(d Diagnostic) bool {
	return d.Code == codeDocSchemaValue
}

// checkCodes verifies that every code is registered, current and
// assigned to the given level.
func checkCodes(reg *registry.Registry, level int, codes []string) error {
	for _, code := range codes {
		ent, ok := reg.Lookup(code)
		if !ok || ent.Deprecated || ent.Stage != level {
			return fmt.Errorf("validation: code %s is not a current "+
				"Level %d code in the registry", code, level)
		}
	}
	return nil
}

func declaredVersion(doc any) string {
	if obj, ok := doc.(map[string]any); ok {
		if v, ok := obj["version"].(string); ok {
			return v
		}
	}
	return ""
}
