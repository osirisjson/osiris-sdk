// OSIRIS JSON SDK - format assertions.
//
// The OSIRIS JSON schemas assert these formats:
//
//   - date-time: RFC 3339 section 5.6 "date-time", with calendar
//     checks (month length, leap years) and leap seconds accepted
//     only at 23:59:60 UTC.
//   - uri: RFC 3986 section 3 "URI" (an absolute URI with scheme;
//     relative references are rejected). Only ASCII is allowed;
//     internationalized text must be percent-encoded.
//   - uri-reference: RFC 3986 section 4.1 "URI-reference", a URI or a
//     relative reference, with the same character rules.
//   - regex: a pattern Go's regexp package (RE2 syntax) compiles. This
//     departs from the ECMA-262 dialect Draft 2020-12 names: RE2 has no
//     lookaround or backreferences, which the evaluator cannot apply.
//   - ipv4: RFC 2673 section 3.2 dotted-quad, four decimal octets
//     without leading zeros.
//   - ipv6: RFC 4291 section 2.2 text forms, including an embedded
//     IPv4 dotted-quad; zone identifiers are rejected.
//
// The date-time and URI checks are hand-written against the RFC
// grammars rather than regular expressions so the accepted language is
// reviewable.

package schema

import (
	"net/netip"
	"regexp"
	"strings"
)

func checkFormat(format, s string) bool {
	switch format {
	case "date-time":
		return isDateTime(s)
	case "uri":
		return isURI(s)
	case "uri-reference":
		return isURI(s) || isRelativeRef(s)
	case "regex":
		_, err := regexp.Compile(s)
		return err == nil
	case "ipv4":
		a, err := netip.ParseAddr(s)
		return err == nil && a.Is4()
	case "ipv6":
		if strings.Contains(s, "%") {
			return false // zone identifiers are not part of RFC 4291
		}
		a, err := netip.ParseAddr(s)
		return err == nil && a.Is6()
	}
	return false // unreachable: Compile rejects other formats
}

// isDateTime implements RFC 3339 date-time:
//
//	date-time = full-date "T" full-time
//	full-date = YYYY "-" MM "-" DD
//	full-time = HH ":" MM ":" SS [ "." 1*DIGIT ] ( "Z" / ("+"/"-") HH ":" MM )
//
// "T" and "Z" are case-insensitive (RFC 3339 section 5.6 note).
func isDateTime(s string) bool {
	if len(s) < 20 || (s[10] != 'T' && s[10] != 't') {
		return false
	}
	return isFullDate(s[:10]) && isFullTime(s[11:])
}

func isFullDate(s string) bool {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return false
	}
	y, ok1 := digits(s[0:4])
	m, ok2 := digits(s[5:7])
	d, ok3 := digits(s[8:10])
	if !ok1 || !ok2 || !ok3 || m < 1 || m > 12 || d < 1 {
		return false
	}
	return d <= daysIn(y, m)
}

