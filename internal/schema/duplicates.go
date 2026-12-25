// OSIRIS JSON SDK - repeated member names.
//
// [Decode] keeps the last value of a repeated member name, so a
// repetition is invisible in the decoded value. DuplicateMembers reads
// the bytes instead, for sources and log records, in which a repeated
// name is an error.

package schema

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// DuplicateMembers returns the JSON Pointer of every repeated member
// of an object in data, which must be valid JSON.
func DuplicateMembers(data []byte) []string {
	type frame struct {
		ptr     string
		obj     bool
		wantKey bool   // obj: the next token is a member name
		key     string // obj: name of the member being read
		index   int    // array: index of the next element
		names   map[string]bool
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var stack []*frame
	var dups []string
	for {
		tok, err := dec.Token()
		if err != nil {
			return dups // io.EOF, data is otherwise valid
		}
		if d, ok := tok.(json.Delim); ok && (d == '}' || d == ']') {
			stack = stack[:len(stack)-1]
			continue
		}
		var p string
		if len(stack) > 0 {
			top := stack[len(stack)-1]
			switch {
			case top.obj && top.wantKey:
				name, _ := tok.(string)
				if top.names[name] {
					dups = append(dups, loc(top.ptr, name))
				}
				top.names[name] = true
				top.key, top.wantKey = name, false
				continue
			case top.obj:
				p = loc(top.ptr, top.key)
				top.wantKey = true
			default:
				p = top.ptr + "/" + strconv.Itoa(top.index)
				top.index++
			}
		}
		if d, ok := tok.(json.Delim); ok {
			stack = append(stack, &frame{ptr: p, obj: d == '{',
				wantKey: d == '{', names: make(map[string]bool)})
		}
	}
}
