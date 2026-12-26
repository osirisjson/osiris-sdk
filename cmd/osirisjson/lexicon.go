// OSIRIS JSON SDK - osirisjson lexicon check command.
//
// runLexicon dispatches the lexicon subcommands. runLexiconCheck
// parses the check flags, finds the OSIRIS JSON Lexicon root above the
// given paths, checks every source under it with the OSIRIS JSON
// Lexicon checker of this SDK and hands the findings in scope to the
// text or json formatter.
//
// The OSIRIS JSON Lexicon root is the nearest directory at or above a
// path that holds a resources/ directory and a naming/ or log/
// directory. The cross-file checks need the whole tree, so the root is
// always checked in full and the paths only select which findings are
// reported:
//
//	<root>                       every finding
//	<root>/resources             findings in every category
//	<root>/resources/<category>  findings in the category and in its
//	                             naming schema,
//	                             naming/resources.properties.<category>.json
//	<root>/naming, <root>/log    findings in that directory
//	<file>                       findings in that file
//
// Any other path is rejected before the check, with exit status 2: a
// file the check never reads, such as a module directly under
// resources/ or a README, a directory below a category, or a category
// directory without modules. Selecting it could otherwise pass without
// a single check. [lexicon.Sources] defines the files that are read.
//
// The example resources are checked against the OSIRIS JSON v1.1 core
// schema embedded in the SDK. While the SDK embeds none, because the
// schema is not published yet, it is read from
// schema/v1.1/osiris.schema.json two levels above the root, as laid out
// in the OSIRIS JSON specification repository.

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.osirisjson.org/sdk/internal/bundle"
	"go.osirisjson.org/sdk/internal/lexicon"
	"go.osirisjson.org/sdk/internal/registry"
	"go.osirisjson.org/sdk/internal/schema"
)

const lexiconUsage = `Usage: osirisjson lexicon <command> [flags] [path ...]

Check OSIRIS JSON Lexicon sources and generate the files derived from
them, offline.

Commands:
  check     check the naming schemas, resource modules and log contract
  generate  write the indexes, registry and schemas at the OSIRIS JSON Lexicon root,
            or detect drift with --check

Run "osirisjson lexicon <command> --help" for the flags of a command.
`

const lexiconCheckUsage = `Usage: osirisjson lexicon check [flags] [path ...]

Check OSIRIS JSON Lexicon sources offline, read-only.

Paths:
  <root>                       the OSIRIS JSON Lexicon root, such as lexicon/v1.1
  <root>/resources/<category>  a resource category, such as network: its
                               modules and its naming schema
  <root>/naming                the naming schemas
  <root>/log                   the operational log contract
  <file>                       one source: naming/*.json,
                               resources/<category>/*.json or
                               log/log.json
With no path, the current directory is checked. Any other path, such
as a module directly under resources/, is not checked and exits 2.

The OSIRIS JSON Lexicon root is the nearest directory at or above each
path that holds resources/ and naming/ or log/. Every source under the
root is checked; only findings in the given paths are reported. Example
resources are checked against the embedded OSIRIS JSON v1.1 core schema
or, in a release that embeds none, schema/v1.1/osiris.schema.json two
levels above the root. The output names the schema used.

Flags:
  --mode documented|draft      naming checks: documented names, or the
                               proposals as well (default "documented")
  --format text|json           output format (default "text")
  --color always|never|auto    color text output (default "auto")
  --verbose                    show line, column and source excerpt of
                               each finding (text format)
  -h, --help                   show this help
  -v, --version                show the version

Exit status:
  0 no error findings, 1 error findings, 2 not checked or usage error.

Examples:
  osirisjson lexicon check lexicon/v1.1
  osirisjson lexicon check --mode draft lexicon/v1.1/resources/network
  osirisjson lexicon check --format json lexicon/v1.1/log
`

// OSIRIS JSON Lexicon check modes.
const (
	modeDocumented = "documented"
	modeDraft      = "draft"
)

