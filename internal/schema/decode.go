// OSIRIS JSON SDK - JSON decoding for schema evaluation.
//
// Decode turns input bytes into the generic value tree the evaluator
// walks: nil, bool, string, json.Number, []any and map[string]any.
// Numbers stay as their exact decimal text (json.Number) so no value
// is rounded through float64.
//
// Parsing contract (subject to the Phase 1 parsing decision):
//   - input must be valid UTF-8; a byte order mark is rejected
//   - exactly one JSON value; trailing non-whitespace is rejected
//   - duplicate object member names keep the last value, matching
//     JSON.parse in the current TypeScript reference

package schema

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

// A SyntaxError reports input that is not a single well-formed JSON
// value. Offset is the byte offset where the problem was detected.
// The message never includes input content.
type SyntaxError struct {
	Offset int64
	msg    string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("json syntax error at byte %d: %s", e.Offset, e.msg)
}

// Reason describes the problem without its offset.
func (e *SyntaxError) Reason() string { return e.msg }

// Decode parses data as exactly one JSON value.
func Decode(data []byte) (any, error) {
	if bytes.HasPrefix(data, []byte("\xef\xbb\xbf")) {
		return nil, &SyntaxError{0, "byte order mark not allowed"}
	}
	if !utf8.Valid(data) {
		return nil, &SyntaxError{int64(invalidUTF8Offset(data)),
			"invalid UTF-8"}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, toSyntaxError(err, dec.InputOffset())
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, &SyntaxError{dec.InputOffset(),
			"unexpected data after top-level value"}
	}
	return v, nil
}

func toSyntaxError(err error, offset int64) error {
	var se *json.SyntaxError
	if errors.As(err, &se) {
		return &SyntaxError{se.Offset, "malformed JSON"}
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return &SyntaxError{offset, "unexpected end of input"}
	}
	return &SyntaxError{offset, "malformed JSON"}
}

func invalidUTF8Offset(data []byte) int {
	for i := 0; i < len(data); {
		r, n := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && n <= 1 {
			return i
		}
		i += n
	}
	return len(data)
}