func daysIn(year, month int) int {
	switch month {
	case 2:
		if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

func isFullTime(s string) bool {
	if len(s) < 9 || s[2] != ':' || s[5] != ':' {
		return false
	}
	h, ok1 := digits(s[0:2])
	mi, ok2 := digits(s[3:5])
	sec, ok3 := digits(s[6:8])
	if !ok1 || !ok2 || !ok3 || h > 23 || mi > 59 || sec > 60 {
		return false
	}
	rest, ok := skipFraction(s[8:])
	if !ok {
		return false
	}
	offset, ok := timeOffset(rest)
	if !ok {
		return false
	}
	if sec == 60 {
		utc := ((h*60+mi-offset)%1440 + 1440) % 1440
		return utc == 23*60+59
	}
	return true
}

// skipFraction removes an optional time-secfrac ("." 1*DIGIT) from the
// start of s. It reports false for a dot without digits.
func skipFraction(s string) (string, bool) {
	if !strings.HasPrefix(s, ".") {
		return s, true
	}
	i := 1
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return s[i:], i > 1
}

// timeOffset parses time-offset ("Z" / ("+" / "-") HH ":" MM) and
// returns it in minutes east of UTC.
func timeOffset(s string) (int, bool) {
	if s == "Z" || s == "z" {
		return 0, true
	}
	if len(s) != 6 || (s[0] != '+' && s[0] != '-') || s[3] != ':' {
		return 0, false
	}
	oh, ok1 := digits(s[1:3])
	om, ok2 := digits(s[4:6])
	if !ok1 || !ok2 || oh > 23 || om > 59 {
		return 0, false
	}
	offset := oh*60 + om
	if s[0] == '-' {
		offset = -offset
	}
	return offset, true
}

func digits(s string) (int, bool) {
	n := 0
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, len(s) > 0
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isAlpha(c byte) bool { return (c|0x20) >= 'a' && (c|0x20) <= 'z' }

func isHex(c byte) bool {
	return isDigit(c) || ((c|0x20) >= 'a' && (c|0x20) <= 'f')
}

func isUnreserved(c byte) bool {
	return isAlpha(c) || isDigit(c) || c == '-' || c == '.' || c == '_' ||
		c == '~'
}

func isSubDelim(c byte) bool {
	return strings.IndexByte("!$&'()*+,;=", c) >= 0
}

// validChars reports whether s consists of unreserved, sub-delims,
// pct-encoded and the extra characters given.
func validChars(s, extra string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '%':
			if i+2 >= len(s) || !isHex(s[i+1]) || !isHex(s[i+2]) {
				return false
			}
			i += 2
		case isUnreserved(c), isSubDelim(c), strings.IndexByte(extra, c) >= 0:
		default:
			return false
		}
	}
	return true
}

// isURI implements RFC 3986:
//
//	URI       = scheme ":" hier-part [ "?" query ] [ "#" fragment ]
//	hier-part = "//" authority path-abempty / path-absolute
//	          / path-rootless / path-empty
func isURI(s string) bool {
	colon := strings.IndexByte(s, ':')
	if colon < 1 || !isScheme(s[:colon]) {
		return false
	}
	rest, ok := cutComponent(s[colon+1:], '#')
	if !ok {
		return false
	}
	rest, ok = cutComponent(rest, '?')
	if !ok {
		return false
	}
	path := rest
	if strings.HasPrefix(rest, "//") {
		auth := rest[2:]
		path = ""
		if i := strings.IndexByte(auth, '/'); i >= 0 {
			auth, path = auth[:i], auth[i:]
		}
		if !isAuthority(auth) {
			return false
		}
	}
	return validChars(path, ":@/")
}

// isRelativeRef implements RFC 3986 section 4.2:
//
//	relative-ref  = relative-part [ "?" query ] [ "#" fragment ]
//	relative-part = "//" authority path-abempty / path-absolute
//	              / path-noscheme / path-empty
//
// In path-noscheme the first segment has no ":", so a relative
// reference cannot be mistaken for a URI with a scheme.
func isRelativeRef(s string) bool {
	rest, ok := cutComponent(s, '#')
	if !ok {
		return false
	}
	rest, ok = cutComponent(rest, '?')
	if !ok {
		return false
	}
	if strings.HasPrefix(rest, "//") {
		auth, path := rest[2:], ""
		if i := strings.IndexByte(auth, '/'); i >= 0 {
			auth, path = auth[:i], auth[i:]
		}
		return isAuthority(auth) && validChars(path, ":@/")
	}
	first, _, _ := strings.Cut(rest, "/")
	if strings.IndexByte(first, ':') >= 0 {
		return false
	}
	return validChars(rest, ":@/")
}

// isScheme implements scheme = ALPHA *( ALPHA/DIGIT/ "+" / "-" / "." ).
func isScheme(s string) bool {
	if s == "" || !isAlpha(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !isAlpha(c) && !isDigit(c) && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

// cutComponent removes a trailing query or fragment introduced by sep
// from s and reports whether that component uses valid characters.
func cutComponent(s string, sep byte) (string, bool) {
	i := strings.IndexByte(s, sep)
	if i < 0 {
		return s, true
	}
	return s[:i], validChars(s[i+1:], ":@/?")
}

// isAuthority implements authority = [ userinfo "@" ] host [ ":" port ].
func isAuthority(a string) bool {
	if i := strings.IndexByte(a, '@'); i >= 0 {
		if !validChars(a[:i], ":") {
			return false
		}
		a = a[i+1:]
	}
	host, port, ok := splitHostPort(a)
	if !ok {
		return false
	}
	for i := 0; i < len(port); i++ {
		if !isDigit(port[i]) {
			return false
		}
	}
	return validChars(host, "")
}

// splitHostPort splits host [ ":" port ]. An IP-literal host is checked
// here and returned as the empty string.
func splitHostPort(a string) (host, port string, ok bool) {
	if !strings.HasPrefix(a, "[") {
		host, port, _ = strings.Cut(a, ":")
		return host, port, true
	}
	end := strings.IndexByte(a, ']')
	if end < 0 || !isIPLiteral(a[1:end]) {
		return "", "", false
	}
	port = a[end+1:]
	if port == "" {
		return "", "", true
	}
	if port[0] != ':' {
		return "", "", false
	}
	return "", port[1:], true
}

// isIPLiteral accepts IPv6address and IPvFuture (RFC 3986 3.2.2).
func isIPLiteral(s string) bool {
	if len(s) > 0 && (s[0] == 'v' || s[0] == 'V') {
		dot := strings.IndexByte(s, '.')
		if dot < 2 || dot == len(s)-1 {
			return false
		}
		for i := 1; i < dot; i++ {
			if !isHex(s[i]) {
				return false
			}
		}
		return validChars(s[dot+1:], ":") && !strings.Contains(s, "%")
	}
	if strings.ContainsAny(s, "%") {
		return false // zone identifiers are not part of RFC 3986
	}
	addr, err := netip.ParseAddr(s)
	return err == nil && addr.Is6()
}
