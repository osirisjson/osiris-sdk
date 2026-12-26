// OSIRIS JSON SDK - osirisjson validate text output.
//
// Text output is plain ASCII layout for terminals and CI logs. Each
// input starts with a header line naming the file and its outcome,
// followed by a note for each selected level without rules and its
// diagnostics in engine order:
//
//	snapshot.json: invalid, 1 error
//	  note: Level 3 advice comes from the OSIRIS JSON Lexicon 1.1 (draft)
//	  error V-TYPE-006 Type does not match required pattern
//	    /topology/resources/0/type: value does not match pattern ^...$
//
// With --verbose each diagnostic also shows its 1-based line and byte
// column and the document lines around it, the located line marked
// with ">":
//
//	    --> snapshot.json:12:15
//	       11 |       "id": "r1",
//	    >  12 |       "type": "Bad Type",
//	       13 |       "name": "LAB-SW01"
//
// A report checked against a local schema carries a note naming it.
// A trailing "Rules" section prints the description and OSIRIS JSON
// Specification reference of every code shown, once per code. When
// several inputs are validated a summary line closes the output.
//
// With color, the outcome of each header is a badge, capital letters on
// a colored background, and the severity of each diagnostic is bold
// colored text, both through ANSI escape sequences. Without color the
// output is plain ASCII apart from document content.
//
// Results are written to standard output. An input that could not be
// validated is reported on standard error only.

package main

import (
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.osirisjson.org/sdk/internal/location"
	"go.osirisjson.org/sdk/validation"
)

// textFormat holds the text output options.
type textFormat struct {
	color   bool // show outcome badges and colored severities
	verbose bool // show the location and an excerpt of each diagnostic
}

// ANSI select graphic rendition codes for severity words.
const (
	sgrRed    = "1;31"
	sgrYellow = "1;33"
	sgrCyan   = "1;36"
)

// ANSI select graphic rendition codes for outcome badges. Each sets the
// text color too, because the default text color of a terminal may be
// unreadable on the background. Black text is not bold: some terminals
// show bold black as gray.
const (
	badgeRed    = "97;41"
	badgeGreen  = "30;42"
	badgeYellow = "30;43"
)

// paint wraps s in the rendition sgr when color is enabled.
func (f textFormat) paint(sgr, s string) string {
	if !f.color {
		return s
	}
	return "\x1b[" + sgr + "m" + s + "\x1b[0m"
}

// badge shows an outcome in capital letters on the background sgr when
// color is enabled, and returns it unchanged otherwise.
func (f textFormat) badge(sgr, outcome string) string {
	if !f.color {
		return outcome
	}
	return f.paint(sgr, " "+strings.ToUpper(outcome)+" ")
}

func (f textFormat) severity(s validation.Severity) string {
	switch s {
	case validation.SeverityError:
		return f.paint(sgrRed, string(s))
	case validation.SeverityWarning:
		return f.paint(sgrYellow, string(s))
	}
	return f.paint(sgrCyan, string(s))
}

func writeText(stdout, stderr io.Writer, eng *validation.Engine, f textFormat, results []result) error {
	var b strings.Builder
	seen := make(map[string]bool)
	counted := make(map[string]int) // inputs per status
	for _, r := range results {
		name := r.file
		if name == "-" {
			name = "<stdin>"
		}
		status := r.status()
		counted[status]++
		if status == statusOperational {
			printf(stderr, "%s: not validated: %s\n", name, r.opErr.Message)
			continue
		}
		f.writeHeader(&b, name, status, r.report)
		for _, d := range r.report.Diagnostics {
			seen[d.Code] = true
			f.writeDiagnostic(&b, eng, name, r.data, d)
		}
	}
	writeRules(&b, eng, seen)
	if len(results) > 1 {
		fmt.Fprintf(&b, "\n%d inputs: %d valid, %d invalid, %d no verdict, "+
			"%d not validated\n", len(results),
			counted[statusSuccess], counted[statusInvalid],
			counted[statusIncomplete], counted[statusOperational])
	}
	_, err := io.WriteString(stdout, b.String())
	return err
}

// writeHeader writes the outcome line of one validated input and its
// notes.
func (f textFormat) writeHeader(b *strings.Builder, name, status string, rep *validation.Report) {
	switch status {
	case statusInvalid:
		fmt.Fprintf(b, "%s: %s%s\n", name, f.badge(badgeRed, "invalid"),
			countSuffix(rep.Counts))
	case statusIncomplete:
		fmt.Fprintf(b, "%s: %s, profile %s needs a validation "+
			"level this release does not provide%s\n",
			name, f.badge(badgeYellow, "no verdict"), rep.Profile,
			countSuffix(rep.Counts))
	default:
		fmt.Fprintf(b, "%s: %s%s\n", name, f.badge(badgeGreen, "valid"),
			countSuffix(rep.Counts))
	}
	if s := rep.Schema; s.Local {
		fmt.Fprintf(b, "  note: checked against local schema %s "+
			"(sha256 %s), not a canonical OSIRIS JSON verdict\n",
			s.Source, s.SHA256)
	}
	for _, l := range rep.LevelsUnavailable {
		fmt.Fprintf(b, "  note: Level %d is not available in this "+
			"release and ran no checks\n", l)
	}
	if rep.Lexicon != nil && slices.Contains(rep.LevelsRun, 3) {
		fmt.Fprintf(b, "  note: Level 3 advice comes from the OSIRIS JSON "+
			"Lexicon %s (%s)\n", rep.Lexicon.Version, rep.Lexicon.Status)
	}
}

