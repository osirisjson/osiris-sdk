// OSIRIS JSON SDK - Level 1 structural validation.
//
// OSIRIS JSON validation Level 1 runs in three steps:
//
//  1. Document guards stop validation before the schema runs: the
//     document must be an object (V-DOC-001), have a "version" member
//     (V-DOC-002) that is a MAJOR.MINOR.PATCH string (V-DOC-003).
//  2. Version routing. A declared MAJOR other than 1 stops validation
//     (V-DOC-004) whatever schema is selected. The schema is then
//     picked from, in order of precedence, Options.SchemaHint, a
//     "/vMAJOR.MINOR/" segment of the "$schema" member, then
//     "version". An unsupported selected MAJOR also stops validation
//     (V-DOC-004); a MINOR newer than the newest bundled schema of the
//     same MAJOR falls back to that schema with a warning (V-DOC-005).
//  3. Schema errors are classified into V-* codes by instance
//     location, keyword and missing property name, with path prefix
//     fallbacks. A "$schema" member that is not a URI string is
//     V-DOC-006. An empty resource, connection or group type is
//     V-RES-004, V-CONN-006 or V-GRP-004; any other type that fails
//     the naming pattern is V-TYPE-006.
//
// Every code emitted here must exist, undeprecated, in the embedded
// diagnostic registry; [New] checks this through level1Codes.

package validation

import (
	"regexp"
	"strconv"
	"strings"

	"go.osirisjson.org/sdk/internal/schema"
)

// level1Codes lists every code Level 1 can emit, including the
// V-DIAG-001 output cap notice.
var level1Codes = []string{
	"V-DOC-001", "V-DOC-002", "V-DOC-003", "V-DOC-004", "V-DOC-005",
	"V-DOC-006",
	"V-META-001", "V-META-002",
	"V-TPGY-001", "V-TPGY-002", "V-TPGY-003", "V-TPGY-004",
	"V-RES-001", "V-RES-004", "V-RES-007",
	"V-CONN-001", "V-CONN-006",
	"V-GRP-001", "V-GRP-004", "V-GRP-006", "V-GRP-008",
	"V-TYPE-006",
	codeOutputCapped,
}

// codeOutputCapped notes that the diagnostic list was capped.
const codeOutputCapped = "V-DIAG-001"

// bundledSchemaMinor is the newest bundled schema MINOR for MAJOR 1.
const bundledSchemaMinor = 0

var (
	semverPattern    = regexp.MustCompile(`^([0-9]+)\.([0-9]+)\.([0-9]+)$`)
	schemaURIPattern = regexp.MustCompile(`/v([0-9]+\.[0-9]+)/`)
)

// level1Guards applies the document guards and version routing. It
// returns the diagnostics found so far and whether schema validation
// must run. When run is false the diagnostics hold one error that
// decides the outcome.
func (e *Engine) level1Guards(doc any, hint string) (diags []Diagnostic, run bool) {
	obj, ok := doc.(map[string]any)
	if !ok {
		return []Diagnostic{e.diagnostic("V-DOC-001", "",
			"document must be a JSON object")}, false
	}
	raw, ok := obj["version"]
	if !ok {
		return []Diagnostic{e.diagnostic("V-DOC-002", "",
			`missing required top-level property "version"`)}, false
	}
	version, ok := raw.(string)
	if !ok {
		return []Diagnostic{e.diagnostic("V-DOC-003", "/version",
			`"version" must be a string`)}, false
	}
	declared := semverPattern.FindStringSubmatch(version)
	if declared == nil {
		return []Diagnostic{e.diagnostic("V-DOC-003", "/version",
			`"version" must follow SemVer MAJOR.MINOR.PATCH`)}, false
	}
	// A schema hint selects the schema but never hides the declared
	// major version: a document is only an OSIRIS JSON v1 document
	// when its own version says so.
	if declared[1] != "1" {
		return []Diagnostic{e.unsupportedMajor()}, false
	}

	routing := version
	if hint != "" {
		routing = hint
	} else if s, ok := obj["$schema"].(string); ok {
		if m := schemaURIPattern.FindStringSubmatch(s); m != nil {
			routing = m[1] + ".0"
		}
	}
	m := semverPattern.FindStringSubmatch(routing)
	if m == nil || strings.TrimLeft(m[1], "0") != "1" {
		return []Diagnostic{e.unsupportedMajor()}, false
	}
	if newerMinor(m[2], bundledSchemaMinor) {
		diags = append(diags, e.diagnostic("V-DOC-005", "/version",
			"document minor version is newer than the supported 1.0; "+
				"validated with the 1.0 schema as a fallback, so fields "+
				"introduced later are not checked"))
	}
	return diags, true
}

// unsupportedMajor is the V-DOC-004 error for a declared or selected
// major version other than 1.
func (e *Engine) unsupportedMajor() Diagnostic {
	return e.diagnostic("V-DOC-004", "/version",
		"unsupported OSIRIS JSON major version; this validator "+
			"supports major version 1")
}

