// OSIRIS JSON SDK - taxonomy source discovery and loading.
//
// load reads the source files a check needs from the taxonomy root:
// every naming/*.json schema, every resources/<family>/*.json module
// and log/log.json. Files directly under the root are generated and
// never read; other files, such as README.md, are ignored. Each file is
// decoded with the schema package parsing contract and scanned for
// duplicate member names, which that contract would otherwise resolve
// silently to the last value.

package taxonomy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"

	"go.osirisjson.org/sdk/internal/schema"
)

// Paths of the fixed source files.
const (
	sharedNaming   = "naming/properties.json"
	resourceNaming = "naming/resources.json"
	logContract    = "log/log.json"
)

// A file is one source file. decoded is false when the file is not
// valid JSON, which has already been reported; doc is then nil. A
// decoded file can also hold the JSON value null, so doc alone does
// not tell the two apart.
type file struct {
	path    string
	data    []byte
	decoded bool
	doc     any
}

// A family is one directory under resources/ and its modules, sorted
// by path.
type family struct {
	name    string
	modules []*file
}

// A source is the decoded taxonomy root.
type source struct {
	naming   map[string]*file // by path, every naming/*.json
	families []*family        // sorted by name
	log      *file            // nil if missing
}

// load reads the taxonomy sources from fsys and reports T-SRC findings.
func (r *run) load(fsys fs.FS) (*source, error) {
	src := &source{naming: make(map[string]*file)}
	names, err := jsonFiles(fsys, "naming")
	if err != nil {
		return nil, err
	}
	for _, p := range names {
		f, err := r.read(fsys, p)
		if err != nil {
			return nil, err
		}
		src.naming[p] = f
	}
	for _, p := range []string{sharedNaming, resourceNaming} {
		if src.naming[p] == nil {
			r.report("T-SRC-003", p, "", "required naming schema is missing")
		}
	}
	if err := r.loadFamilies(fsys, src); err != nil {
		return nil, err
	}
	if _, err := fs.Stat(fsys, logContract); errors.Is(err, fs.ErrNotExist) {
		r.report("T-SRC-003", logContract, "",
			"the operational log contract is missing")
	} else if src.log, err = r.read(fsys, logContract); err != nil {
		return nil, err
	}
	return src, nil
}

// loadFamilies reads every resources/<family>/*.json module.
func (r *run) loadFamilies(fsys fs.FS, src *source) error {
	entries, err := fs.ReadDir(fsys, "resources")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("taxonomy: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := path.Join("resources", e.Name())
		paths, err := jsonFiles(fsys, dir)
		if err != nil {
			return err
		}
		if len(paths) == 0 {
			continue
		}
		fam := &family{name: e.Name()}
		for _, p := range paths {
			f, err := r.read(fsys, p)
			if err != nil {
				return err
			}
			fam.modules = append(fam.modules, f)
		}
		src.families = append(src.families, fam)
	}
	if len(src.families) == 0 {
		r.report("T-SRC-003", "resources/", "",
			"no resource module found under resources/<family>/")
	}
	return nil
}

// jsonFiles returns the sorted paths of the .json files directly in
// dir, or none if dir does not exist.
func jsonFiles(fsys fs.FS, dir string) ([]string, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("taxonomy: %w", err)
	}
	var out []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".json") {
			out = append(out, path.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

// read decodes the file at p, reporting invalid JSON and duplicate
// member names.
func (r *run) read(fsys fs.FS, p string) (*file, error) {
	data, err := fs.ReadFile(fsys, p)
	if err != nil {
		return nil, fmt.Errorf("taxonomy: %w", err)
	}
	f := &file{path: p, data: data}
	doc, err := schema.Decode(data)
	if err != nil {
		r.report("T-SRC-001", p, "", err.Error())
		return f, nil
	}
	for _, d := range duplicateMembers(data) {
		r.report("T-SRC-002", p, d, "member name repeated in the same object")
	}
	f.doc, f.decoded = doc, true
	return f, nil
}

// duplicateMembers returns the JSON Pointer of every repeated member
// of an object in data, which must be valid JSON.
func duplicateMembers(data []byte) []string {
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
					dups = append(dups, top.ptr+"/"+escape(name))
				}
				top.names[name] = true
				top.key, top.wantKey = name, false
				continue
			case top.obj:
				p = top.ptr + "/" + escape(top.key)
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

// escape encodes s as one RFC 6901 reference token.
func escape(s string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(s)
}

// ptr joins reference tokens into a JSON Pointer.
func ptr(tokens ...any) string {
	var b strings.Builder
	for _, t := range tokens {
		b.WriteByte('/')
		switch v := t.(type) {
		case int:
			b.WriteString(strconv.Itoa(v))
		case string:
			b.WriteString(escape(v))
		}
	}
	return b.String()
}

// object returns v as an object, or nil.
func object(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// str returns v as a non-empty string.
func str(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok && s != ""
}

// stringList returns v as a list of strings, or false if v is not an
// array or holds a value that is not a string.
func stringList(v any) ([]string, bool) {
	a, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(a))
	for _, e := range a {
		s, ok := e.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// sortedKeys returns the keys of m in sorted order.
func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// escapeFragment percent-encodes the JSON Pointer p for use as a URI
// fragment.
func escapeFragment(p string) string {
	return (&url.URL{Fragment: p}).EscapedFragment()
}
