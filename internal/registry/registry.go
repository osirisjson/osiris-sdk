// Package registry decodes the OSIRIS JSON diagnostic code registries.
//
// The document registry is the single owner of every OSIRIS V-* code:
// its validation, stage, default severity, title, description,
// specification reference and specification link. Deprecated codes name
// the code that replaces them. The validation engine looks up every
// diagnostic it emits here, so a code cannot be emitted unless it is
// registered.
//
// The taxonomy authoring registry owns the T-* codes reported when
// checking OSIRIS JSON taxonomy sources. It has the same format, except
// that its entries have no validation stage.
//
// [Parse] and [ParseAuthoring] reject a registry with unknown fields,
// duplicate or malformed codes, unknown severities or stages, or a
// replacement that is missing, deprecated itself or the code it
// replaces.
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
	SpecVersion string
	entries     map[string]Entry
	order       []string
}

// file is the JSON shape of codes.json.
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
)

// Parse decodes and checks a document registry of V-* codes, each with
// a validation stage from 1 to 3.
func Parse(data []byte) (*Registry, error) {
	return parse(data, documentCodes)
}

// ParseAuthoring decodes and checks a taxonomy authoring registry of
// T-* codes. Its entries have no stage.
func ParseAuthoring(data []byte) (*Registry, error) {
	return parse(data, authoringCodes)
}

// parse decodes a registry whose codes belong to fam.
func parse(data []byte, fam family) (*Registry, error) {
	var f file
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("registry: decode: %w", err)
	}
	if f.SpecVersion == "" || len(f.Codes) == 0 {
		return nil, fmt.Errorf("registry: missing specVersion or codes")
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