// lexiconRegistryVersion is the embedded OSIRIS JSON Lexicon authoring
// registry the check reports codes from.
const lexiconRegistryVersion = "1.1"

// coreSchemaVersion is the OSIRIS JSON core schema the example
// resources are checked against.
const coreSchemaVersion = "1.1"

// coreSchemaPath is the location of that schema relative to the OSIRIS
// JSON Lexicon root, read when the SDK does not embed it.
var coreSchemaPath = filepath.Join("..", "..", "schema", "v1.1", "osiris.schema.json")

// Operational error kinds of the lexicon check, in addition to the
// shared ones.
const (
	kindNoLexiconRoot = "no_lexicon_root"
	kindNotASource    = "not_a_source"
	kindCoreSchema    = "core_schema_error"
)

// lexiconConfig holds the parsed lexicon check command line.
type lexiconConfig struct {
	mode    string
	format  string
	color   string
	verbose bool
	paths   []string
}

// A lexiconResult is the outcome of one lexicon check. Either opErr
// is set, or the check completed and findings holds the findings in
// scope.
type lexiconResult struct {
	root     string // display path of the OSIRIS JSON Lexicon root, or empty
	paths    []string
	mode     string
	findings []lexicon.Finding
	opErr    *opError
	core     jsonArtifact // core schema, Local when read from disk
	registry bundle.ArtifactIdentity
	reg      *registry.Registry
	sources  map[string][]byte // source bytes by root-relative path
}

// counts returns the number of findings per severity.
func (r *lexiconResult) counts() jsonCounts {
	var c jsonCounts
	for _, f := range r.findings {
		switch f.Severity {
		case "error":
			c.Error++
		case "warning":
			c.Warning++
		default:
			c.Info++
		}
	}
	return c
}

func (r *lexiconResult) status() string {
	switch {
	case r.opErr != nil:
		return statusOperational
	case r.counts().Error > 0:
		return statusInvalid
	}
	return statusSuccess
}

func (r *lexiconResult) exitCode() int { return exitCodeOf(r.status()) }

// exitCodeOf returns the exit status of a result status.
func exitCodeOf(status string) int {
	switch status {
	case statusSuccess:
		return exitOK
	case statusInvalid:
		return exitInvalid
	}
	return exitOperational
}

// display returns the display path of the root-relative source path p.
func (r *lexiconResult) display(p string) string {
	return path.Join(r.root, p)
}

// source returns the bytes of the root-relative source path p, read
// once, or nil if it cannot be read.
func (r *lexiconResult) source(p string) []byte {
	if data, ok := r.sources[p]; ok {
		return data
	}
	data, err := os.ReadFile(filepath.FromSlash(r.display(p)))
	if err != nil {
		data = nil
	}
	r.sources[p] = data
	return data
}

func runLexicon(ctx context.Context, args []string, e env) int {
	if len(args) == 0 {
		printf(e.stderr, "%s", lexiconUsage)
		return exitOperational
	}
	switch args[0] {
	case "-h", "-help", "--help", "help":
		printf(e.stdout, "%s", lexiconUsage)
		return exitOK
	case "-v", "-version", "--version", "version":
		writeVersion(e.stdout)
		return exitOK
	case "check":
		return runLexiconCheck(ctx, args[1:], e)
	case "generate":
		return runLexiconGenerate(ctx, args[1:], e)
	}
	printf(e.stderr, "osirisjson: unknown lexicon command %q; "+
		"run \"osirisjson lexicon --help\" for usage\n", args[0])
	return exitOperational
}

