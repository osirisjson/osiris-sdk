// Package registry decodes the OSIRIS JSON diagnostic code registries.
//
// The document registry is the single owner of every OSIRIS V-* code:
// its validation, stage, default severity, title, description,
// OSIRIS JSON Specification reference and OSIRIS JSON Specification
// link. Deprecated codes name the code that replaces them. The
// validation engine looks up every diagnostic it emits here, so a code
// cannot be emitted unless it is registered.
//
// The OSIRIS JSON Lexicon authoring registry owns the T-* codes
// reported when checking OSIRIS JSON Lexicon sources. It is authored in
// the OSIRIS JSON Lexicon itself, as validate/authoring.json, and has
// the format used there: a metadata object and entries keyed by code,
// without a stage.
//
// The log record registry owns the L-* codes reported when checking the
// operational log of an OSIRIS JSON Producer. It is authored in the
// OSIRIS JSON Lexicon too, as validate/log-records.json, in the same
// format.
//
// The parse functions reject a registry with unknown fields, duplicate
// or malformed codes, unknown severities or stages, or a replacement
// that is missing, deprecated itself or the code it replaces.
package registry

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// An Entry describes one registered diagnostic code.
type Entry struct {
	Code            string   `json:"code"`
	Stage           int      `json:"stage,omitempty"`
	DefaultSeverity string   `json:"defaultSeverity"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	SpecURL         string   `json:"specUrl,omitempty"`
	SpecRef         string   `json:"specRef,omitempty"`
	Tags            []string `json:"tags"`
	Deprecated      bool     `json:"deprecated,omitempty"`
	ReplacedBy      string   `json:"replacedBy,omitempty"`
}

// A Registry is a decoded diagnostic registry. It is immutable and
// safe for concurrent use.
type Registry struct {
	// SpecVersion is the OSIRIS JSON Specification version as the
	// registry writes it: "1.0" for documents, "1.1.0" for the OSIRIS
	// JSON Lexicon registries.
	SpecVersion string
	entries     map[string]Entry
	order       []string
}

// file is the JSON shape of the document registry, codes.json.
type file struct {
	SpecVersion string  `json:"specVersion"`
	SpecURL     string  `json:"specUrl"`
	Description string  `json:"description"`
	Codes       []Entry `json:"codes"`
}

// A family describes the codes one registry may hold.
type family struct {
	code               *regexp.Regexp
	minStage, maxStage int
}

var (
	documentCodes  = family{regexp.MustCompile(`^V-[A-Z]+-[0-9]{3}$`), 1, 3}
	authoringCodes = family{regexp.MustCompile(`^T-[A-Z]+-[0-9]{3}$`), 0, 0}
	logCodes       = family{regexp.MustCompile(`^L-[A-Z]+-[0-9]{3}$`), 0, 0}
)

// Parse decodes and checks a document registry of V-* codes, each with
// a validation stage from 1 to 3.
func Parse(data []byte) (*Registry, error) {
	var f file
	if err := decodeStrict(data, &f); err != nil {
		return nil, err
	}
	return build(f, documentCodes)
}

// lexiconList decodes the codes object of an OSIRIS JSON Lexicon
// registry. It keeps the order of the members and any repeated code,
// which a map would lose, so the registry can reject the repetition.
type lexiconList []Entry

// UnmarshalJSON implements [json.Unmarshaler].
func (l *lexiconList) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok != json.Delim('{') {
		return fmt.Errorf("codes is not an object")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		code, _ := key.(string) // object keys are always strings
		var e struct {
			Origin          string   `json:"origin"`
			DefaultSeverity string   `json:"default_severity"`
			Title           string   `json:"title"`
			Description     string   `json:"description"`
			Tags            []string `json:"tags"`
		}
		if err := dec.Decode(&e); err != nil {
			return fmt.Errorf("%s: %w", code, err)
		}
		*l = append(*l, Entry{Code: code, DefaultSeverity: e.DefaultSeverity,
			Title: e.Title, Description: e.Description, Tags: e.Tags})
	}
	return nil
}

// ParseAuthoring decodes and checks an OSIRIS JSON Lexicon authoring
// registry of T-* codes. Its entries have no stage.
func ParseAuthoring(data []byte) (*Registry, error) {
	return parseLexicon(data, authoringCodes)
}

// ParseLogRecords decodes and checks a log record registry of L-*
// codes. Its entries have no stage.
func ParseLogRecords(data []byte) (*Registry, error) {
	return parseLexicon(data, logCodes)
}

// parseLexicon decodes a registry authored in the OSIRIS JSON Lexicon,
// whose codes must belong to fam. The metadata object is checked when
// the bundle is loaded, so members unknown here are accepted in it and
// rejected everywhere else.
func parseLexicon(data []byte, fam family) (*Registry, error) {
	var raw struct {
		Metadata   json.RawMessage `json:"metadata"`
		Severities json.RawMessage `json:"severity_levels"`
		Codes      lexiconList     `json:"codes"`
	}
	if err := decodeStrict(data, &raw); err != nil {
		return nil, err
	}
	var meta struct {
		SpecVersion string `json:"specification_version"`
	}
	if raw.Metadata != nil {
		if err := json.Unmarshal(raw.Metadata, &meta); err != nil {
			return nil, fmt.Errorf("registry: decode metadata: %w", err)
		}
	}
	return build(file{SpecVersion: meta.SpecVersion, Codes: raw.Codes}, fam)
}

// decodeStrict decodes data into v and rejects unknown members.
func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("registry: decode: %w", err)
	}
	return nil
}

// build checks the entries of f, whose codes must belong to fam, and
// returns their registry.
func build(f file, fam family) (*Registry, error) {
	if f.SpecVersion == "" || len(f.Codes) == 0 {
		return nil, fmt.Errorf("registry: missing specification version or codes")
	}
	r := &Registry{
		SpecVersion: f.SpecVersion,
		entries:     make(map[string]Entry, len(f.Codes)),
	}
	for _, e := range f.Codes {
		if _, dup := r.entries[e.Code]; dup {
			return nil, fmt.Errorf("registry: duplicate code %s", e.Code)
		}
		if err := checkEntry(e, fam); err != nil {
			return nil, err
		}
		r.entries[e.Code] = e
		r.order = append(r.order, e.Code)
	}
	if err := r.checkReplacements(); err != nil {
		return nil, err
	}
	return r, nil
}

// checkEntry checks the fields of one entry on their own.
func checkEntry(e Entry, fam family) error {
	if !fam.code.MatchString(e.Code) {
		return fmt.Errorf("registry: malformed code %q", e.Code)
	}
	if e.Stage < fam.minStage || e.Stage > fam.maxStage {
		return fmt.Errorf("registry: %s: stage %d out of range",
			e.Code, e.Stage)
	}
	switch e.DefaultSeverity {
	case "error", "warning", "info":
	default:
		return fmt.Errorf("registry: %s: unknown severity %q",
			e.Code, e.DefaultSeverity)
	}
	if e.Title == "" {
		return fmt.Errorf("registry: %s: missing title", e.Code)
	}
	if e.SpecURL != "" && !strings.HasPrefix(e.SpecURL, "https://") {
		return fmt.Errorf("registry: %s: specUrl must be https", e.Code)
	}
	if e.Deprecated != (e.ReplacedBy != "") {
		return fmt.Errorf("registry: %s: deprecated and "+
			"replacedBy must be set together", e.Code)
	}
	return nil
}

// checkReplacements checks that every deprecated code names a
// registered, non-deprecated replacement other than itself.
func (r *Registry) checkReplacements() error {
	for _, e := range r.entries {
		if !e.Deprecated {
			continue
		}
		rep, ok := r.entries[e.ReplacedBy]
		if !ok || rep.Deprecated || rep.Code == e.Code {
			return fmt.Errorf("registry: %s: invalid replacement %q",
				e.Code, e.ReplacedBy)
		}
	}
	return nil
}

// Lookup returns the entry for code.
func (r *Registry) Lookup(code string) (Entry, bool) {
	e, ok := r.entries[code]
	return e, ok
}

// Codes returns every registered code in registry order.
func (r *Registry) Codes() []string {
	return append([]string(nil), r.order...)
}
