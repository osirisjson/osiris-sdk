// Package lexicon checks the sources of the OSIRIS JSON v1.1 Lexicon:
// the naming schemas under naming/, the resource modules under
// resources/<category>/ and the operational log contract in
// log/log.json.
//
// The checks serve contributors before they open a pull request and
// maintainers before they regenerate the derived files at the OSIRIS
// JSON Lexicon root. They are read-only, offline and never decide
// whether an OSIRIS JSON document is valid; that remains the job of the
// core schema and the validation engine.
//
// A [Checker] is created once with the OSIRIS JSON Lexicon authoring
// diagnostic registry and the OSIRIS JSON core schema, then
// [Checker.Check] reads an OSIRIS JSON Lexicon root from an [io/fs.FS]
// and returns [Finding] values that each carry a registered T-* code.
//
// A resource category is the first segment of a resource type, network
// in network.router. Categories are discovered by convention: every
// directory under resources/ is a category, and its naming schema, when
// it has one, is naming/resources.properties.<category>.json. A module
// names its resource category in the "family" member; its "category"
// member is a different thing, the group of types the module holds,
// such as devices.
//
// The checks are:
//
//   - every source is one well-formed JSON value of the expected
//     shape, without duplicate member names
//   - every naming schema and property profile declares the Draft
//     2020-12 dialect, compiles and conforms to the meta-schema
//   - resource modules share one metadata contract, name the category of
//     their directory in "family" and define each (kind, type) once
//   - entry types follow the type naming schema and their category,
//     domains are known and related types are defined
//   - a property is defined once across the naming schemas: a category
//     schema neither repeats nor contradicts naming/properties.json or
//     itself, a proposal changes what it proposes, and a definition
//     repeated identically in two categories belongs in the shared file
//   - every top-level profile property has a naming definition and a
//     declaration whose types and unit agree with it, and property
//     examples at any depth and example resources pass the naming
//     checks selected by the [Mode], including the shared proposals in
//     draft mode
//   - example resources pass the core resource schema and their own
//     property profile
//   - log/log.json has its sections and fields, and every family,
//     severity, attribute and registry it names is defined, including
//     attributes named in conditions and constraints
//   - the schema of a log record can be derived from log/log.json, and
//     the example records there pass it
//
// [Checker.Generate] runs the same check and builds the files at the
// OSIRIS JSON Lexicon root from sources without errors.
package lexicon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sort"

	"go.osirisjson.org/sdk/internal/registry"
	"go.osirisjson.org/sdk/internal/schema"
)

// A Mode selects the naming checks applied to property values.
type Mode int

const (
	// Documented checks values and declarations against the root of
	// the category naming schema, the documented names and value types.
	// One that only passes the proposals is reported as a warning.
	Documented Mode = iota
	// Draft checks values and declarations against #/$defs/proposals
	// of the category naming schema, or its root when it has none,
	// together with #/$defs/proposals of naming/properties.json.
	Draft
)

// Options configures one [Checker.Check] call.
type Options struct {
	// Mode selects the naming checks. The zero value is Documented.
	Mode Mode
	// Limits bounds each schema evaluation. Its MaxSteps also bounds,
	// separately, the steps of all schema walks of the declaration and
	// example checks together.
	Limits schema.Limits
}

// A Finding is one problem in the OSIRIS JSON Lexicon sources.
type Finding struct {
	// Code is the registered T-* diagnostic code.
	Code string
	// Severity is the code's default severity: "error", "warning" or
	// "info".
	Severity string
	// File is the slash-separated path of the source file, relative to
	// the OSIRIS JSON Lexicon root.
	File string
	// Pointer is the RFC 6901 JSON Pointer of the value in File.
	Pointer string
	// Schema names the schema behind a schema evaluation finding: a
	// source file path, [CoreSchema] or a meta-schema URI. It is empty
	// for other findings.
	Schema string
	// SchemaLocation is the JSON Pointer of the failing keyword in
	// Schema.
	SchemaLocation string
	// Message describes the problem.
	Message string
}

// CoreSchema is the Schema value of findings reported by the OSIRIS
// JSON core schema.
const CoreSchema = "core"

// coreURI is the registration URI of the core schema.
const coreURI = "urn:osirisjson:core"

// A Checker checks OSIRIS JSON Lexicon sources. It is safe for
// concurrent use.
type Checker struct {
	reg      *registry.Registry
	resource *schema.Schema // core #/$defs/resource
}

// New returns a Checker that reports codes from reg, an OSIRIS JSON
// Lexicon authoring registry, and checks example resources against
// #/$defs/resource of core, the bytes of the OSIRIS JSON core schema.
// It fails if reg lacks a code the checks emit or core does not
// compile.
func New(reg *registry.Registry, core []byte) (*Checker, error) {
	for _, c := range emittedCodes {
		if _, ok := reg.Lookup(c); !ok {
			return nil, fmt.Errorf("lexicon: code %s is not registered", c)
		}
	}
	c := schema.NewCompiler()
	if err := c.AddResource(coreURI, core); err != nil {
		return nil, fmt.Errorf("lexicon: core schema: %w", err)
	}
	res, err := c.Compile(coreURI + "#/$defs/resource")
	if err != nil {
		return nil, fmt.Errorf("lexicon: core schema: %w", err)
	}
	return &Checker{reg: reg, resource: res}, nil
}

