// OSIRIS JSON SDK - osirisjson validate command.
//
// runValidate parses the validate flags, expands inputs, validates each
// input with one shared [validation.Engine] and hands the results to
// the text or json formatter. Each input yields one result: a report
// when the engine reached the validation stage, or an operational error
// when it did not (unreadable input, malformed JSON, cancellation).

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"go.osirisjson.org/sdk/internal/location"
	"go.osirisjson.org/sdk/validation"
)

const validateUsage = `Usage: osirisjson validate [flags] [input ...]

Validate OSIRIS JSON documents.

Inputs:
  <file>    validate a file
  <dir>     validate the *.json files directly inside a directory
  -         read one document from standard input (the default when
            no input is given and standard input is not a terminal)

Flags:
  --profile basic|default|strict    validation profile (default "default")
  --format text|json                output format (default "text")
  --color always|never|auto         color text output (default "auto")
  --verbose                         show line, column and document excerpt
                                    of each diagnostic (text format)
  --schema-version X.Y.Z            select the schema by this version
  --schema X.Y.Z|path               a version, as --schema-version, or a
                                    local schema file replacing the
                                    embedded one (results not canonical)
  -h, --help                        show this help
  -v, --version                     show the version

Exit status:
  0 conforms, 1 error diagnostics, 2 not validated or usage error.

Examples:
  osirisjson validate snapshot.json
  osirisjson validate --profile basic --format json ./exports/
  osirisjson validate --verbose --schema ./draft/osiris.schema.json snapshot.json
  cat snapshot.json | osirisjson validate -
`

func writeValidateUsage(w io.Writer) { printf(w, "%s", validateUsage) }

func writeVersion(w io.Writer) {
	printf(w, "osirisjson %s\n", validation.EngineVersion)
}

// printf writes to a result or diagnostic stream. A failed write to
// either stream cannot be reported anywhere more useful, so the error
// is dropped; the exit status still reflects the validation outcome.
func printf(w io.Writer, format string, a ...any) {
	_, _ = fmt.Fprintf(w, format, a...)
}

// config holds the parsed validate command line.
type config struct {
	profile       validation.Profile
	format        string
	color         string // always, never or auto
	verbose       bool
	schemaVersion string
	schemaFile    string // local schema path, or empty
	inputs        []string
}

// Color modes.
const (
	colorAlways = "always"
	colorNever  = "never"
	colorAuto   = "auto"
)

// Operational error kinds reported in results.
const (
	kindFileNotFound   = "file_not_found"
	kindReadError      = "read_error"
	kindInvalidJSON    = "invalid_json"
	kindNoInputs       = "no_inputs"
	kindBudgetExceeded = "budget_exceeded"
	kindCancelled      = "cancelled"
	kindInternal       = "internal_error"
)

// An opError explains why an input produced no report.
type opError struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// A result is the outcome for one input. Exactly one of report and
// opErr is set.
type result struct {
	file   string // slash-separated path, or "-" for standard input
	report *validation.Report
	opErr  *opError
	data   []byte // input bytes, kept only for --verbose
}

// Result statuses, in the json envelope "status" member.
const (
	statusSuccess     = "success"
	statusInvalid     = "validation_error"
	statusIncomplete  = "incomplete"
	statusOperational = "operational_error"
)

// status classifies a result. A report with error diagnostics is
// invalid even if incomplete, because more levels cannot clear an
// error. A report without errors that is not complete has no verdict.
func (r result) status() string {
	switch {
	case r.opErr != nil:
		return statusOperational
	case r.report.Counts.Errors > 0:
		return statusInvalid
	case !r.report.Complete:
		return statusIncomplete
	}
	return statusSuccess
}

func (r result) exitCode() int {
	switch r.status() {
	case statusSuccess:
		return exitOK
	case statusInvalid:
		return exitInvalid
	}
	return exitOperational
}

