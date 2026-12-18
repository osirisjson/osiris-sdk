// OSIRIS JSON SDK - tests for the embedded Draft 2020-12 meta-schemas,
// the meta-schema check in Compile, $vocabulary, $dynamicAnchor and
// $dynamicRef, exclusiveMinimum and the regex and uri-reference
// formats.

package schema

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func TestMetaSchemaDigests(t *testing.T) {
	if _, err := newMetaCompiler(); err != nil {
		t.Fatal(err)
	}
	listed := make(map[string]bool, len(metaFiles))
	for _, f := range metaFiles {
		listed["metaschema/draft2020-12/"+f.path] = true
	}
	err := fs.WalkDir(metaFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !listed[p] {
			t.Errorf("embedded file %s has no digest in metaFiles", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMetaSchemasConformToThemselves(t *testing.T) {
	c, err := newMetaCompiler()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Compile(Dialect); err != nil {
		t.Fatalf("meta-schemas fail their own check: %v", err)
	}
}

func TestMetaSchemaRejects(t *testing.T) {
	tests := []struct {
		name     string
		schema   string
		location string // first failing schema location
		keyword  string // first failing meta-schema keyword
		metaLoc  string // its location in the meta-schema resource
	}{
		{"duplicate required", `{"required": ["a", "a"]}`,
			"/required", "uniqueItems", "/$defs/stringArray/uniqueItems"},
		{"duplicate type", `{"type": ["string", "string"]}`,
			"/type", "anyOf", "/properties/type/anyOf"},
		{"empty type list", `{"type": []}`,
			"/type", "anyOf", "/properties/type/anyOf"},
		{"title not a string", `{"title": 1}`,
			"/title", "type", "/properties/title/type"},
		{"deprecated not a boolean", `{"deprecated": "yes"}`,
			"/deprecated", "type", "/properties/deprecated/type"},
		{"examples not an array", `{"examples": {}}`,
			"/examples", "type", "/properties/examples/type"},
		{"$comment not a string", `{"$comment": 1}`,
			"/$comment", "type", "/properties/$comment/type"},
		{"nested through properties", `{"properties": {"a": {"description": 2}}}`,
			"/properties/a/description", "type", "/properties/description/type"},
		{"nested through $defs and items", `{"$defs": {"a": {"items": {"title": []}}}}`,
			"/$defs/a/items/title", "type", "/properties/title/type"},
		{"anchor name syntax", `{"$dynamicAnchor": "1bad"}`,
			"/$dynamicAnchor", "pattern", "/$defs/anchorString/pattern"},
		{"vocabulary key not a URI", `{"$vocabulary": {"core": false}}`,
			"/$vocabulary/core", "propertyNames",
			"/properties/$vocabulary/propertyNames"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Compile([]byte(tt.schema))
			checkCompileError(t, err, ErrMetaSchema, "", tt.location, "")
			var ce *CompileError
			errors.As(err, &ce)
			if len(ce.MetaErrors) == 0 {
				t.Fatal("no MetaErrors")
			}
			got := ce.MetaErrors[0]
			if got.InstanceLocation != tt.location || got.Keyword != tt.keyword ||
				got.KeywordLocation != tt.metaLoc {
				t.Errorf("first meta error %+v, want (%q, %q, %q)", got,
					tt.location, tt.keyword, tt.metaLoc)
			}
		})
	}
}

func TestMetaSchemaReportsEveryFailure(t *testing.T) {
	_, err := Compile([]byte(`{"title": 1, "description": 2,
		"properties": {"a": {"required": ["x", "x"]}}}`))
	var ce *CompileError
	if !errors.As(err, &ce) || !errors.Is(err, ErrMetaSchema) {
		t.Fatalf("got %v, want ErrMetaSchema", err)
	}
	var locs []string
	for _, e := range ce.MetaErrors {
		locs = append(locs, e.InstanceLocation)
	}
	// Meta-schema evaluation order: the applicator vocabulary before
	// the meta-data vocabulary, properties in name order.
	want := "/properties/a/required /description /title"
	if got := strings.Join(locs, " "); got != want {
		t.Errorf("failures at %q, want %q", got, want)
	}
}

func TestMetaSchemaErrorNamesResource(t *testing.T) {
	_, err := newCompiler(t, map[string]string{
		propsURI:   `{"$defs": {"a": {"type": "string"}}}`,
		networkURI: `{"$ref": "properties.json", "title": false}`,
	}).Compile(propsURI)
	checkCompileError(t, err, ErrMetaSchema, networkURI, "/title", "")
}

func TestMetaSchemaErrorMessage(t *testing.T) {
	_, err := Compile([]byte(`{"properties": {"a": {"title": 1}}}`))
	want := "schema does not conform to the Draft 2020-12 meta-schema: " +
		`1 meta-schema assertion(s) failed, first "type" (string) at ` +
		"https://json-schema.org/draft/2020-12/meta/meta-data" +
		"#/properties/title/type at #/properties/a/title"
	if err == nil || err.Error() != want {
		t.Errorf("got  %v\nwant %s", err, want)
	}
}

func TestUnsupportedBeforeMetaSchema(t *testing.T) {
	// A pattern RE2 cannot compile is a supported-subset failure
	// even though the regex format of the meta-schema rejects it too.
	_, err := Compile([]byte(`{"pattern": "(?<=a)b", "title": 1}`))
	if !errors.Is(err, ErrUnsupported) {
		t.Errorf("got %v, want ErrUnsupported", err)
	}
}

func TestVocabulary(t *testing.T) {
	core := `"https://json-schema.org/draft/2020-12/vocab/core"`
	tests := []struct {
		name   string
		schema string
		want   error
	}{
		{"known required", `{"$vocabulary": {` + core + `: true}}`, nil},
		{"unknown optional", `{"$vocabulary":
			{"https://example.com/vocab/x": false}}`, nil},
		{"unknown required", `{"$vocabulary":
			{"https://example.com/vocab/x": true}}`, ErrUnsupported},
		{"not a boolean", `{"$vocabulary": {` + core + `: 1}}`, ErrInvalidSchema},
		{"not an object", `{"$vocabulary": []}`, ErrInvalidSchema},
		{"below the root", `{"not": {"$vocabulary": {}}}`, ErrUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Compile([]byte(tt.schema))
			if tt.want == nil && err != nil || !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
		})
	}
}

// Extending a generic list through $dynamicRef: list.json accepts any
// item, strings.json overrides the "item" anchor with strings only.
const (
	listURI    = "https://example.com/list.json"
	stringsURI = "https://example.com/strings.json"
	listSchema = `{
  "type": "array",
  "items": {"$dynamicRef": "#item"},
  "$defs": {"item": {"$dynamicAnchor": "item"}}
}`
	stringsSchema = `{
  "$ref": "list.json",
  "$defs": {"item": {"$dynamicAnchor": "item", "type": "string"}}
}`
)

func TestDynamicRefExtends(t *testing.T) {
	c := newCompiler(t, map[string]string{
		listURI: listSchema, stringsURI: stringsSchema})
	list := mustCompile(t, c, listURI)
	if errs := validate(t, list, `["a", 1]`); len(errs) != 0 {
		t.Errorf("list: %+v, want valid", errs)
	}
	strs := mustCompile(t, c, stringsURI)
	errs := validate(t, strs, `["a", 1]`)
	want := Error{InstanceLocation: "/1", SchemaResource: stringsURI,
		KeywordLocation: "/$defs/item/type", Keyword: "type", Detail: "string"}
	if len(errs) != 1 || errs[0] != want {
		t.Errorf("strings: %+v, want [%+v]", errs, want)
	}
}

func TestDynamicRefStatic(t *testing.T) {
	tests := []struct {
		name     string
		schema   string
		instance string
		valid    bool
	}{
		{"pointer fragment is a plain reference", `{"$defs": {"s": {"type": "string"}},
			"$dynamicRef": "#/$defs/s"}`, `1`, false},
		{"$ref to a dynamic anchor", `{"$defs": {"s": {"$dynamicAnchor": "s",
			"type": "string"}}, "$ref": "#s"}`, `"a"`, true},
		{"dynamic anchor at the root", `{"$dynamicAnchor": "node",
			"properties": {"next": {"$dynamicRef": "#node"}}, "type": "object"}`,
			`{"next": {"next": 1}}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Compile([]byte(tt.schema))
			if err != nil {
				t.Fatal(err)
			}
			if got := len(validate(t, s, tt.instance)) == 0; got != tt.valid {
				t.Errorf("valid = %v, want %v", got, tt.valid)
			}
		})
	}
}

func TestDynamicRefCompileErrors(t *testing.T) {
	tests := []struct {
		name     string
		schema   string
		want     error
		location string
		keyword  string
	}{
		{"undefined anchor", `{"$dynamicRef": "#missing"}`,
			ErrUnresolvedRef, "", "$dynamicRef"},
		{"duplicate anchor", `{"$dynamicAnchor": "a",
			"$defs": {"b": {"$dynamicAnchor": "a"}}}`,
			ErrInvalidSchema, "", "$dynamicAnchor"}, // $defs compiles first
		{"not a string", `{"$dynamicRef": 1}`,
			ErrInvalidSchema, "", "$dynamicRef"},
		{"empty anchor", `{"$dynamicAnchor": ""}`,
			ErrInvalidSchema, "", "$dynamicAnchor"},
		{"cycle without progress", `{"$dynamicAnchor": "a",
			"$dynamicRef": "#a"}`, ErrRefCycle, "", "$dynamicRef"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Compile([]byte(tt.schema))
			checkCompileError(t, err, tt.want, "", tt.location, tt.keyword)
		})
	}
}

func TestDynamicRefCycleThroughOtherResource(t *testing.T) {
	// From list.json its own "item" anchor is outermost and ends the
	// evaluation. From loop.json, loop.json is outermost, so the
	// $dynamicRef of list.json picks loop.json, which applies list.json
	// in place again.
	loopURI := "https://example.com/loop.json"
	c := newCompiler(t, map[string]string{
		listURI: `{"$dynamicRef": "#item",
			"$defs": {"item": {"$dynamicAnchor": "item"}}}`,
		loopURI: `{"$dynamicAnchor": "item", "$ref": "list.json"}`,
	})
	mustCompile(t, c, listURI)
	_, err := c.Compile(loopURI)
	checkCompileError(t, err, ErrRefCycle, loopURI, "", "$ref")
}

func TestExclusiveMinimum(t *testing.T) {
	s, err := Compile([]byte(`{"exclusiveMinimum": 1.5}`))
	if err != nil {
		t.Fatal(err)
	}
	for inst, valid := range map[string]bool{
		`1.5`: false, `1.50`: false, `1.500001`: true, `-2`: false, `2`: true,
		`"x"`: true,
	} {
		errs := validate(t, s, inst)
		if (len(errs) == 0) != valid {
			t.Errorf("%s: errors %+v, want valid %v", inst, errs, valid)
		}
		if len(errs) == 1 && errs[0].Detail != "1.5" {
			t.Errorf("%s: detail %q, want 1.5", inst, errs[0].Detail)
		}
	}
}

func TestRegexFormatIsRE2(t *testing.T) {
	s, err := Compile([]byte(`{"format": "regex"}`))
	if err != nil {
		t.Fatal(err)
	}
	for inst, valid := range map[string]bool{
		`"^[a-z]+$"`: true, `"\\d+"`: true, `"(?P<n>a)"`: true,
		`"(?=a)"`: false, `"(a)\\1"`: false, `"(?<=a)b"`: false,
	} {
		if got := len(validate(t, s, inst)) == 0; got != valid {
			t.Errorf("%s: valid = %v, want %v", inst, got, valid)
		}
	}
}

// TestDynamicRefOnlySelectedAnchorsCycle covers anchors that the
// registered resources define but that no dynamic scope reachable from
// the entry selects: they must not be reported as cycles.
func TestDynamicRefOnlySelectedAnchorsCycle(t *testing.T) {
	const (
		aURI = "https://example.com/a.json"
		bURI = "https://example.com/b.json"
		cURI = "https://example.com/c.json"
	)
	resources := map[string]string{
		// a.json accepts strings; its "t" anchor would loop through
		// b.json, but only a scope where a.json is outermost picks it.
		aURI: `{"type": "string",
			"$defs": {"t": {"$dynamicAnchor": "t", "$ref": "b.json"}}}`,
		// b.json accepts integers: alone, it picks its own "t".
		bURI: `{"$dynamicRef": "#t",
			"$defs": {"t": {"$dynamicAnchor": "t", "type": "integer"}}}`,
		// c.json reaches a.json's anchor, but its own "t" is outermost.
		cURI: `{"$ref": "a.json#/$defs/t",
			"$defs": {"t": {"$dynamicAnchor": "t", "type": "boolean"}}}`,
	}
	c := newCompiler(t, resources)
	tests := []struct {
		entry, valid, invalid string
	}{
		{aURI, `"x"`, `1`},
		{bURI, `1`, `"x"`},
		{cURI, `true`, `1`},
	}
	for _, tt := range tests {
		s := mustCompile(t, c, tt.entry)
		if errs := validate(t, s, tt.valid); len(errs) != 0 {
			t.Errorf("%s with %s: %+v", tt.entry, tt.valid, errs)
		}
		if errs := validate(t, s, tt.invalid); len(errs) == 0 {
			t.Errorf("%s with %s: want an error", tt.entry, tt.invalid)
		}
	}
	// Entered directly, a.json's anchor is outermost and does loop.
	_, err := c.Compile(aURI + "#/$defs/t")
	checkCompileError(t, err, ErrRefCycle, aURI, "/$defs/t", "$ref")
}

func TestCycleNamesTheClosingReference(t *testing.T) {
	tests := []struct {
		name, schema, location, keyword string
	}{
		{"$dynamicRef beside a valid $ref", `{"$ref": "#/$defs/ok",
			"$dynamicRef": "#", "$defs": {"ok": true}}`, "", "$dynamicRef"},
		{"$ref beside a valid $dynamicRef", `{"$dynamicRef": "#/$defs/ok",
			"$ref": "#", "$defs": {"ok": true}}`, "", "$ref"},
		{"applicator beside a valid $ref", `{"$ref": "#/$defs/ok",
			"allOf": [{"$ref": "#"}], "$defs": {"ok": true}}`, "/allOf/0", "$ref"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Compile([]byte(tt.schema))
			checkCompileError(t, err, ErrRefCycle, "", tt.location, tt.keyword)
		})
	}
}

// TestEncodedPointerFragment checks that a percent-encoded "/" starts
// a JSON Pointer, not an anchor name, for $ref, $dynamicRef and the
// compile entry alike.
func TestEncodedPointerFragment(t *testing.T) {
	for _, frag := range []string{"/$defs/unused", "%2F$defs%2Funused"} {
		t.Run(frag, func(t *testing.T) {
			for _, k := range []string{"$ref", "$dynamicRef"} {
				_, err := Compile([]byte(`{"$defs": {"unused": {"` + k +
					`": "#` + frag + `"}}}`))
				checkCompileError(t, err, ErrRefCycle, "", "/$defs/unused", k)
			}
			s, err := Compile([]byte(`{"$defs": {"s": {"type": "string"}},
				"$dynamicRef": "#` + strings.ReplaceAll(frag, "unused", "s") + `"}`))
			if err != nil {
				t.Fatal(err)
			}
			if errs := validate(t, s, `1`); len(errs) != 1 {
				t.Errorf("want one error, got %+v", errs)
			}
			c := newCompiler(t, map[string]string{propsURI: `{"$defs":
				{"unused": {"type": "string"}}}`})
			mustCompile(t, c, propsURI+"#"+frag)
		})
	}
}
