// OSIRIS JSON SDK - diagnostic code registry lookups.
//
// The embedded registry owns the meaning of every OSIRIS V-* code.
// This file exposes read-only lookups so callers such as a CLI or an
// editor can show a code's title, description and OSIRIS JSON
// Specification link.

package validation

import "go.osirisjson.org/sdk/internal/registry"

// CodeInfo describes one registered diagnostic code.
type CodeInfo struct {
	Code        string
	Level       int      // validation level that emits the code
	Severity    Severity // default severity
	Title       string
	Description string
	SpecURL     string // OSIRIS specification section, if any
	SpecRef     string // OSIRIS specification reference, if any
	Tags        []string
	// Deprecated codes are no longer emitted; ReplacedBy names the
	// code used instead.
	Deprecated bool
	ReplacedBy string
}

// LookupCode returns the registry entry for code.
func (e *Engine) LookupCode(code string) (CodeInfo, bool) {
	ent, ok := e.registry.Lookup(code)
	if !ok {
		return CodeInfo{}, false
	}
	return codeInfo(ent), true
}

// Codes returns every registered code, in registry order, including
// deprecated codes.
func (e *Engine) Codes() []CodeInfo {
	codes := e.registry.Codes()
	out := make([]CodeInfo, 0, len(codes))
	for _, c := range codes {
		ent, _ := e.registry.Lookup(c)
		out = append(out, codeInfo(ent))
	}
	return out
}

func codeInfo(ent registry.Entry) CodeInfo {
	return CodeInfo{
		Code:        ent.Code,
		Level:       ent.Stage,
		Severity:    Severity(ent.DefaultSeverity),
		Title:       ent.Title,
		Description: ent.Description,
		SpecURL:     ent.SpecURL,
		SpecRef:     ent.SpecRef,
		Tags:        append([]string(nil), ent.Tags...),
		Deprecated:  ent.Deprecated,
		ReplacedBy:  ent.ReplacedBy,
	}
}
