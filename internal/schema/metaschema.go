// OSIRIS JSON SDK - embedded JSON Schema Draft 2020-12 meta-schemas.
//
// The official Draft 2020-12 meta-schema and its seven vocabulary
// meta-schemas are embedded unmodified from metaschema/draft2020-12
// (see metaschema/SOURCE.md for the upstream revision and license).
// They are verified against the digests below and compiled once, on
// first use, by the same evaluator they check. Compiler.Compile
// validates every registered resource against them after the
// resources compile with the supported keyword subset.

package schema

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"sync"
)

//go:embed metaschema/draft2020-12
var metaFS embed.FS

// metaFile is one embedded meta-schema: the URI it is registered
// under (its $id), its embedded path and its SHA-256 digest.
type metaFile struct {
	uri, path, sha256 string
}

const metaBase = "https://json-schema.org/draft/2020-12/"

var metaFiles = []metaFile{
	{metaBase + "schema", "schema.json",
		"41da76f5afb7ce062d248f762463a92f7ca47e4e0f905b224ba6afeef91ded0f"},
	{metaBase + "meta/core", "meta/core.json",
		"21f79d143fab1f180245c331e5657057045b36794d41fe151e6e4fed65035299"},
	{metaBase + "meta/applicator", "meta/applicator.json",
		"bf273b26f9f735b93ece78f2b61b36676e1d122ce78ab37ad5a2e45dfa1ca2b1"},
	{metaBase + "meta/unevaluated", "meta/unevaluated.json",
		"fc99f32188da41689a9382af174dd42e8b255e4374965c157b8286556b4ab2bc"},
	{metaBase + "meta/validation", "meta/validation.json",
		"e921c5b79264d3689af01c1af1ffdf692e09f1c45df90a0f08eb7288c9acdeab"},
	{metaBase + "meta/meta-data", "meta/meta-data.json",
		"c664d438a84d58889c8edecd248ce2f945a4bc0e3b087323b11303dc136abfbe"},
	{metaBase + "meta/format-annotation", "meta/format-annotation.json",
		"5c79404f831dd905c0f40fefac7c6f3e51bf3729b4a876a5c2020178d97f3bcc"},
	{metaBase + "meta/content", "meta/content.json",
		"a10456605b2b5bb12a1b4dcfc0300f02f54d3e8bb3646bed7724583866627682"},
}

// knownVocabularies are the Draft 2020-12 vocabularies a $vocabulary
// keyword may require. The evaluator implements a keyword subset of
// them and rejects every other keyword at compile time.
var knownVocabularies = map[string]bool{
	metaBase + "vocab/core":              true,
	metaBase + "vocab/applicator":        true,
	metaBase + "vocab/unevaluated":       true,
	metaBase + "vocab/validation":        true,
	metaBase + "vocab/meta-data":         true,
	metaBase + "vocab/format-annotation": true,
	metaBase + "vocab/format-assertion":  true,
	metaBase + "vocab/content":           true,
}

var (
	metaOnce   sync.Once
	metaSchema *Schema
	metaErr    error
)

// dialectMetaSchema returns the compiled Draft 2020-12 meta-schema.
func dialectMetaSchema() (*Schema, error) {
	metaOnce.Do(func() {
		metaSchema, metaErr = compileMetaSchema()
	})
	return metaSchema, metaErr
}

// newMetaCompiler returns a Compiler holding the verified embedded
// meta-schemas.
func newMetaCompiler() (*Compiler, error) {
	c := NewCompiler()
	for _, f := range metaFiles {
		data, err := metaFS.ReadFile("metaschema/draft2020-12/" + f.path)
		if err != nil {
			return nil, fmt.Errorf("meta-schema %s: %w", f.uri, err)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != f.sha256 {
			return nil, fmt.Errorf("meta-schema %s: digest mismatch", f.uri)
		}
		if err := c.AddResource(f.uri, data); err != nil {
			return nil, fmt.Errorf("meta-schema %s: %w", f.uri, err)
		}
	}
	return c, nil
}

func compileMetaSchema() (*Schema, error) {
	c, err := newMetaCompiler()
	if err != nil {
		return nil, err
	}
	s, err := c.compile(Dialect, nil)
	if err != nil {
		return nil, fmt.Errorf("meta-schema: %w", err)
	}
	return s, nil
}

// checkMetaSchema validates every resource against meta and returns
// an ErrMetaSchema CompileError for the first resource, in
// registration URI order, that does not conform.
func checkMetaSchema(meta *Schema, res []*resource) error {
	for _, r := range res {
		errs, err := meta.Validate(context.Background(), r.doc, Limits{})
		if err != nil {
			return &CompileError{Err: ErrMetaSchema, Resource: r.uri,
				Detail: "meta-schema check did not complete: " + err.Error()}
		}
		if len(errs) == 0 {
			continue
		}
		first := errs[0]
		return &CompileError{Err: ErrMetaSchema, Resource: r.uri,
			Location: first.InstanceLocation,
			Detail: fmt.Sprintf("%d meta-schema assertion(s) failed, first %s",
				len(errs), describeMetaError(first)),
			MetaErrors: errs}
	}
	return nil
}

// describeMetaError renders the failed meta-schema keyword of e.
func describeMetaError(e Error) string {
	s := quote(e.Keyword)
	if e.Detail != "" {
		s += " (" + e.Detail + ")"
	}
	return s + " at " + e.SchemaResource + displayLoc(e.KeywordLocation)
}