// newerMinor reports whether the decimal digit string minor is greater
// than best. Values too large for an int are newer.
func newerMinor(minor string, best int) bool {
	minor = strings.TrimLeft(minor, "0")
	if len(minor) > 9 {
		return true
	}
	n := 0
	for _, c := range minor {
		n = n*10 + int(c-'0')
	}
	return n > best
}

var (
	resourcePattern   = regexp.MustCompile(`^/topology/resources/[0-9]+$`)
	resourceType      = regexp.MustCompile(`^/topology/resources/[0-9]+/type$`)
	resourceProvider  = regexp.MustCompile(`^/topology/resources/[0-9]+/provider$`)
	connectionPattern = regexp.MustCompile(`^/topology/connections/[0-9]+$`)
	connectionType    = regexp.MustCompile(`^/topology/connections/[0-9]+/type$`)
	groupPattern      = regexp.MustCompile(`^/topology/groups/[0-9]+$`)
	groupType         = regexp.MustCompile(`^/topology/groups/[0-9]+/type$`)
	groupMembers      = regexp.MustCompile(`^/topology/groups/[0-9]+/members$`)
	groupChildren     = regexp.MustCompile(`^/topology/groups/[0-9]+/children$`)
)

// classifySchemaError assigns the V-* code for one schema error. The
// first matching rule wins, path prefixes act as fallbacks. empty
// reports whether the failing value is the empty string.
func classifySchemaError(e schema.Error, empty bool) string {
	p, kw := e.InstanceLocation, e.Keyword
	isType := resourceType.MatchString(p) ||
		connectionType.MatchString(p) || groupType.MatchString(p)
	switch {
	case (p == "" || p == "/") && kw == "required":
		return "V-DOC-002"
	case p == "/version":
		// The guards accepted a MAJOR.MINOR.PATCH string with major 1,
		// so a schema failure here is an unsupported version string.
		return "V-DOC-004"
	case p == "/$schema":
		return "V-DOC-006"
	case p == "/metadata" && kw == "required" && e.Detail == "timestamp":
		return "V-META-001"
	case p == "/metadata/timestamp" && (kw == "format" || kw == "pattern"):
		return "V-META-002"
	case p == "/metadata/timestamp" && kw == "type":
		return "V-META-001"
	case p == "/topology" && kw == "required" && e.Detail == "resources":
		return "V-TPGY-001"
	case p == "/topology/resources" && kw == "type":
		return "V-TPGY-002"
	case p == "/topology/connections" && kw == "type":
		return "V-TPGY-003"
	case p == "/topology/groups" && kw == "type":
		return "V-TPGY-004"
	case resourceType.MatchString(p) && kw == "pattern" && empty:
		return "V-RES-004"
	case connectionType.MatchString(p) && kw == "pattern" && empty:
		return "V-CONN-006"
	case groupType.MatchString(p) && kw == "pattern" && empty:
		return "V-GRP-004"
	case isType && kw == "pattern":
		return "V-TYPE-006"
	case resourcePattern.MatchString(p) && kw == "required":
		return "V-RES-001"
	case resourceProvider.MatchString(p) && kw == "type":
		return "V-RES-007"
	case connectionPattern.MatchString(p) && kw == "required":
		return "V-CONN-001"
	case groupPattern.MatchString(p) && kw == "required":
		return "V-GRP-001"
	case groupMembers.MatchString(p) && kw == "type":
		return "V-GRP-006"
	case groupChildren.MatchString(p) && kw == "type":
		return "V-GRP-008"
	case strings.HasPrefix(p, "/topology/resources"):
		return "V-RES-001"
	case strings.HasPrefix(p, "/topology/connections"):
		return "V-CONN-001"
	case strings.HasPrefix(p, "/topology/groups"):
		return "V-GRP-001"
	case strings.HasPrefix(p, "/topology"):
		return "V-TPGY-001"
	case strings.HasPrefix(p, "/metadata"):
		return "V-META-001"
	}
	return "V-DOC-002"
}

// isEmptyString reports whether the RFC 6901 JSON Pointer resolves to
// the empty string in doc.
func isEmptyString(doc any, pointer string) bool {
	v := doc
	if pointer != "" {
		if !strings.HasPrefix(pointer, "/") {
			return false
		}
		for _, tok := range strings.Split(pointer[1:], "/") {
			tok = strings.ReplaceAll(strings.ReplaceAll(tok, "~1", "/"), "~0", "~")
			switch node := v.(type) {
			case map[string]any:
				v = node[tok]
			case []any:
				i, err := strconv.Atoi(tok)
				if err != nil || i < 0 || i >= len(node) {
					return false
				}
				v = node[i]
			default:
				return false
			}
		}
	}
	s, ok := v.(string)
	return ok && s == ""
}
