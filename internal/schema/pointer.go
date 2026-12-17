// OSIRIS JSON SDK - RFC 6901 JSON Pointer helpers used for schema
// keyword locations and instance locations.

package schema

import (
	"strconv"
	"strings"
)

var pointerEscaper = strings.NewReplacer("~", "~0", "/", "~1")
var pointerUnescaper = strings.NewReplacer("~1", "/", "~0", "~")

// loc appends one reference token to the JSON Pointer base.
func loc(base, token string) string {
	return base + "/" + pointerEscaper.Replace(token)
}

// pointerOf renders reference tokens as a JSON Pointer. The root is
// the empty string.
func pointerOf(tokens []string) string {
	var b strings.Builder
	for _, t := range tokens {
		b.WriteByte('/')
		b.WriteString(pointerEscaper.Replace(t))
	}
	return b.String()
}

// parsePointer returns the unescaped reference tokens of the RFC 6901
// JSON Pointer ptr. It reports false when ptr does not start with "/"
// (unless empty) or uses "~" other than in "~0" and "~1".
func parsePointer(ptr string) ([]string, bool) {
	if ptr == "" {
		return nil, true
	}
	if ptr[0] != '/' {
		return nil, false
	}
	parts := strings.Split(ptr[1:], "/")
	for i, p := range parts {
		for j := 0; j < len(p); j++ {
			if p[j] == '~' && (j+1 == len(p) || (p[j+1] != '0' && p[j+1] != '1')) {
				return nil, false
			}
		}
		parts[i] = pointerUnescaper.Replace(p)
	}
	return parts, true
}

// lookup resolves the reference tokens of a JSON Pointer against doc.
func lookup(doc any, tokens []string) (any, bool) {
	cur := doc
	for _, tok := range tokens {
		switch x := cur.(type) {
		case map[string]any:
			v, ok := x[tok]
			if !ok {
				return nil, false
			}
			cur = v
		case []any:
			i, ok := arrayIndex(tok, len(x))
			if !ok {
				return nil, false
			}
			cur = x[i]
		default:
			return nil, false
		}
	}
	return cur, true
}

// arrayIndex parses an RFC 6901 array index token: ASCII digits only,
// without sign or leading zeros.
func arrayIndex(tok string, n int) (int, bool) {
	if tok == "" || (len(tok) > 1 && tok[0] == '0') {
		return 0, false
	}
	for i := 0; i < len(tok); i++ {
		if !isDigit(tok[i]) {
			return 0, false
		}
	}
	i, err := strconv.Atoi(tok)
	if err != nil || i < 0 || i >= n {
		return 0, false
	}
	return i, true
}
