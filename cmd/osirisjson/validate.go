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
	"sort"
	"strings"

	"go.osirisjson.org/sdk/internal/location"
	"go.osirisjson.org/sdk/validation"
)

const usage = `Usage: osirisjson validate [flags] [input ...]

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

func writeUsage(w io.Writer) { printf(w, "%s", usage) }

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
		writeUsage(stdout)
		return exitOK
	case act == earlyVersion:
		writeVersion(stdout)
		return exitOK
	case err != nil:
		printf(stderr, "osirisjson: %v\nrun \"osirisjson --help\" for usage\n", err)
		return exitOperational
	}
	if len(cfg.inputs) == 0 {
		if e.stdinTTY {
			printf(stderr, "osirisjson: no input given and standard input "+
				"is a terminal\nrun \"osirisjson --help\" for usage\n")
			return exitOperational
		}
		cfg.inputs = []string{"-"}
	}

	var ecfg validation.Config
	if cfg.schemaFile != "" {
		data, err := os.ReadFile(cfg.schemaFile)
		if err != nil {
			printf(stderr, "osirisjson: --schema: %s\n", readError(err).Message)
			return exitOperational
		}
		ecfg.LocalSchema = &validation.LocalSchema{
			Data: data, Source: filepath.ToSlash(cfg.schemaFile)}
	}
	eng, err := validation.New(ecfg)
	if err != nil {
		printf(stderr, "osirisjson: %v\n", err)
		return exitOperational
	}
	opts := validation.Options{
		Profile:    cfg.profile,
		SchemaHint: cfg.schemaVersion,
	}
	var results []result
	for _, in := range expandInputs(cfg.inputs) {
		if in.opErr != nil {
			results = append(results, result{file: in.file, opErr: in.opErr})
			continue
		}
		r := validateInput(ctx, eng, in.file, in.path, e.stdin, opts)
		if !cfg.verbose {
			r.data = nil
		}
		results = append(results, r)
	}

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
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return cfg, earlyHelp, nil
			}
			return cfg, earlyNone, err
		}
		rest := fs.Args()
		// Parse stops at the first input or after "--"; after "--"
		// every remaining argument is an input.
		if used := len(args) - len(rest); used > 0 && args[used-1] == "--" {
			cfg.inputs = append(cfg.inputs, rest...)
			break
		}
		if len(rest) == 0 {
			break
		}
		cfg.inputs = append(cfg.inputs, rest[0])
		args = rest[1:]
	}

	if *version {
		return cfg, earlyVersion, nil
	}

	switch p := validation.Profile(*profile); p {
	case validation.ProfileBasic, validation.ProfileDefault,
		validation.ProfileStrict:
		cfg.profile = p
	default:
		return cfg, earlyNone, fmt.Errorf("invalid --profile %q: "+
			"want basic, default or strict", *profile)
	}
	switch *format {
	case "text", "json":
		cfg.format = *format
	default:
		return cfg, earlyNone, fmt.Errorf("invalid --format %q: "+
			"want text or json", *format)
	}
	switch *color {
	case colorAlways, colorNever, colorAuto:
		cfg.color = *color
	default:
		return cfg, earlyNone, fmt.Errorf("invalid --color %q: "+
			"want always, never or auto", *color)
	}
	cfg.verbose = *verbose
	cfg.schemaVersion = *schemaVersion
	switch {
	case *schemaArg == "":
	case semverValue.MatchString(*schemaArg):
		if cfg.schemaVersion != "" && cfg.schemaVersion != *schemaArg {
			return cfg, earlyNone, errors.New(
				"--schema and --schema-version name different versions")
		}
		cfg.schemaVersion = *schemaArg
	default:
		cfg.schemaFile = *schemaArg
	}
	stdinCount := 0
	for _, in := range cfg.inputs {
		if in == "-" {
			stdinCount++
		}
	}
	if stdinCount > 1 {
		return cfg, earlyNone, errors.New(`standard input "-" given more than once`)
	}
	return cfg, earlyNone, nil
}

// An input is one document source after directory expansion.
type input struct {
	file  string // display path: slash-separated, or "-"
	path  string // operating system path to read; empty for "-"
	opErr *opError
}

// expandInputs turns command line inputs into document sources. A
// directory expands to the "*.json" files directly inside it. Files
// are ordered by display path and standard input comes last, so the
// output order does not depend on argument or directory order.
func expandInputs(args []string) []input {
	var files []input
	stdin := false
	for _, arg := range args {
		if arg == "-" {
			stdin = true
			continue
		}
		display := filepath.ToSlash(arg)
		fi, err := os.Stat(arg)
		if err != nil {
			files = append(files, input{file: display, opErr: readError(err)})
			continue
		}
		if !fi.IsDir() {
			files = append(files, input{file: display, path: arg})
			continue
		}
		entries, err := os.ReadDir(arg)
		if err != nil {
			files = append(files, input{file: display, opErr: readError(err)})
			continue
		}
		n := 0
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			p := filepath.Join(arg, e.Name())
			files = append(files, input{file: filepath.ToSlash(p), path: p})
			n++
		}
		// An empty directory must not pass silently in CI.
		if n == 0 {
			files = append(files, input{file: display, opErr: &opError{
				Kind:    kindNoInputs,
				Message: "directory contains no .json files",
			}})
		}
	}
	sort.SliceStable(files, func(i, j int) bool {
		return files[i].file < files[j].file
	})
	if stdin {
		files = append(files, input{file: "-"})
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
