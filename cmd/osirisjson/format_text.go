// OSIRIS JSON SDK - osirisjson validate text output.
//
// Text output is plain ASCII layout for terminals and CI logs. Each
// input starts with a header line naming the file and its outcome,
// followed by a note for each selected level without rules and its
// diagnostics in engine order:
//
//	snapshot.json: invalid, 1 error
//	  note: Level 3 has no rules in this release and ran no checks
//	  error V-TYPE-006 Type does not match required pattern
//	    /topology/resources/0/type: value does not match pattern "..."
//
// A trailing "Rules" section prints the description and specification
// reference of every code shown, once per code. When several inputs
// are validated a summary line closes the output.
//
// Results are written to standard output. An input that could not be
// validated is reported on standard error only.

package main

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"go.osirisjson.org/sdk/validation"
)

func writeText(stdout, stderr io.Writer, eng *validation.Engine, results []result) error {
	var b strings.Builder
	seen := make(map[string]bool)
	var counted [4]int // success, invalid, incomplete, operational
	for _, r := range results {
		name := r.file
		if name == "-" {
			name = "<stdin>"
		}
		switch r.status() {
		case statusOperational:
			counted[3]++
			printf(stderr, "%s: not validated: %s\n", name, r.opErr.Message)
			continue
		case statusInvalid:
			counted[1]++
			fmt.Fprintf(&b, "%s: invalid%s\n", name, countSuffix(r.report.Counts))
		case statusIncomplete:
			counted[2]++
			fmt.Fprintf(&b, "%s: no verdict, profile %s needs a validation "+
				"level this release does not provide%s\n",
				name, r.report.Profile, countSuffix(r.report.Counts))
		default:
			counted[0]++
			fmt.Fprintf(&b, "%s: valid%s\n", name, countSuffix(r.report.Counts))
		}
		for _, l := range r.report.LevelsUnavailable {
			fmt.Fprintf(&b, "  note: Level %d has no rules in this "+
				"release and ran no checks\n", l)
		}
		for _, d := range r.report.Diagnostics {
			info, _ := eng.LookupCode(d.Code)
			seen[d.Code] = true
			fmt.Fprintf(&b, "  %s %s %s\n", d.Severity, d.Code, info.Title)
			fmt.Fprintf(&b, "    %s: %s\n", displayPointer(d.Pointer), d.Message)
			for _, rel := range d.Related {
				fmt.Fprintf(&b, "    related %s: %s\n",
					displayPointer(rel.Pointer), rel.Message)
			}
		}
	}

	if len(seen) > 0 {
		codes := make([]string, 0, len(seen))
		for c := range seen {
			codes = append(codes, c)
		}
		sort.Strings(codes)
		b.WriteString("\nRules\n")
		for _, c := range codes {
			info, _ := eng.LookupCode(c)
			fmt.Fprintf(&b, "  %s %s\n    %s\n", c, info.Title, info.Description)
			if ref := joinNonEmpty(", ", info.SpecRef, info.SpecURL); ref != "" {
				fmt.Fprintf(&b, "    %s\n", ref)
			}
		}
	}
	if len(results) > 1 {
		fmt.Fprintf(&b, "\n%d inputs: %d valid, %d invalid, %d no verdict, "+
			"%d not validated\n", len(results),
			counted[0], counted[1], counted[2], counted[3])
	}
	_, err := io.WriteString(stdout, b.String())
	return err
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
