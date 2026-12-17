// Package location maps diagnostic locations back to the original
// text of an OSIRIS JSON document.
//
// Diagnostics name a value by its RFC 6901 JSON Pointer. [Offset]
// finds where that value starts in the exact input bytes, and
// [LineColumn] turns a byte offset into a 1-based line and column for
// display. Both work on the bytes as given and never modify them.
//
// When an object repeats a member name, the pointer resolves to the
// last occurrence, the one the validation engine checks.
package location

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Offset returns the byte offset in data where the value named by
// pointer starts. The empty pointer names the whole document. ok is
// false when data is not well-formed enough to follow pointer or no
// such value exists.
func Offset(data []byte, pointer string) (offset int, ok bool) {
	tokens, ok := split(pointer)
	if !ok {
		return 0, false
	}
	s := scanner{data: data}
	s.space()
	for _, tok := range tokens {
		if s.pos >= len(data) {
			return 0, false
		}
		switch data[s.pos] {
		case '{':
			ok = s.member(tok)
		case '[':
			ok = s.element(tok)
		default:
			ok = false
		}
		if !ok {
			return 0, false
		}
	}
	if s.pos >= len(data) {
		return 0, false
	}
	return s.pos, true
}

// LineColumn converts a byte offset in data into a 1-based line and
// column. The column counts bytes, so a multi-byte UTF-8 character
// advances it by more than one. Offsets outside data are clamped.
func LineColumn(data []byte, offset int) (line, col int) {
	offset = min(max(offset, 0), len(data))
	before := string(data[:offset])
	line = 1 + strings.Count(before, "\n")
	col = 1 + len(before)
	if i := strings.LastIndexByte(before, '\n'); i >= 0 {
		col = len(before) - i
	}
	return line, col
}

// split decodes the reference tokens of an RFC 6901 pointer.
func split(pointer string) ([]string, bool) {
	if pointer == "" {
		return nil, true
	}
	if pointer[0] != '/' {
		return nil, false
	}
	tokens := strings.Split(pointer[1:], "/")
	for i, t := range tokens {
		tokens[i] = strings.NewReplacer("~1", "/", "~0", "~").Replace(t)
	}
	return tokens, true
}

// A scanner walks JSON text. pos is the index of the next byte.
type scanner struct {
	data []byte
	pos  int
}

func (s *scanner) space() {
	for s.pos < len(s.data) {
		switch s.data[s.pos] {
		case ' ', '\t', '\n', '\r':
			s.pos++
		default:
			return
		}
	}
}

// expect consumes c after optional white space.
func (s *scanner) expect(c byte) bool {
	s.space()
	if s.pos < len(s.data) && s.data[s.pos] == c {
		s.pos++
		return true
	}
	return false
}

// member moves from the opening brace of an object to the value of
// its last member named name.
func (s *scanner) member(name string) bool {
	s.pos++ // '{'
	found := -1
	if s.expect('}') {
		return false
	}
	for {
		s.space()
		key, ok := s.str()
		if !ok || !s.expect(':') {
			return false
		}
		s.space()
		if key == name {
			found = s.pos
		}
		if !s.skip() {
			return false
		}
		if s.expect(',') {
			continue
		}
		if !s.expect('}') {
			return false
		}
		break
	}
	if found < 0 {
		return false
	}
	s.pos = found
	return true
}

// element moves from the opening bracket of an array to the element
// at the decimal index tok.
func (s *scanner) element(tok string) bool {
	if tok == "" || (len(tok) > 1 && tok[0] == '0') {
		return false
	}
	n, err := strconv.Atoi(tok)
	if err != nil || n < 0 {
		return false
	}
	s.pos++ // '['
	if s.expect(']') {
		return false
	}
	for i := 0; ; i++ {
		s.space()
		if i == n {
			return s.pos < len(s.data)
		}
		if !s.skip() {
			return false
		}
		if !s.expect(',') {
			return false
		}
	}
}

// str decodes the string starting at pos and moves past it.
func (s *scanner) str() (string, bool) {
	start := s.pos
	if !s.skipString() {
		return "", false
	}
	var v string
	if json.Unmarshal(s.data[start:s.pos], &v) != nil {
		return "", false
	}
	return v, true
}

// skipString moves past the string starting at pos.
func (s *scanner) skipString() bool {
	if s.pos >= len(s.data) || s.data[s.pos] != '"' {
		return false
	}
	for i := s.pos + 1; i < len(s.data); i++ {
		switch s.data[i] {
		case '\\':
			i++
		case '"':
			s.pos = i + 1
			return true
		}
	}
	return false
}

// skip moves past the value starting at pos.
func (s *scanner) skip() bool {
	if s.pos >= len(s.data) {
		return false
	}
	switch s.data[s.pos] {
	case '"':
		return s.skipString()
	case '{', '[':
		return s.skipComposite()
	}
	return s.skipLiteral()
}

// skipComposite moves past the object or array starting at pos.
func (s *scanner) skipComposite() bool {
	depth := 0
	for s.pos < len(s.data) {
		switch s.data[s.pos] {
		case '"':
			if !s.skipString() {
				return false
			}
			continue
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		}
		s.pos++
		if depth == 0 {
			return true
		}
	}
	return false
}

// skipLiteral moves past the number, true, false or null starting at
// pos. A literal ends at a delimiter.
func (s *scanner) skipLiteral() bool {
	start := s.pos
	for s.pos < len(s.data) {
		switch s.data[s.pos] {
		case ',', '}', ']', ' ', '\t', '\n', '\r':
			return s.pos > start
		}
		s.pos++
	}
	return s.pos > start
}
