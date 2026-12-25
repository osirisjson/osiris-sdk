// OSIRIS JSON SDK - messages of schema errors.

package schema

import (
	"fmt"
	"strings"
)

// Message describes the failed assertion with schema-defined text only,
// never with instance values, so it is safe to log.
func (e Error) Message() string {
	switch e.Keyword {
	case "required":
		return fmt.Sprintf("missing required property %q", e.Detail)
	case "type":
		return "expected type " + strings.ReplaceAll(e.Detail, ",", " or ")
	case "pattern":
		// The pattern is printed as written in the schema; quoting
		// it with %q would double every backslash.
		return "value does not match pattern " + e.Detail
	case "format":
		return fmt.Sprintf("value is not a valid %s", e.Detail)
	case "enum":
		return "value is not one of the allowed values"
	case "const":
		return "value is not the required constant"
	case "minLength":
		return "string is shorter than " + e.Detail + " characters"
	case "minItems":
		return "array has fewer than " + e.Detail + " items"
	case "uniqueItems":
		return "array items are not unique"
	case "propertyNames":
		return "property name is not allowed"
	case "false":
		return "value is not allowed"
	}
	return "value is not valid against keyword " + e.Keyword
}
