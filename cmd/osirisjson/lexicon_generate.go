// OSIRIS JSON SDK - osirisjson lexicon generate command.
//
// runLexiconGenerate checks a whole OSIRIS JSON Lexicon root and builds
// the files derived from its sources (see [lexicon.Checker.Generate]).
// Without --check it writes the files that are missing or differ; with
// --check it writes nothing and reports them, so CI can detect drift.
//
// The root is reserved for generated JSON files. A JSON file there that
// the command does not generate is reported as unexpected and fails
// both forms, so a run that succeeds is always followed by a --check
// that succeeds; the command never deletes a file.
//
// The report is JSON unless --format text is given. validate and
// lexicon check default to text.
//
// Each file is written to a temporary file in the root and renamed, so
// an interrupted run leaves whole files, old or new.

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.osirisjson.org/sdk/internal/lexicon"
	"go.osirisjson.org/sdk/internal/schema"
)

const lexiconGenerateUsage = `Usage: osirisjson lexicon generate [flags] [root]

Generate the files at the root of an OSIRIS JSON Lexicon from its
sources, offline. The root, such as lexicon/v1.1, holds resources/ and
naming/ or log/; the default is the current directory.

Files:
  registry.json                  every type definition with its profile
  resources.json                 index of the resource types
  properties.json                index of the property definitions and
                                 declarations, at any depth
  osiris.lexicon.schema.json     schema of registry.json
  osiris.properties.schema.json  schema of properties.json
  osiris.log.schema.json         schema of one operational log record
connections.json and groups.json are not generated: the sources define
no connection or group types yet.

The sources are checked first, as by "osirisjson lexicon check"; with
an error finding nothing is generated. Only files that are missing or
differ are written. Any other JSON file at the root is reported as
unexpected and is not deleted.

Flags:
  --check                      write nothing; report files that are
                               missing, changed or unexpected
  --format text|json           output format (default "json")
  --color always|never|auto    color text output (default "auto")
  --verbose                    show line, column and source excerpt of
                               each finding (text format)
  -h, --help                   show this help
  -v, --version                show the version

Exit status:
  0 files are up to date, 1 error findings, drift (--check) or
  unexpected files, 2 not generated or usage error.

Examples:
  osirisjson lexicon generate lexicon/v1.1
  osirisjson lexicon generate --check lexicon/v1.1
  osirisjson lexicon generate --check --format text lexicon/v1.1
`

// kindWriteError is the operational error kind of a generated file
// that could not be written.
const kindWriteError = "write_error"

// States of a file at the OSIRIS JSON Lexicon root.
const (
	stateWritten    = "written"    // written by this run
	stateUnchanged  = "unchanged"  // already up to date
	stateMissing    = "missing"    // --check: does not exist
	stateChanged    = "changed"    // --check: differs
	stateUnexpected = "unexpected" // JSON file that is not generated
)

// A generatedFile is the state of one file at the OSIRIS JSON Lexicon
// root.
type generatedFile struct {
	name   string
	state  string
	sha256 string // of the generated content, "" if unexpected
}

// A generateResult is the outcome of one lexicon generate run. files
// is nil when the sources have error findings.
type generateResult struct {
	*lexiconResult
	check bool
	files []generatedFile
}

// count returns the number of files in state.
func (r *generateResult) count(state string) int {
	n := 0
	for _, f := range r.files {
		if f.state == state {
			n++
		}
	}
	return n
}

// status is invalid when the sources have errors or the root does not
// hold exactly the generated files.
func (r *generateResult) status() string {
	s := r.lexiconResult.status()
	if s == statusSuccess && r.count(stateMissing)+r.count(stateChanged)+
		r.count(stateUnexpected) > 0 {
		return statusInvalid
	}
	return s
}

// generateConfig holds the parsed lexicon generate command line.
type generateConfig struct {
	check   bool
	format  string
	color   string
	verbose bool
	root    string
}

func runLexiconGenerate(ctx context.Context, args []string, e env) int {
	cfg, act, err := parseGenerateFlags(args)
	switch {
	case act == earlyHelp:
		printf(e.stdout, "%s", lexiconGenerateUsage)
		return exitOK
	case act == earlyVersion:
		writeVersion(e.stdout)
		return exitOK
	case err != nil:
		printf(e.stderr, "osirisjson: %v\nrun \"osirisjson lexicon "+
			"generate --help\" for usage\n", err)
		return exitOperational
	}
	res := generateLexicon(ctx, cfg)
	if cfg.format == "json" {
		err = writeGenerateJSON(e.stdout, res)
	} else {
		tf := textFormat{verbose: cfg.verbose, color: useColor(cfg.color, e)}
		err = writeGenerateText(e.stdout, e.stderr, tf, res)
	}
	if err != nil {
		printf(e.stderr, "osirisjson: write output: %v\n", err)
		return exitOperational
	}
	return exitCodeOf(res.status())
}

