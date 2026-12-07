// Package validation validates OSIRIS JSON documents.
//
// An [Engine] is built once with [New]; it loads and verifies the
// governed artifacts embedded in the SDK, the topology schema and the
// diagnostic code registry, and compiles the schema.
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
// OSIRIS Validation levels:
//
//	Level 1  structural: document guards, version routing and JSON
//	         Schema Draft 2020-12 with format checks
//	Level 2  semantic: identifiers and references (not yet available)
//	Level 3  domain advice (not yet available)
//
// Every diagnostic carries an OSIRIS V-* code from the registry. See
// [Engine.LookupCode] for a code's meaning.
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

	"go.osirisjson.org/sdk/internal/bundle"
	"go.osirisjson.org/sdk/internal/registry"
	"go.osirisjson.org/sdk/internal/schema"
)

// ContractVersion identifies the shape and semantics of [Report].
const ContractVersion = "0.1"

// EngineVersion is the SDK engine version recorded in every report.
// Release builds may override it with -ldflags -X.
var EngineVersion = "0.1.0-dev"

// Config configures an [Engine]. The zero value uses the artifacts
// embedded in the SDK. Trusted local bundles are planned.
type Config struct{}

// An Engine validates OSIRIS JSON documents.
type Engine struct {
	schema     *schema.Schema
	schemaID   ArtifactIdentity
	registry   *registry.Registry
	registryID ArtifactIdentity
}

// New verifies the embedded artifacts, compiles the schema and checks
// that every code the engine can emit is registered and current.
func New(cfg Config) (*Engine, error) {
	b, err := bundle.LoadEmbedded()
	if err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	data, id, err := b.Schema("1.0")
	if err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	s, err := schema.Compile(data)
	if err != nil {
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
	for _, code := range level1Codes {
		ent, ok := reg.Lookup(code)
		if !ok || ent.Deprecated || ent.Stage != 1 {
			return nil, fmt.Errorf("validation: code %s is not a "+
				"current Level 1 code in the registry", code)
		}
	}
	return &Engine{
		schema:     s,
		schemaID:   ArtifactIdentity(id),
		registry:   reg,
		registryID: ArtifactIdentity(rid),
	}, nil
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
	doc, err := schema.Decode(input)
	if err != nil {
		var se *schema.SyntaxError
		if errors.As(err, &se) {
			return Report{}, &SyntaxError{Offset: se.Offset, err: se}
		}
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

	diags, run := e.level1Guards(doc, opts.SchemaHint)
	if run {
		errs, err := e.schema.Validate(ctx, doc,
			schema.Limits{MaxSteps: opts.Limits.MaxSchemaSteps})
		if err != nil {
			if errors.Is(err, schema.ErrBudgetExceeded) {
				return Report{}, ErrBudgetExceeded
			}
			return Report{}, err
		}
		diags = append(diags, e.schemaDiagnostics(errs)...)
	}
	rep.LevelsRun = []int{1}
	rep.Counts = countDiagnostics(diags)

	// Level 1 errors make further levels irrelevant to the verdict,
	// matching the reference pipeline's short-circuit. Otherwise the
	// outcome is complete only if every level the profile requires
	// has run; Levels 2 and 3 are not implemented yet.
	// Warnings never fail a document.
	l1Failed := rep.Counts.Errors > 0
	rep.Complete = l1Failed || opts.Profile == ProfileBasic
	rep.Conforms = rep.Complete && !l1Failed

	rep.Diagnostics, rep.Truncated = e.capDiagnostics(diags,
		opts.Limits.MaxPerCode, opts.Limits.MaxDiagnostics)
	return rep, nil
}

func declaredVersion(doc any) string {
	if obj, ok := doc.(map[string]any); ok {
		if v, ok := obj["version"].(string); ok {
			return v
		}
	}
	return ""
}
