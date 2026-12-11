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
//	osirisjson --version
//	osirisjson --help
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
	code := run(ctx, os.Args[1:], os.Stdin, stdinIsTerminal(),
		os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// stdinIsTerminal reports whether standard input is a character
// device, in which case it is not read implicitly.
func stdinIsTerminal() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// run executes the command line args and returns the exit status.
func run(ctx context.Context, args []string, stdin io.Reader, stdinTTY bool, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeUsage(stderr)
		return exitOperational
	}
	switch args[0] {
	case "-h", "-help", "--help", "help":
		writeUsage(stdout)
		return exitOK
	case "-version", "--version", "version":
		writeVersion(stdout)
		return exitOK
	case "validate":
		return runValidate(ctx, args[1:], stdin, stdinTTY, stdout, stderr)
	}
	printf(stderr, "osirisjson: unknown command %q; "+
		"run \"osirisjson --help\" for usage\n", args[0])
	return exitOperational
}