// parseGenerateFlags parses the lexicon generate arguments.
func parseGenerateFlags(args []string) (cfg generateConfig, act early, err error) {
	fset := flag.NewFlagSet("lexicon generate", flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	fset.BoolVar(&cfg.check, "check", false, "")
	fset.StringVar(&cfg.format, "format", "json", "")
	fset.StringVar(&cfg.color, "color", colorAuto, "")
	fset.BoolVar(&cfg.verbose, "verbose", false, "")
	version := fset.Bool("version", false, "")
	fset.BoolVar(version, "v", false, "")
	paths, err := parseInterleaved(fset, args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return cfg, earlyHelp, nil
	case err != nil:
		return cfg, earlyNone, err
	case *version:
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
	cfg.root = "."
	switch {
	case len(paths) > 1:
		return cfg, earlyNone, errors.New("lexicon generate takes one OSIRIS JSON Lexicon root")
	case len(paths) == 1 && paths[0] == "-":
		return cfg, earlyNone, errors.New(
			"lexicon generate reads an OSIRIS JSON Lexicon root, not standard input")
	case len(paths) == 1:
		cfg.root = paths[0]
	}
	return cfg, earlyNone, nil
}

// generateLexicon runs the generation described by cfg.
func generateLexicon(ctx context.Context, cfg generateConfig) *generateResult {
	res := &generateResult{check: cfg.check, lexiconResult: &lexiconResult{
		mode: modeDocumented, paths: []string{filepath.ToSlash(cfg.root)},
		sources: make(map[string][]byte)}}
	root, sc, opErr := resolveScope([]string{cfg.root})
	if opErr == nil && !sc.all {
		opErr = &opError{Kind: kindNotASource, Message: res.paths[0] +
			": not an OSIRIS JSON Lexicon root; the files are generated from the whole " +
			"tree at " + filepath.ToSlash(root)}
	}
	if opErr != nil {
		res.opErr = opErr
		return res
	}
	res.root = filepath.ToSlash(root)
	checker, opErr := newLexiconChecker(root, res.lexiconResult)
	if opErr != nil {
		res.opErr = opErr
		return res
	}
	artifacts, findings, err := checker.Generate(ctx, os.DirFS(root), schema.Limits{})
	if err != nil {
		res.opErr = checkError(err)
		return res
	}
	res.findings = findings
	if artifacts != nil {
		res.files, res.opErr = syncArtifacts(ctx, root, artifacts, cfg.check)
	}
	return res
}

// syncArtifacts compares the artifacts with the files in root and,
// unless check is set, writes those that are missing or differ. It
// returns the state of every artifact and unexpected file, by name.
func syncArtifacts(ctx context.Context, root string, artifacts []lexicon.Artifact, check bool) ([]generatedFile, *opError) {
	expected := make(map[string]bool)
	var files []generatedFile
	for _, a := range artifacts {
		expected[a.Name] = true
		sum := sha256.Sum256(a.Data)
		f := generatedFile{name: a.Name, state: stateUnchanged,
			sha256: hex.EncodeToString(sum[:])}
		p := filepath.Join(root, a.Name)
		fi, err := os.Lstat(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			f.state = stateMissing
		case err != nil:
			return nil, fileError(p, err)
		case !fi.Mode().IsRegular():
			return nil, &opError{Kind: kindReadError, Message: filepath.ToSlash(p) +
				": exists and is not a regular file"}
		default:
			old, err := os.ReadFile(p)
			if err != nil {
				return nil, fileError(p, err)
			}
			if !bytes.Equal(old, a.Data) {
				f.state = stateChanged
			}
		}
		files = append(files, f)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fileError(root, err)
	}
	for _, e := range entries {
		if !e.IsDir() && !expected[e.Name()] &&
			strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			files = append(files, generatedFile{name: e.Name(),
				state: stateUnexpected})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	if check {
		return files, nil
	}
	data := make(map[string][]byte)
	for _, a := range artifacts {
		data[a.Name] = a.Data
	}
	for i, f := range files {
		if f.state != stateMissing && f.state != stateChanged {
			continue
		}
		if ctx.Err() != nil {
			return nil, checkError(ctx.Err())
		}
		if err := replaceFile(filepath.Join(root, f.name), data[f.name]); err != nil {
			return nil, &opError{Kind: kindWriteError, Message: fmt.Sprintf(
				"cannot write %s: %v", filepath.ToSlash(filepath.Join(root,
					f.name)), pathCause(err))}
		}
		files[i].state = stateWritten
	}
	return files, nil
}

// replaceFile writes data to a temporary file beside p and renames it
// to p. An existing file keeps its permissions.
func replaceFile(p string, data []byte) (err error) {
	perm := fs.FileMode(0o644)
	if fi, err := os.Stat(p); err == nil {
		perm = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".osirisjson-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp.Name(), perm); err != nil {
		return err
	}
	err = os.Rename(tmp.Name(), p)
	return err
}

// fileError describes a failure to read p.
func fileError(p string, err error) *opError {
	return &opError{Kind: kindReadError, Message: fmt.Sprintf(
		"cannot read %s: %v", filepath.ToSlash(p), pathCause(err))}
}

// pathCause returns the cause of a path error without its path, which
// can name a temporary file.
func pathCause(err error) error {
	var pe *fs.PathError
	var le *os.LinkError
	switch {
	case errors.As(err, &pe):
		return pe.Err
	case errors.As(err, &le):
		return le.Err
	}
	return err
}