func runLexiconCheck(ctx context.Context, args []string, e env) int {
	cfg, act, err := parseLexiconFlags(args)
	switch {
	case act == earlyHelp:
		printf(e.stdout, "%s", lexiconCheckUsage)
		return exitOK
	case act == earlyVersion:
		writeVersion(e.stdout)
		return exitOK
	case err != nil:
		printf(e.stderr, "osirisjson: %v\nrun \"osirisjson lexicon "+
			"check --help\" for usage\n", err)
		return exitOperational
	}
	if len(cfg.paths) == 0 {
		cfg.paths = []string{"."}
	}

	res := checkLexicon(ctx, cfg)
	if cfg.format == "json" {
		err = writeLexiconJSON(e.stdout, res)
	} else {
		tf := textFormat{verbose: cfg.verbose, color: useColor(cfg.color, e)}
		err = writeLexiconText(e.stdout, e.stderr, tf, res)
	}
	if err != nil {
		printf(e.stderr, "osirisjson: write output: %v\n", err)
		return exitOperational
	}
	return res.exitCode()
}

// parseLexiconFlags parses the lexicon check arguments. Flags and
// paths may be interleaved; "--" ends flag parsing.
func parseLexiconFlags(args []string) (cfg lexiconConfig, act early, err error) {
	fs := flag.NewFlagSet("lexicon check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	mode := fs.String("mode", modeDocumented, "")
	format := fs.String("format", "text", "")
	color := fs.String("color", colorAuto, "")
	verbose := fs.Bool("verbose", false, "")
	version := fs.Bool("version", false, "")
	fs.BoolVar(version, "v", false, "")
	cfg.paths, err = parseInterleaved(fs, args)
	if errors.Is(err, flag.ErrHelp) {
		return cfg, earlyHelp, nil
	}
	if err != nil {
		return cfg, earlyNone, err
	}
	if *version {
		return cfg, earlyVersion, nil
	}
	cfg.mode, cfg.format, cfg.color = *mode, *format, *color
	cfg.verbose = *verbose
	if err := checkChoice("--mode", *mode, "documented or draft",
		modeDocumented, modeDraft); err != nil {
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
	for _, p := range cfg.paths {
		if p == "-" {
			return cfg, earlyNone, errors.New(
				"lexicon check reads source files, not standard input")
		}
	}
	return cfg, earlyNone, nil
}

// checkLexicon runs the check described by cfg.
func checkLexicon(ctx context.Context, cfg lexiconConfig) *lexiconResult {
	res := &lexiconResult{mode: cfg.mode, sources: make(map[string][]byte)}
	for _, p := range cfg.paths {
		res.paths = append(res.paths, filepath.ToSlash(p))
	}
	root, sc, opErr := resolveScope(cfg.paths)
	if opErr != nil {
		res.opErr = opErr
		return res
	}
	res.root = filepath.ToSlash(root)

	checker, opErr := newLexiconChecker(root, res)
	if opErr != nil {
		res.opErr = opErr
		return res
	}
	opts := lexicon.Options{Mode: lexicon.Documented}
	if cfg.mode == modeDraft {
		opts.Mode = lexicon.Draft
	}
	findings, err := checker.Check(ctx, os.DirFS(root), opts)
	if err != nil {
		res.opErr = checkError(err)
		return res
	}
	for _, f := range findings {
		if sc.contains(f.File) {
			res.findings = append(res.findings, f)
		}
	}
	return res
}

// newLexiconChecker builds the checker for root from the artifacts
// embedded in the SDK.
func newLexiconChecker(root string, res *lexiconResult) (*lexicon.Checker, *opError) {
	b, err := bundle.LoadEmbedded()
	if err != nil {
		return nil, &opError{Kind: kindInternal, Message: err.Error()}
	}
	return newBundleChecker(b, root, res)
}

// newBundleChecker builds the checker from the OSIRIS JSON Lexicon
// authoring registry of b and the core schema for root, and records
// both identities in res.
func newBundleChecker(b *bundle.Bundle, root string, res *lexiconResult) (*lexicon.Checker, *opError) {
	data, id, err := b.LexiconDiagnostics(lexiconRegistryVersion)
	if err != nil {
		return nil, &opError{Kind: kindInternal, Message: err.Error()}
	}
	reg, err := registry.ParseAuthoring(data)
	if err != nil {
		return nil, &opError{Kind: kindInternal, Message: err.Error()}
	}
	res.registry, res.reg = id, reg

	core, cid, opErr := loadCoreSchema(b, root)
	if opErr != nil {
		return nil, opErr
	}
	res.core = cid
	c, err := lexicon.New(reg, core)
	if err != nil {
		return nil, &opError{Kind: kindCoreSchema, Message: cid.Source +
			": " + strings.TrimPrefix(err.Error(), "lexicon: ")}
	}
	return c, nil
}

// loadCoreSchema returns the core schema of b or, when b holds none,
// the one beside root.
func loadCoreSchema(b *bundle.Bundle, root string) ([]byte, jsonArtifact, *opError) {
	data, id, err := b.Schema(coreSchemaVersion)
	if err == nil {
		return data, jsonArtifact{Kind: id.Kind, Version: id.Version,
			SHA256: id.SHA256, Source: id.Source}, nil
	}
	if !errors.Is(err, bundle.ErrNotEmbedded) {
		return nil, jsonArtifact{}, &opError{Kind: kindInternal,
			Message: err.Error()}
	}
	p := filepath.Join(root, coreSchemaPath)
	display := filepath.ToSlash(p)
	data, err = os.ReadFile(p)
	if err != nil {
		msg := readError(err).Message
		if errors.Is(err, os.ErrNotExist) {
			msg = "core schema not found; it is read from " +
				"schema/v1.1/osiris.schema.json two levels above the " +
				"OSIRIS JSON Lexicon root"
		}
		return nil, jsonArtifact{}, &opError{Kind: kindCoreSchema,
			Message: display + ": " + msg}
	}
	sum := sha256.Sum256(data)
	return data, jsonArtifact{Kind: "schema", Version: coreSchemaVersion,
		SHA256: hex.EncodeToString(sum[:]), Source: display, Local: true}, nil
}

// checkError maps a check error, which means no result, to an
// operational error.
func checkError(err error) *opError {
	var pe *os.PathError
	switch {
	case errors.Is(err, schema.ErrBudgetExceeded):
		return &opError{Kind: kindBudgetExceeded,
			Message: "lexicon check exceeded its evaluation budget"}
	case errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):
		return &opError{Kind: kindCancelled, Message: "lexicon check cancelled"}
	case errors.As(err, &pe):
		return &opError{Kind: kindReadError, Message: fmt.Sprintf(
			"cannot read %s: %v", filepath.ToSlash(pe.Path), pe.Err)}
	}
	return &opError{Kind: kindInternal, Message: err.Error()}
}

// A scope selects the findings reported, by root-relative file path.
// The zero value selects nothing.
type scope struct {
	all     bool
	dirs    []string        // findings in these directories
	files   map[string]bool // findings in these files
	sources map[string]bool // the files the check reads
}

// contains reports whether a finding in file is in scope.
func (s *scope) contains(file string) bool {
	if s.all || s.files[file] {
		return true
	}
	for _, d := range s.dirs {
		if strings.HasPrefix(file, d+"/") {
			return true
		}
	}
	return false
}

// Top-level directories of an OSIRIS JSON Lexicon root that hold
// sources.
var sourceDirs = []string{"resources", "naming", "log"}

// notASource is the explanation of a path the check never reads.
const notASource = "not an OSIRIS JSON Lexicon source; the check reads naming/*.json, " +
	"resources/<category>/*.json and log/log.json"

// resolveScope finds the OSIRIS JSON Lexicon root shared by paths and
// the scope they select. The root is returned as given on the command
// line, relative or absolute like the first path.
func resolveScope(paths []string) (root string, sc *scope, opErr *opError) {
	sc = &scope{files: make(map[string]bool), sources: make(map[string]bool)}
	var rootAbs string
	for _, p := range paths {
		display := filepath.ToSlash(p)
		fi, err := os.Stat(p)
		if err != nil {
			e := readError(err)
			e.Message = display + ": " + e.Message
			return "", nil, e
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", nil, &opError{Kind: kindInternal, Message: err.Error()}
		}
		r, ok := findLexiconRoot(abs, fi.IsDir())
		if !ok {
			return "", nil, &opError{Kind: kindNoLexiconRoot, Message: display +
				": not inside an OSIRIS JSON Lexicon tree; no directory " +
				"at or above it holds resources/ and naming/ or log/"}
		}
		if rootAbs == "" {
			rootAbs = r
			root = rootDisplay(p, r)
			srcs, err := lexicon.Sources(os.DirFS(r))
			if err != nil {
				return "", nil, checkError(err)
			}
			for _, f := range srcs {
				sc.sources[f] = true
			}
		} else if r != rootAbs {
			return "", nil, &opError{Kind: kindNotASource, Message: display +
				": belongs to another OSIRIS JSON Lexicon root than " +
				filepath.ToSlash(root)}
		}
		rel, err := filepath.Rel(r, abs)
		if err != nil {
			return "", nil, &opError{Kind: kindInternal, Message: err.Error()}
		}
		if opErr := sc.add(filepath.ToSlash(rel), fi.IsDir()); opErr != nil {
			opErr.Message = display + ": " + opErr.Message
			return "", nil, opErr
		}
	}
	return root, sc, nil
}

// add adds the root-relative path rel to the scope. It rejects a path
// the check would never read, so that selecting it cannot pass without
// being checked: a file that is not a source, a directory below a
// category, or a category directory without modules.
func (s *scope) add(rel string, dir bool) *opError {
	if rel == "." {
		s.all = true
		return nil
	}
	parts := strings.Split(rel, "/")
	switch {
	case !dir && s.sources[rel]:
		s.files[rel] = true
	case !dir && len(parts) == 2 && parts[0] == "resources":
		return &opError{Kind: kindNotASource, Message: "not an OSIRIS JSON Lexicon " +
			"source; a resource module belongs in a category directory, " +
			"resources/<category>/"}
	case !dir:
		return &opError{Kind: kindNotASource, Message: notASource}
	case len(parts) == 1 && slices.Contains(sourceDirs, parts[0]):
		s.dirs = append(s.dirs, rel)
	case len(parts) == 2 && parts[0] == "resources":
		if !s.hasSourceIn(rel) {
			return &opError{Kind: kindNotASource, Message: "no resource " +
				"module; a category holds its modules as *.json files " +
				"directly in its directory"}
		}
		s.dirs = append(s.dirs, rel)
		s.files["naming/resources.properties."+parts[1]+".json"] = true
	default:
		return &opError{Kind: kindNotASource, Message: notASource}
	}
	return nil
}

// hasSourceIn reports whether a source file lies in the directory dir.
func (s *scope) hasSourceIn(dir string) bool {
	for f := range s.sources {
		if strings.HasPrefix(f, dir+"/") {
			return true
		}
	}
	return false
}

// findLexiconRoot returns the nearest directory at or above abs that
// holds a resources/ directory and a naming/ or log/ directory. A file
// starts the search at its directory.
func findLexiconRoot(abs string, dir bool) (string, bool) {
	d := abs
	if !dir {
		d = filepath.Dir(abs)
	}
	for {
		if isDir(filepath.Join(d, "resources")) &&
			(isDir(filepath.Join(d, "naming")) || isDir(filepath.Join(d, "log"))) {
			return d, true
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", false
		}
		d = parent
	}
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// rootDisplay returns the display form of root: absolute when the
// path p was given absolute, otherwise relative to the working
// directory.
func rootDisplay(p, root string) string {
	if filepath.IsAbs(p) {
		return root
	}
	wd, err := os.Getwd()
	if err != nil {
		return root
	}
	rel, err := filepath.Rel(wd, root)
	if err != nil {
		return root
	}
	return rel
}
