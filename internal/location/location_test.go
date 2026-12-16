// OSIRIS JSON SDK - tests for diagnostic location mapping.

package location

import "testing"

const doc = `{
  "version": "1.0.0",
  "a/b": {"m~n": [10, {"k": "x\"y"}, []]},
  "dup": 1,
  "topology": {
    "resources": [
      {"id": "r1", "name": "test t"},
      {"id": "r2"}
    ]
  },
  "dup": [true, null, -1.5e3]
}`

func TestOffset(t *testing.T) {
	tests := []struct {
		pointer string
		want    string // text expected at the offset
	}{
		{"", "{\n"},
		{"/version", `"1.0.0"`},
		{"/a~1b", `{"m~n"`},
		{"/a~1b/m~0n", `[10,`},
		{"/a~1b/m~0n/0", `10,`},
		{"/a~1b/m~0n/1/k", `"x\"y"`},
		{"/a~1b/m~0n/2", `[]]`},
		{"/topology/resources/1", `{"id": "r2"}`},
		{"/topology/resources/0/name", `"tes`},
		{"/dup", `[true`}, // last member wins
		{"/dup/2", `-1.5e3`},
	}
	for _, tt := range tests {
		off, ok := Offset([]byte(doc), tt.pointer)
		if !ok {
			t.Errorf("%q: not found", tt.pointer)
			continue
		}
		if got := doc[off:min(off+len(tt.want), len(doc))]; got != tt.want {
			t.Errorf("%q: at offset %d found %q, want %q",
				tt.pointer, off, got, tt.want)
		}
	}
}

func TestOffsetNotFound(t *testing.T) {
	for _, p := range []string{
		"version", "/missing", "/version/0", "/topology/resources/2",
		"/topology/resources/01", "/topology/resources/-",
		"/topology/resources/-1", "/a~1b/m~0n/2/0", "/dup/x",
	} {
		if off, ok := Offset([]byte(doc), p); ok {
			t.Errorf("%q: found at %d", p, off)
		}
	}
	for _, data := range []string{"", "   ", `{"a": `, `{"a" 1}`, `["x`} {
		if _, ok := Offset([]byte(data), "/a"); ok {
			t.Errorf("%q: found /a", data)
		}
	}
}

func TestLineColumn(t *testing.T) {
	data := []byte("ab\ncd\n\xc3\xa9x")
	tests := []struct{ offset, line, col int }{
		{-3, 1, 1}, {0, 1, 1}, {2, 1, 3}, {3, 2, 1}, {5, 2, 3},
		{6, 3, 1}, {8, 3, 3}, {99, 3, 4},
	}
	for _, tt := range tests {
		line, col := LineColumn(data, tt.offset)
		if line != tt.line || col != tt.col {
			t.Errorf("offset %d: %d:%d, want %d:%d",
				tt.offset, line, col, tt.line, tt.col)
		}
	}
}