func runValidate(ctx context.Context, args []string, e env) int {
	stdout, stderr := e.stdout, e.stderr
	cfg, act, err := parseFlags(args)
	switch {
	case act == earlyHelp:
		writeValidateUsage(stdout)
		return exitOK
	case act == earlyVersion:
		writeVersion(stdout)
		return exitOK
	case err != nil:
		printf(stderr, "osirisjson: %v\nrun \"osirisjson validate --help\" for usage\n", err)
		return exitOperational
	}
	if len(cfg.inputs) == 0 {
		if e.stdinTTY {
			printf(stderr, "osirisjson: no input given and standard input "+
				"is a terminal\nrun \"osirisjson validate --help\" for usage\n")
			return exitOperational
		}
		cfg.inputs = []string{"-"}
	}

	eng, err := newEngine(cfg)
	if err != nil {
		printf(stderr, "osirisjson: %v\n", err)
		return exitOperational
	}
	results := validateAll(ctx, eng, cfg, e.stdin)

	if cfg.format == "json" {
		err = writeJSON(stdout, eng, cfg.profile, results)
	} else {
		tf := textFormat{verbose: cfg.verbose,
			color: useColor(cfg.color, e)}
		err = writeText(stdout, stderr, eng, tf, results)
	}
	if err != nil {
		printf(stderr, "osirisjson: write output: %v\n", err)
		return exitOperational
	}
	code := exitOK
	for _, r := range results {
		code = max(code, r.exitCode())
	}
	return code
}

// newEngine builds the validation engine, with the local schema named
// by --schema when given.
func newEngine(cfg config) (*validation.Engine, error) {
	var ecfg validation.Config
	if cfg.schemaFile != "" {
		data, err := os.ReadFile(cfg.schemaFile)
		if err != nil {
			return nil, fmt.Errorf("--schema: %s", readError(err).Message)
		}
		ecfg.LocalSchema = &validation.LocalSchema{
			Data: data, Source: filepath.ToSlash(cfg.schemaFile)}
	}
	return validation.New(ecfg)
}

// validateAll validates every input in output order.
func validateAll(ctx context.Context, eng *validation.Engine, cfg config, stdin io.Reader) []result {
	opts := validation.Options{
		Profile:    cfg.profile,
		SchemaHint: cfg.schemaVersion,
	}
	var results []result
	for _, in := range expandInputs(cfg.inputs, ".json") {
		if in.opErr != nil {
			results = append(results, result{file: in.file, opErr: in.opErr})
			continue
		}
		r := validateInput(ctx, eng, in.file, in.path, stdin, opts)
		if !cfg.verbose {
			r.data = nil
		}
		results = append(results, r)
	}
	return results
}

// useColor resolves the --color mode for standard output.
func useColor(mode string, e env) bool {
	switch mode {
	case colorAlways:
		return true
	case colorNever:
		return false
	}
	return e.stdoutTTY && e.getenv("NO_COLOR") == "" &&
		e.getenv("TERM") != "dumb"
}

// An early action replaces validation.
type early int

const (
	earlyNone early = iota
	earlyHelp
	earlyVersion
)

// semverValue matches a --schema value that is a version, not a path.
var semverValue = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// parseFlags parses the validate arguments. Flags and inputs may be
// interleaved; "--" ends flag parsing. early is set when --help or
// --version was given.
func parseFlags(args []string) (cfg config, act early, err error) {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	profile := fs.String("profile", string(validation.ProfileDefault), "")
	format := fs.String("format", "text", "")
	color := fs.String("color", colorAuto, "")
	verbose := fs.Bool("verbose", false, "")
	schemaVersion := fs.String("schema-version", "", "")
	schemaArg := fs.String("schema", "", "")
	version := fs.Bool("version", false, "")
	fs.BoolVar(version, "v", false, "")
	cfg.inputs, err = parseInterleaved(fs, args)
	if errors.Is(err, flag.ErrHelp) {
		return cfg, earlyHelp, nil
	}
	if err != nil {
		return cfg, earlyNone, err
	}
	if *version {
		return cfg, earlyVersion, nil
	}

	cfg.profile = validation.Profile(*profile)
	cfg.format, cfg.color = *format, *color
	cfg.verbose = *verbose
	cfg.schemaVersion = *schemaVersion
	if err := checkChoice("--profile", *profile, "basic, default or strict",
		string(validation.ProfileBasic), string(validation.ProfileDefault),
		string(validation.ProfileStrict)); err != nil {
		return cfg, earlyNone, err
	}
	if err := checkChoice("--format", *format, "text or json",
		"text", "json"); err != nil {
		return cfg, earlyNone, err
	}
	if err := checkChoice("--color", *color, "always, never or auto",
		colorAlways, colorNever, colorAuto); err != nil {
		return cfg, earlyNone, err
	}
	if err := cfg.setSchema(*schemaArg); err != nil {
		return cfg, earlyNone, err
	}
	if i := slices.Index(cfg.inputs, "-"); i >= 0 &&
		slices.Contains(cfg.inputs[i+1:], "-") {
		return cfg, earlyNone, errors.New(`standard input "-" given more than once`)
	}
	return cfg, earlyNone, nil
}

