// osirisjson validates OSIRIS JSON documents.
//
// It reads documents from files, directories or standard input, checks
// each one with the OSIRIS JSON validation engine of this SDK and print
// one result per input. Validation runs offline against the schema and
// diagnostic code registry embedded in the binary; the input is never
// modified and no schema named by a document is fetched.
//
// Usage:
//
//	osirisjson validate [flags] [input ...]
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
//		strict runs Levels 1, 2 and 3. Level 3 has no rules in this
//		release, so strict reaches the same verdict as default and
//		notes that Level 3 ran no checks. The default is default.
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
	}
	printf(e.stderr, "osirisjson: unknown command %q; "+
		"run \"osirisjson --help\" for usage\n", args[0])
	return exitOperational
}
