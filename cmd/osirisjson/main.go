// osirisjson validates OSIRIS JSON documents and the operational logs of
// OSIRIS JSON Producers, checks OSIRIS JSON Lexicon sources and generates
// the files derived from them.
//
// The validate command reads documents from files, directories or
// standard input, checks each one with the OSIRIS JSON validation
// engine of this SDK and prints one result per input. Validation runs offline against the schema and
// diagnostic code registry embedded in the binary; the input is never
// modified and no schema named by a document is fetched.
//
// Usage:
//
//	osirisjson validate [flags] [input ...]
//	osirisjson log validate [flags] [input ...]
//	osirisjson lexicon check [flags] [path ...]
//	osirisjson lexicon generate [flags] [root]
//	osirisjson --version | -v
//	osirisjson --help | -h
//
// An input is a file, a directory or "-" for standard input.
// A directory contributes the regular files directly inside it whose
// names end in ".json", without descending into subdirectories.
// Files are validated in lexicographic order of their slash-separated
// paths; standard input comes last. With no input, standard input is
// read unless it is a terminal.
//
// The flags are:
//
//	--profile basic|default|strict
//		Validation levels a document must pass. basic runs Level 1
//		(structural), default runs Levels 1 and 2 (semantic) and
//		strict runs Levels 1, 2 and 3. Level 3 compares resources
//		with the OSIRIS JSON Lexicon and reports only warnings and
//		info, so strict reaches the same verdict and exit status as
//		default. The default is default.
//	--format text|json
//		Output format. text is for people. json prints one JSON object
//		per input: indented for a single input, one object per line
//		(NDJSON) for several. The default is text.
//	--schema-version MAJOR.MINOR.PATCH
//		Select the schema by this version in place of the document's
//		"$schema" and "version" members.
//	--schema MAJOR.MINOR.PATCH|path
//		A version is the same as --schema-version. Any other value is
//		the path of a local schema file that replaces the embedded
//		OSIRIS JSON v1.0 schema, for example a draft or a mirrored
//		copy; write "./1.0.0" for a file named like a version. Results
//		name the local schema and are not canonical OSIRIS JSON
//		verdicts.
//	--color always|never|auto
//		Color text output. auto, the default, colors when standard
//		output is a terminal, the NO_COLOR environment variable is
//		empty and TERM is not "dumb".
//	--verbose
//		In text output, add the line and column of each diagnostic and
//		an excerpt of the document around it. Excerpts show document
//		content, which may include values that are sensitive.
//
// Results go to standard output. Operational problems, such as an
// unreadable file or malformed JSON, are reported on standard error in
// text format and inside the result object in json format.
//
// The exit status is the highest of the per-input statuses:
//
//	0  every input conforms; warnings and info findings are allowed
//	1  at least one input has an error diagnostic
//	2  an input could not be validated or reached no verdict, or the
//	   command line is invalid
//
// The log validate command checks the operational logs that OSIRIS JSON
// OSIRIS JSON Producers write in JSON mode, JSON Lines with one record
// per line, against the log contract of the OSIRIS JSON Lexicon. Each
// finding carries an L-* code. An input is a file, a directory, which
// contributes the files directly inside it whose names end in ".jsonl",
// or "-" for standard input. The order of events is not checked, and a
// log without records conforms.
//
// Its flags are --format, --color and --verbose, as for validate, and
// its exit status is 0 when every log conforms, 1 when at least one has
// a finding of severity error, and 2 when a log could not be checked or
// the command line is invalid.
//
// The lexicon check command checks the naming schemas, resource
// modules and operational log contract of an OSIRIS JSON Lexicon
// tree, such as lexicon/v1.1 of the OSIRIS JSON specification
// repository, before a contributor opens a pull request. It is
// read-only and offline. A path is the OSIRIS JSON Lexicon root, a
// category directory under resources/, naming/, log/ or one source
// file; the whole root is checked and the findings in the given paths
// are reported. A path the check never reads, such as a module directly
// under resources/, is not checked and exits with status 2. Example
// resources are checked against schema/v1.1/osiris.schema.json two
// levels above the root.
//
// Its flags are:
//
//	--mode documented|draft
//		documented, the default, checks property names and values
//		against the documented naming schemas and reports a value
//		that only matches the proposals as a warning. draft also
//		accepts the proposals.
//	--format text|json
//		Output format. json prints one indented JSON object.
//	--color always|never|auto
//		As for validate.
//	--verbose
//		In text output, add the line and column of each finding and
//		an excerpt of the source file around it.
//
// Its exit status is 0 when no error finding is reported, 1 when at
// least one is, and 2 when the sources could not be checked or the
// command line is invalid.
//
// The lexicon generate command writes the files at the root of a
// OSIRIS JSON Lexicon tree that are derived from its sources:
// registry.json, resources.json, properties.json and the schemas
// osiris.lexicon.schema.json, osiris.properties.schema.json and
// osiris.log.schema.json. It checks the sources first, in documented
// mode, and generates nothing when the check has an error finding. The
// same sources always give the same bytes. Only files that are missing
// or differ are written; another JSON file at the root is reported as
// unexpected and kept.
//
// Its flags are --format, --color and --verbose, as for lexicon check
// except that --format defaults to json, and:
//
//	--check
//		Write nothing and report the files that are missing, changed
//		or unexpected, to detect drift in CI.
//
// Its exit status is 0 when the files are up to date, 1 for error
// findings, drift or an unexpected file, and 2 when the files could not
// be generated or the command line is invalid.
package main

