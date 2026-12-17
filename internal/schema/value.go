// OSIRIS JSON SDK - JSON value helpers: type names, exact numeric
// comparison and deep equality.
//
// JSON Schema compares numbers by mathematical value (1, 1.0 and 1e0
// are equal; 1.0 is an integer). Numbers are reduced to a canonical
// decimal form (sign, significant digits, exponent) instead of being
// parsed into float64 or big.Rat, so huge exponents such as 1e999999
// cost no more than their text length, both for equality and for the
// ordering used by minimum and maximum.

package schema

import (
	"encoding/json"
	"math/big"
	"sort"
	"strings"
)

// typeOf returns the JSON Schema type name of v. Integers report
// "number"; use isInteger to distinguish them.
func typeOf(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case json.Number:
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "unknown"
}

// canonicalNumber returns a canonical text form of the JSON number s
// such that two numbers are mathematically equal exactly when their
// canonical forms are equal. s must satisfy the JSON number grammar.
func canonicalNumber(s string) string {
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")

	mant, expPart := s, ""
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		mant, expPart = s[:i], s[i+1:]
	}
	intPart, frac := mant, ""
	if i := strings.IndexByte(mant, '.'); i >= 0 {
		intPart, frac = mant[:i], mant[i+1:]
	}
	exp := new(big.Int)
	if expPart != "" {
		exp.SetString(strings.TrimPrefix(expPart, "+"), 10)
	}
	exp.Sub(exp, big.NewInt(int64(len(frac))))

	digits := strings.TrimLeft(intPart+frac, "0")
	if digits == "" {
		return "0"
	}
	trimmed := strings.TrimRight(digits, "0")
	exp.Add(exp, big.NewInt(int64(len(digits)-len(trimmed))))

	sign := ""
	if neg {
		sign = "-"
	}
	return sign + trimmed + "e" + exp.String()
}

// compareCanonical compares two canonical numbers from
// canonicalNumber by value and returns -1, 0 or +1.
func compareCanonical(a, b string) int {
	if a == b {
		return 0
	}
	sa, sb := signOf(a), signOf(b)
	if sa != sb {
		return cmpInt(sa, sb)
	}
	if sa == 0 {
		return 0
	}
	c := compareMagnitude(strings.TrimPrefix(a, "-"),
		strings.TrimPrefix(b, "-"))
	return c * sa
}

func signOf(c string) int {
	switch {
	case c == "0":
		return 0
	case strings.HasPrefix(c, "-"):
		return -1
	}
	return 1
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// compareMagnitude compares two positive canonical numbers
// "<digits>e<exp>". The digits have no leading or trailing zeros, so
// the order of magnitude is exp + len(digits); equal magnitudes are
// ordered by their digits read from the left.
func compareMagnitude(a, b string) int {
	da, ea := splitCanonical(a)
	db, eb := splitCanonical(b)
	ma := ea.Add(ea, big.NewInt(int64(len(da))))
	mb := eb.Add(eb, big.NewInt(int64(len(db))))
	if c := ma.Cmp(mb); c != 0 {
		return c
	}
	n := min(len(da), len(db))
	if c := strings.Compare(da[:n], db[:n]); c != 0 {
		return c
	}
	return cmpInt(len(da), len(db))
}

// splitCanonical splits a positive canonical number into its digits
// and exponent.
func splitCanonical(c string) (string, *big.Int) {
	i := strings.IndexByte(c, 'e')
	exp, _ := new(big.Int).SetString(c[i+1:], 10)
	return c[:i], exp
}

// isInteger reports whether the JSON number n has no fractional part.
func isInteger(n json.Number) bool {
	c := canonicalNumber(string(n))
	if c == "0" {
		return true
	}
	return !strings.Contains(c[strings.IndexByte(c, 'e'):], "-")
}

// sortedKeys returns the member names of obj in byte order, so
// evaluation and error order do not depend on map iteration.
func sortedKeys(obj map[string]any) []string {
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// equal reports whether a and b are equal JSON values.
func equal(a, b any) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case json.Number:
		y, ok := b.(json.Number)
		return ok && canonicalNumber(string(x)) == canonicalNumber(string(y))
	case []any:
		y, ok := b.([]any)
		return ok && equalArrays(x, y)
	case map[string]any:
		y, ok := b.(map[string]any)
		return ok && equalObjects(x, y)
	}
	return false
}

func equalArrays(x, y []any) bool {
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if !equal(x[i], y[i]) {
			return false
		}
	}
	return true
}

func equalObjects(x, y map[string]any) bool {
	if len(x) != len(y) {
		return false
	}
	for k, xv := range x {
		yv, ok := y[k]
		if !ok || !equal(xv, yv) {
			return false
		}
	}
	return true
}
