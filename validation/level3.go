// OSIRIS JSON SDK - Level 3 domain advice.
//
// OSIRIS JSON validation Level 3 compares resources with the resource
// types of the embedded OSIRIS JSON Lexicon catalog. It runs for the
// strict profile after Level 1 found no errors, whatever Level 2 found:
// its rules use no references between objects. Its findings are
// warnings and info and never fail a document.
//
// Rules run in this order, each in document order:
//
//  1. Resource types (V-DOM-001): a type the catalog does not define,
//     in a category it covers. A type of any other category, such as a
//     compute type when the catalog holds only network types, gets no
//     finding, because the catalog cannot tell whether it is
//     standard. Custom "osiris." types get none either.
//  2. Property values (V-DOM-004): a value in the properties of a known
//     type that fails the property profile of that type. Whether a
//     property outside the profile is allowed is for the profile to say.
//
// The catalog defines no connection or group types, so those types are
// not checked. Messages quote only text of the catalog, never of the
// document.

package validation

import (
	"context"
	"errors"

	"go.osirisjson.org/sdk/internal/schema"
)

// level3Codes lists every code Level 3 can emit.
var level3Codes = []string{codeUnknownResourceType, codePropertyProfile}

// level3 runs the Level 3 rules on doc, which passed Level 1. The
// engine has a catalog.
func (e *Engine) level3(ctx context.Context, doc any, lim schema.Limits) ([]Diagnostic, error) {
	root, _ := doc.(map[string]any)
	topology, _ := root["topology"].(map[string]any)
	resources := newScope(topology, "resources")

	var types, properties []Diagnostic
	for i, r := range resources.items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name, _ := r["type"].(string)
		def, known := e.catalog.Lookup(name)
		if !known {
			if e.catalog.Covers(name) {
				types = append(types, e.diagnostic(codeUnknownResourceType,
					resources.at(i, "type"),
					"the OSIRIS JSON Lexicon does not define this resource type"))
			}
			continue
		}
		props, present := r["properties"]
		if def.Profile == nil || !present {
			continue
		}
		errs, err := def.Profile.Validate(ctx, props, lim)
		if errors.Is(err, schema.ErrBudgetExceeded) {
			return nil, ErrBudgetExceeded
		}
		if err != nil {
			return nil, err
		}
		found := make([]Diagnostic, 0, len(errs))
		for _, se := range errs {
			d := e.diagnostic(codePropertyProfile,
				resources.at(i, "properties")+se.InstanceLocation,
				"differs from the property profile of "+def.Name+": "+
					schemaMessage(se))
			d.Keyword = se.Keyword
			d.SchemaPointer = def.ProfileLocation + se.KeywordLocation
			found = append(found, d)
		}
		sortByLocation(found)
		properties = append(properties, found...)
	}
	return append(types, properties...), nil
}