import (
	"context"
	"io"
	"os"
	"os/signal"
)

// Exit statuses.
const (
	exitOK          = 0 // every input conforms
	exitInvalid     = 1 // at least one error diagnostic
	exitOperational = 2 // no verdict for an input, or a usage error
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], env{
		stdin:     os.Stdin,
		stdinTTY:  isTerminal(os.Stdin),
		stdout:    os.Stdout,
		stdoutTTY: isTerminal(os.Stdout),
		stderr:    os.Stderr,
		getenv:    os.Getenv,
	})
	stop()
	os.Exit(code)
}

// An env is the process environment the command runs in.
type env struct {
	stdin     io.Reader
	stdinTTY  bool // standard input is a terminal: not read implicitly
	stdout    io.Writer
	stdoutTTY bool // standard output is a terminal: --color auto colors
	stderr    io.Writer
	getenv    func(string) string
}

const usage = `Usage: osirisjson <command> [flags] [argument ...]

Validate OSIRIS JSON documents and OSIRIS JSON Producer logs, and check
OSIRIS JSON Lexicon sources and generate the files derived from them,
offline.

Commands:
  validate          validate OSIRIS JSON documents
  log validate      validate operational logs of OSIRIS JSON Producers
  lexicon check     check OSIRIS JSON Lexicon sources
  lexicon generate  generate the files at the OSIRIS JSON Lexicon root

Run "osirisjson <command> --help" for the flags of a command.

Flags:
  -h, --help        show this help
  -v, --version     show the version
`

func writeUsage(w io.Writer) { printf(w, "%s", usage) }

// isTerminal reports whether f is a character device.
func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// run executes the command line args and returns the exit status.
func run(ctx context.Context, args []string, e env) int {
	if len(args) == 0 {
		writeUsage(e.stderr)
		return exitOperational
	}
	switch args[0] {
	case "-h", "-help", "--help", "help":
		writeUsage(e.stdout)
		return exitOK
	case "-v", "-version", "--version", "version":
		writeVersion(e.stdout)
		return exitOK
	case "validate":
		return runValidate(ctx, args[1:], e)
	case "log":
		return runLog(ctx, args[1:], e)
	case "lexicon":
		return runLexicon(ctx, args[1:], e)
	}
	printf(e.stderr, "osirisjson: unknown command %q; "+
		"run \"osirisjson --help\" for usage\n", args[0])
	return exitOperational
}