// parseInterleaved parses args with fs, allowing flags and inputs to
// be interleaved, and returns the inputs. "--" ends flag parsing.
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var inputs []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		// Parse stops at the first input or after "--"; after "--"
		// every remaining argument is an input.
		if used := len(args) - len(rest); used > 0 && args[used-1] == "--" {
			return append(inputs, rest...), nil
		}
		if len(rest) == 0 {
			break
		}
		inputs = append(inputs, rest[0])
		args = rest[1:]
	}
	return inputs, nil
}

// checkChoice reports an error unless value is one of allowed. want
// lists the allowed values for the message.
func checkChoice(name, value, want string, allowed ...string) error {
	if slices.Contains(allowed, value) {
		return nil
	}
	return fmt.Errorf("invalid %s %q: want %s", name, value, want)
}

// setSchema applies the --schema value: a SemVer value is a version
// hint like --schema-version, any other value names a local schema
// file.
func (cfg *config) setSchema(arg string) error {
	switch {
	case arg == "":
	case semverValue.MatchString(arg):
		if cfg.schemaVersion != "" && cfg.schemaVersion != arg {
			return errors.New(
				"--schema and --schema-version name different versions")
		}
		cfg.schemaVersion = arg
	default:
		cfg.schemaFile = arg
	}
	return nil
}

// An input is one document source after directory expansion.
type input struct {
	file  string // display path: slash-separated, or "-"
	path  string // operating system path to read; empty for "-"
	opErr *opError
}

// expandInputs turns command line inputs into document sources. A
// directory expands to the files directly inside it whose names end in
// ext. Files
// are ordered by display path and standard input comes last, so the
// output order does not depend on argument or directory order.
func expandInputs(args []string, ext string) []input {
	var files []input
	stdin := false
	for _, arg := range args {
		if arg == "-" {
			stdin = true
			continue
		}
		files = append(files, expandArg(arg, ext)...)
	}
	sort.SliceStable(files, func(i, j int) bool {
		return files[i].file < files[j].file
	})
	if stdin {
		files = append(files, input{file: "-"})
	}
	return files
}

// expandArg turns one file or directory argument into document
// sources, see expandInputs.
func expandArg(arg, ext string) []input {
	display := filepath.ToSlash(arg)
	fi, err := os.Stat(arg)
	if err != nil {
		return []input{{file: display, opErr: readError(err)}}
	}
	if !fi.IsDir() {
		return []input{{file: display, path: arg}}
	}
	entries, err := os.ReadDir(arg)
	if err != nil {
		return []input{{file: display, opErr: readError(err)}}
	}
	var files []input
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ext) {
			continue
		}
		p := filepath.Join(arg, e.Name())
		files = append(files, input{file: filepath.ToSlash(p), path: p})
	}
	// An empty directory must not pass silently in CI.
	if len(files) == 0 {
		return []input{{file: display, opErr: &opError{
			Kind:    kindNoInputs,
			Message: "directory contains no " + ext + " files",
		}}}
	}
	return files
}

// validateInput reads one input and validates it.
func validateInput(ctx context.Context, eng *validation.Engine, file, path string, stdin io.Reader, opts validation.Options) result {
	var data []byte
	var err error
	if path == "" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return result{file: file, opErr: readError(err)}
	}
	rep, err := eng.Validate(ctx, data, opts)
	if err != nil {
		return result{file: file, opErr: validateError(data, err)}
	}
	return result{file: file, report: &rep, data: data}
}

func readError(err error) *opError {
	if errors.Is(err, os.ErrNotExist) {
		return &opError{Kind: kindFileNotFound, Message: "file not found"}
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return &opError{Kind: kindReadError, Message: "cannot read input: " + err.Error()}
}

// validateError maps an engine error, which means no verdict, to an
// operational error. Syntax errors gain a 1-based line and column; the
// column counts bytes.
func validateError(data []byte, err error) *opError {
	var se *validation.SyntaxError
	switch {
	case errors.As(err, &se):
		line, col := location.LineColumn(data, int(se.Offset))
		return &opError{Kind: kindInvalidJSON, Message: fmt.Sprintf(
			"%s (line %d, column %d)",
			strings.TrimPrefix(err.Error(), "validation: "), line, col)}
	case errors.Is(err, validation.ErrBudgetExceeded):
		return &opError{Kind: kindBudgetExceeded,
			Message: "validation exceeded its evaluation budget"}
	case errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):
		return &opError{Kind: kindCancelled, Message: "validation cancelled"}
	}
	return &opError{Kind: kindInternal, Message: err.Error()}
}
