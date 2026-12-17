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
//     the naming pattern is V-TYPE-006. A resource provider without
//     "name" is V-PROV-001, an empty name V-PROV-002 and any other name
//     that fails the provider name pattern V-PROV-003. An extension
//     namespace key without the "osiris." prefix is V-EXT-001; one with
//     the prefix that fails the namespace pattern is V-EXT-002.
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
	codeDocNotObject, codeDocMissingField, codeDocVersionFormat,
	codeDocUnsupportedMajor, codeDocNewerMinor, codeDocSchemaValue,
	codeMetaInvalid, codeMetaTimestamp,
	codeTopologyMissing, codeResourcesNotArray, codeConnectionsNotArray,
	codeGroupsNotArray,
	codeResourceFields, codeResourceTypeEmpty, codeResourceProvider,
	codeProviderMissingName, codeProviderEmptyName, codeProviderNameFormat,
	codeExtensionPrefix, codeExtensionFormat,
	codeConnectionFields, codeConnectionTypeEmpty,
	codeGroupFields, codeGroupTypeEmpty, codeGroupMembers, codeGroupChildren,
	codeTypePattern,
	codeOutputCapped,
}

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
		return []Diagnostic{e.diagnostic(codeDocNotObject, "",
			"document must be a JSON object")}, false
	}
	raw, ok := obj["version"]
	if !ok {
		return []Diagnostic{e.diagnostic(codeDocMissingField, "",
			`missing required top-level property "version"`)}, false
	}
	version, ok := raw.(string)
	if !ok {
		return []Diagnostic{e.diagnostic(codeDocVersionFormat, pointerVersion,
			`"version" must be a string`)}, false
	}
	declared := semverPattern.FindStringSubmatch(version)
	if declared == nil {
		return []Diagnostic{e.diagnostic(codeDocVersionFormat, pointerVersion,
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
		diags = append(diags, e.diagnostic(codeDocNewerMinor, pointerVersion,
			"document minor version is newer than the supported 1.0; "+
				"validated with the 1.0 schema as a fallback, so fields "+
				"introduced later are not checked"))
	}
	return diags, true
}

// unsupportedMajor is the V-DOC-004 error for a declared or selected
// major version other than 1.
func (e *Engine) unsupportedMajor() Diagnostic {
	return e.diagnostic(codeDocUnsupportedMajor, pointerVersion,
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
	providerName      = regexp.MustCompile(`^/topology/resources/[0-9]+/provider/name$`)
	extensionKey      = regexp.MustCompile(`^/topology/(?:resources|connections|groups)/[0-9]+/extensions/[^/]+$`)
	connectionPattern = regexp.MustCompile(`^/topology/connections/[0-9]+$`)
	connectionType    = regexp.MustCompile(`^/topology/connections/[0-9]+/type$`)
	groupPattern      = regexp.MustCompile(`^/topology/groups/[0-9]+$`)
	groupType         = regexp.MustCompile(`^/topology/groups/[0-9]+/type$`)
	groupMembers      = regexp.MustCompile(`^/topology/groups/[0-9]+/members$`)
	groupChildren     = regexp.MustCompile(`^/topology/groups/[0-9]+/children$`)
)

// classifySchemaError assigns the V-* code for one schema error. The
// first matching rule wins: document rules, then rules for one
// resource, connection or group, then path prefix fallbacks. empty
// reports whether the failing value is the empty string.
func classifySchemaError(e schema.Error, empty bool) string {
	if code := classifyDocument(e); code != "" {
		return code
	}
	if code := classifyItem(e, empty); code != "" {
		return code
	}
	for _, f := range prefixFallbacks {
		if strings.HasPrefix(e.InstanceLocation, f.prefix) {
			return f.code
		}
	}
	return codeDocMissingField
}

// prefixFallbacks code any schema error no specific rule matched by
// the longest matching path prefix, listed first.
var prefixFallbacks = []struct{ prefix, code string }{
	{"/topology/resources", codeResourceFields},
	{"/topology/connections", codeConnectionFields},
	{"/topology/groups", codeGroupFields},
	{"/topology", codeTopologyMissing},
	{"/metadata", codeMetaInvalid},
}

// topologyArrayCodes code a topology member that is not an array.
var topologyArrayCodes = map[string]string{
	"/topology/resources":   codeResourcesNotArray,
	"/topology/connections": codeConnectionsNotArray,
	"/topology/groups":      codeGroupsNotArray,
}

// classifyDocument codes errors on the root, "version", "$schema",
// "metadata" and "topology" members. It returns "" when no rule
// matches.
func classifyDocument(e schema.Error) string {
	p, kw := e.InstanceLocation, e.Keyword
	switch p {
	case "", "/":
		if kw == "required" {
			return codeDocMissingField
		}
	case pointerVersion:
		// The guards accepted a MAJOR.MINOR.PATCH string with major 1,
		// so a schema failure here is an unsupported version string.
		return codeDocUnsupportedMajor
	case "/$schema":
		return codeDocSchemaValue
	case "/metadata/timestamp":
		if kw == "format" || kw == "pattern" {
			return codeMetaTimestamp
		}
		return codeMetaInvalid
	case "/topology":
		if kw == "required" && e.Detail == "resources" {
			return codeTopologyMissing
		}
	}
	if code, ok := topologyArrayCodes[p]; ok && kw == "type" {
		return code
	}
	return ""
}

// classifyItem codes errors on one resource, connection or group. It
// returns "" when no rule matches.
func classifyItem(e schema.Error, empty bool) string {
	p := e.InstanceLocation
	switch e.Keyword {
	case "pattern":
		if providerName.MatchString(p) {
			return classifyProviderName(empty)
		}
		return classifyType(p, empty)
	case "required":
		switch {
		case resourceProvider.MatchString(p) && e.Detail == "name":
			return codeProviderMissingName
		case resourcePattern.MatchString(p):
			return codeResourceFields
		case connectionPattern.MatchString(p):
			return codeConnectionFields
		case groupPattern.MatchString(p):
			return codeGroupFields
		}
	case "propertyNames":
		if extensionKey.MatchString(p) {
			return classifyExtensionKey(p)
		}
	case "type":
		switch {
		case resourceProvider.MatchString(p):
			return codeResourceProvider
		case groupMembers.MatchString(p):
			return codeGroupMembers
		case groupChildren.MatchString(p):
			return codeGroupChildren
		}
	}
	return ""
}

// classifyProviderName codes a pattern failure on a resource
// provider name: V-PROV-002 when it is empty, V-PROV-003 otherwise.
func classifyProviderName(empty bool) string {
	if empty {
		return codeProviderEmptyName
	}
	return codeProviderNameFormat
}

// classifyExtensionKey codes an extension namespace key that fails the
// namespace pattern. The schema reports both failures as one
// propertyNames error, so the key itself, the last token of pointer p,
// decides: without the "osiris." prefix it is V-EXT-001, with the
// prefix but a malformed remainder V-EXT-002.
func classifyExtensionKey(p string) string {
	key := p[strings.LastIndexByte(p, '/')+1:]
	key = strings.ReplaceAll(strings.ReplaceAll(key, "~1", "/"), "~0", "~")
	if strings.HasPrefix(key, "osiris.") {
		return codeExtensionFormat
	}
	return codeExtensionPrefix
}

// classifyType codes a pattern failure on a resource, connection or
// group type: the empty type has a code per kind, any other value is
// V-TYPE-006. It returns "" for other locations.
func classifyType(p string, empty bool) string {
	var emptyCode string
	switch {
	case resourceType.MatchString(p):
		emptyCode = codeResourceTypeEmpty
	case connectionType.MatchString(p):
		emptyCode = codeConnectionTypeEmpty
	case groupType.MatchString(p):
		emptyCode = codeGroupTypeEmpty
	default:
		return ""
	}
	if empty {
		return emptyCode
	}
	return codeTypePattern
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