// Check reads the OSIRIS JSON Lexicon root fsys and returns its
// findings, sorted by file and, within a file, in check order. An empty
// result means the sources pass every check. The error is non-nil only
// when the check could not complete: a read failure other than a
// missing file, cancellation, or an exceeded evaluation or schema walk
// budget, which wraps [schema.ErrBudgetExceeded].
func (c *Checker) Check(ctx context.Context, fsys fs.FS, opts Options) ([]Finding, error) {
	r, _, err := c.check(ctx, fsys, opts)
	if err != nil {
		return nil, err
	}
	return r.findings, nil
}

// check implements Check. It returns the completed run, with its
// findings sorted, and the sources it read, so [Checker.Generate] can
// build on both.
func (c *Checker) check(ctx context.Context, fsys fs.FS, opts Options) (*run, *source, error) {
	if opts.Mode != Documented && opts.Mode != Draft {
		return nil, nil, fmt.Errorf("lexicon: unknown mode %d", opts.Mode)
	}
	r := &run{c: c, ctx: ctx, opts: opts, seen: make(map[Finding]bool),
		walk: newWalk(ctx, opts.Limits.MaxSteps)}
	src, err := r.load(fsys)
	if err != nil {
		return nil, nil, err
	}
	steps := []func(*source){r.checkNaming, r.checkModules,
		r.checkProfiles, r.checkLog}
	for _, step := range steps {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		step(src)
		if r.stopped() {
			return nil, nil, r.err
		}
	}
	sort.SliceStable(r.findings, func(i, j int) bool {
		return r.findings[i].File < r.findings[j].File
	})
	return r, src, nil
}

// run holds the state of one Check call.
type run struct {
	c        *Checker
	ctx      context.Context
	opts     Options
	findings []Finding
	seen     map[Finding]bool
	names    *naming  // set by checkNaming
	entries  []*entry // set by checkModules
	err      error    // first evaluation that could not complete
	walk     *walk    // bounds the schema walks

	logSchema jsonObject // set by checkLog when it can be derived
}

// report records a finding for code, once.
func (r *run) report(code, file, ptr, msg string) {
	r.add(Finding{Code: code, File: file, Pointer: ptr, Message: msg})
}

// add records f with its registered severity, unless an identical
// finding was already recorded.
func (r *run) add(f Finding) {
	e, _ := r.c.reg.Lookup(f.Code)
	f.Severity = e.DefaultSeverity
	if r.seen[f] {
		return
	}
	r.seen[f] = true
	r.findings = append(r.findings, f)
}

// stopped reports whether the check must stop: an evaluation could
// not complete, or the schema walks spent their budget or saw the
// context canceled. It moves the walk error into r.err, so Check
// returns the first cause.
func (r *run) stopped() bool {
	if r.err == nil && r.walk.err != nil {
		r.err = r.walk.err
	}
	return r.err != nil
}

// validate evaluates v against s and returns the failed assertions.
// An evaluation that cannot complete is recorded in r.err, which aborts
// the check after the current step, and returns no assertion. After
// the check has stopped it evaluates nothing.
func (r *run) validate(s *schema.Schema, v any) []schema.Error {
	if r.stopped() {
		return nil
	}
	errs, err := s.Validate(r.ctx, v, r.opts.Limits)
	if err != nil {
		r.err = fmt.Errorf("lexicon: %w", err)
		return nil
	}
	return errs
}

// compileCode maps a compile error category to its code.
func compileCode(err error) string {
	switch {
	case errors.Is(err, schema.ErrUnsupported):
		return "T-SCH-002"
	case errors.Is(err, schema.ErrUnresolvedRef):
		return "T-SCH-003"
	case errors.Is(err, schema.ErrRefCycle):
		return "T-SCH-004"
	case errors.Is(err, schema.ErrMetaSchema):
		return "T-SCH-005"
	default:
		return "T-SCH-001"
	}
}

// emittedCodes lists every code the checks can report. New verifies
// they are all registered.
var emittedCodes = []string{
	"T-SRC-001", "T-SRC-002", "T-SRC-003",
	"T-SCH-001", "T-SCH-002", "T-SCH-003", "T-SCH-004", "T-SCH-005",
	"T-SCH-006",
	"T-META-001", "T-META-002", "T-META-003", "T-META-004",
	"T-MOD-001", "T-MOD-002",
	"T-CAT-001", "T-CAT-002", "T-CAT-003", "T-CAT-004", "T-CAT-005",
	"T-CAT-006", "T-CAT-007",
	"T-NAM-001", "T-NAM-002", "T-NAM-003", "T-NAM-004", "T-NAM-005",
	"T-NAM-006", "T-NAM-007",
	"T-EXM-001", "T-EXM-002", "T-EXM-003", "T-EXM-004",
	"T-LOG-001", "T-LOG-002", "T-LOG-003", "T-LOG-004",
}