// writeDiagnostic writes one diagnostic and its related locations,
// with --verbose locations and excerpts.
func (f textFormat) writeDiagnostic(b *strings.Builder, eng *validation.Engine, name string, data []byte, d validation.Diagnostic) {
	info, _ := eng.LookupCode(d.Code)
	fmt.Fprintf(b, "  %s %s %s\n", f.severity(d.Severity), d.Code, info.Title)
	fmt.Fprintf(b, "    %s: %s\n", displayPointer(d.Pointer), d.Message)
	if f.verbose {
		writeExcerpt(b, name, data, d.Pointer)
	}
	for _, rel := range d.Related {
		fmt.Fprintf(b, "    related %s: %s\n",
			displayPointer(rel.Pointer), rel.Message)
		if f.verbose {
			writeLocation(b, name, data, rel.Pointer)
		}
	}
}

// writeRules writes the "Rules" section: the description and
// OSIRIS JSON Specification reference of every code in seen, once per
// code.
func writeRules(b *strings.Builder, eng *validation.Engine, seen map[string]bool) {
	if len(seen) == 0 {
		return
	}
	codes := make([]string, 0, len(seen))
	for c := range seen {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	b.WriteString("\nRules\n")
	for _, c := range codes {
		info, _ := eng.LookupCode(c)
		fmt.Fprintf(b, "  %s %s\n    %s\n", c, info.Title, info.Description)
		if ref := joinNonEmpty(", ", info.SpecRef, info.SpecURL); ref != "" {
			fmt.Fprintf(b, "    %s\n", ref)
		}
	}
}

// countSuffix renders non-zero counts, such as ", 2 errors, 1 warning".
func countSuffix(c validation.Counts) string {
	var parts []string
	add := func(n int, one, many string) {
		switch {
		case n == 1:
			parts = append(parts, "1 "+one)
		case n > 1:
			parts = append(parts, fmt.Sprintf("%d %s", n, many))
		}
	}
	add(c.Errors, "error", "errors")
	add(c.Warnings, "warning", "warnings")
	add(c.Infos, "info", "info")
	if len(parts) == 0 {
		return ""
	}
	return ", " + strings.Join(parts, ", ")
}

// displayPointer shows the empty root pointer as "(root)"; a bare "/"
// would mean the member named "" in RFC 6901.
func displayPointer(p string) string {
	if p == "" {
		return "(root)"
	}
	return p
}

func joinNonEmpty(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

// Excerpt layout for --verbose.
const (
	excerptContext = 1   // lines shown before and after the located line
	excerptWidth   = 100 // most bytes shown of one line
	excerptLead    = 40  // bytes kept before the column on long lines
)

// writeLocation writes the position of pointer in data, if found.
func writeLocation(b *strings.Builder, name string, data []byte, pointer string) (line, col int, ok bool) {
	off, ok := location.Offset(data, pointer)
	if !ok {
		return 0, 0, false
	}
	line, col = location.LineColumn(data, off)
	fmt.Fprintf(b, "    --> %s:%d:%d\n", name, line, col)
	return line, col, true
}

// writeExcerpt writes the position of pointer in data and the lines
// around it. Long lines, such as those of minified documents, are cut,
// marked with "...".
func writeExcerpt(b *strings.Builder, name string, data []byte, pointer string) {
	line, col, ok := writeLocation(b, name, data, pointer)
	if !ok {
		return
	}
	writeLines(b, splitLines(data), line, col)
}

// splitLines returns the lines of data. A final newline ends the last
// line; it does not start another.
func splitLines(data []byte) []string {
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// writeLines writes the lines around the 1-based line, cut to a window
// around the 1-based byte column col.
func writeLines(b *strings.Builder, lines []string, line, col int) {
	first := max(line-excerptContext, 1)
	last := min(line+excerptContext, len(lines))
	width := len(strconv.Itoa(last))
	start := 0
	if len(lines[line-1]) > excerptWidth {
		start = max(col-1-excerptLead, 0)
	}
	for n := first; n <= last; n++ {
		marker := " "
		if n == line {
			marker = ">"
		}
		text := strings.TrimSuffix(lines[n-1], "\r")
		fmt.Fprintf(b, "    %s %*d | %s\n", marker, width, n,
			clip(text, start, excerptWidth))
	}
}

// clip returns at most width bytes of s from byte start, moved to
// UTF-8 boundaries, with "..." where text was cut.
func clip(s string, start, width int) string {
	if len(s) <= width && start == 0 {
		return s
	}
	start = min(start, len(s))
	for start > 0 && start < len(s) && !utf8.RuneStart(s[start]) {
		start--
	}
	end := min(start+width, len(s))
	for end < len(s) && end > start && !utf8.RuneStart(s[end]) {
		end--
	}
	out := s[start:end]
	if start > 0 {
		out = "..." + out
	}
	if end < len(s) {
		out += "..."
	}
	return out
}
