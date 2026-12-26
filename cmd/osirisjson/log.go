// OSIRIS JSON SDK - osirisjson log validate command.
//
// runLog dispatches the log subcommands. runLogValidate parses the
// flags, expands inputs as validate does, checks each log with one
// shared [logvalidation.Validator] and hands the results to the text or
// json formatter. A log is read as a stream; only --verbose keeps it in
// memory, for the excerpts.

package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"slices"
	"strings"

	"go.osirisjson.org/sdk/logvalidation"
)

const logUsage = `Usage: osirisjson log <command> [flags] [input ...]

Validate the operational logs of OSIRIS JSON Producers, offline.

Commands:
  validate  check the lines and records of a log against the log contract

Run "osirisjson log <command> --help" for the flags of a command.
`

const logValidateUsage = `Usage: osirisjson log validate [flags] [input ...]

Validate operational logs of OSIRIS JSON Producers: JSON Lines, one
record per line, as written in JSON mode.

Inputs:
  <file>    validate a file
  <dir>     validate the *.jsonl files directly inside a directory
  -         read one log from standard input (the default when no input
            is given and standard input is not a terminal)

Each record is checked on its own. The order of events and missing
lifecycle events are not reported, because a log can be filtered by
severity. A log without records conforms; the output shows the number
of records.

Flags:
  --format text|json                output format (default "text")
  --color always|never|auto         color text output (default "auto")
  --verbose                         show an excerpt of the log for each
                                    finding (text format)
  -h, --help                        show this help
  -v, --version                     show the version

Exit status:
  0 conforms, 1 error findings, 2 not validated or usage error.

Examples:
  osirisjson log validate run.jsonl
  osirisjson log validate --format json ./logs/
`

// logExt is the file name extension of the logs in a directory.
const logExt = ".jsonl"

// kindLineTooLong is the operational error kind of a line over the
// length limit.
const kindLineTooLong = "line_too_long"

// logConfig holds the parsed log validate command line.
type logConfig struct {
	format  string
	color   string
	verbose bool
	inputs  []string
}

// A logResult is the outcome for one log. Exactly one of report and
// opErr is set.
type logResult struct {
	file   string // slash-separated path, or "-" for standard input
	report *logvalidation.Report
	opErr  *opError
	data   []byte // the log, kept only for --verbose
}

func (r logResult) status() string {
	switch {
	case r.opErr != nil:
		return statusOperational
	case !r.report.Conforms:
		return statusInvalid
	}
	return statusSuccess
}

func runLog(ctx context.Context, args []string, e env) int {
	if len(args) == 0 {
		printf(e.stderr, "%s", logUsage)
		return exitOperational
	}
	switch args[0] {
	case "-h", "-help", "--help", "help":
		printf(e.stdout, "%s", logUsage)
		return exitOK
	case "-v", "-version", "--version", "version":
		writeVersion(e.stdout)
		return exitOK
	case "validate":
		return runLogValidate(ctx, args[1:], e)
	}
	printf(e.stderr, "osirisjson: unknown log command %q; "+
		"run \"osirisjson log --help\" for usage\n", args[0])
	return exitOperational
}

func runLogValidate(ctx context.Context, args []string, e env) int {
	const seeHelp = "run \"osirisjson log validate --help\" for usage\n"
	cfg, act, err := parseLogFlags(args)
	switch {
	case act == earlyHelp:
		printf(e.stdout, "%s", logValidateUsage)
		return exitOK
	case act == earlyVersion:
		writeVersion(e.stdout)
		return exitOK
	case err != nil:
		printf(e.stderr, "osirisjson: %v\n%s", err, seeHelp)
		return exitOperational
	}
	if len(cfg.inputs) == 0 {
		if e.stdinTTY {
			printf(e.stderr, "osirisjson: no input given and standard "+
				"input is a terminal\n%s", seeHelp)
			return exitOperational
		}
		cfg.inputs = []string{"-"}
	}
	v, err := logvalidation.New()
	if err != nil {
		printf(e.stderr, "osirisjson: %v\n", err)
		return exitOperational
	}

	var results []logResult
	code := exitOK
	for _, in := range expandInputs(cfg.inputs, logExt) {
		r := logResult{file: in.file, opErr: in.opErr}
		if in.opErr == nil {
			r = validateLog(ctx, v, in, e.stdin, cfg.verbose)
		}
		results = append(results, r)
		code = max(code, exitCodeOf(r.status()))
	}
	if cfg.format == "json" {
		err = writeLogJSON(e.stdout, v, results)
	} else {
		tf := textFormat{verbose: cfg.verbose, color: useColor(cfg.color, e)}
		err = writeLogText(e.stdout, e.stderr, v, tf, results)
	}
	if err != nil {
		printf(e.stderr, "osirisjson: write output: %v\n", err)
		return exitOperational
	}
	return code
}

// parseLogFlags parses the log validate arguments. Flags and inputs may
// be interleaved; "--" ends flag parsing.
func parseLogFlags(args []string) (cfg logConfig, act early, err error) {
	fs := flag.NewFlagSet("log validate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&cfg.format, "format", "text", "")
	fs.StringVar(&cfg.color, "color", colorAuto, "")
	fs.BoolVar(&cfg.verbose, "verbose", false, "")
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
	if err := checkChoice("--format", cfg.format, "text or json",
		"text", "json"); err != nil {
		return cfg, earlyNone, err
	}
	if err := checkChoice("--color", cfg.color, "always, never or auto",
		colorAlways, colorNever, colorAuto); err != nil {
		return cfg, earlyNone, err
	}
	if i := slices.Index(cfg.inputs, "-"); i >= 0 &&
		slices.Contains(cfg.inputs[i+1:], "-") {
		return cfg, earlyNone, errors.New(`standard input "-" given more than once`)
	}
	return cfg, earlyNone, nil
}

// validateLog reads and checks one log, keeping its bytes when keep is
// set.
func validateLog(ctx context.Context, v *logvalidation.Validator, in input, stdin io.Reader, keep bool) logResult {
	r := stdin
	if in.path != "" {
		f, err := os.Open(in.path)
		if err != nil {
			return logResult{file: in.file, opErr: readError(err)}
		}
		defer func() { _ = f.Close() }() // only read from
		r = f
	}
	var data bytes.Buffer
	if keep {
		r = io.TeeReader(r, &data)
	}
	rep, err := v.Validate(ctx, r, logvalidation.Options{})
	if err != nil {
		return logResult{file: in.file, opErr: logError(err)}
	}
	return logResult{file: in.file, report: &rep, data: data.Bytes()}
}

// logError maps a validator error, which means no verdict, to an
// operational error.
func logError(err error) *opError {
	msg := strings.TrimPrefix(err.Error(), "logvalidation: ")
	switch {
	case errors.Is(err, logvalidation.ErrLineTooLong):
		return &opError{Kind: kindLineTooLong, Message: msg}
	case errors.Is(err, logvalidation.ErrBudgetExceeded):
		return &opError{Kind: kindBudgetExceeded, Message: msg}
	case errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):
		return &opError{Kind: kindCancelled, Message: "validation cancelled"}
	}
	return readError(err)
}
