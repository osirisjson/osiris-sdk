# OSIRIS JSON SDK Migration, Compatibility and Rollback Guide<!-- omit in toc -->
| Field     | Value |
| --------- | ----- |
| Authors   | Tia Zanella [skhell](https://github.com/skhell) |
| Revision  | 1.0.0-DRAFT |
| Creation date      | 17 December 2026 |
| Last revision date | 26 December 2026 |
| Status    | Draft |
| Document ID | OSIRIS-ADG-SDK-MIG-1.0 |
| Document URI | [OSIRIS-ADG-SDK-MIG-1.0](https://github.com/osirisjson/osiris-sdk/tree/main/docs/guidelines/v1.0/OSIRIS-JSON-SDK-MIGRATION.md) |
| Document Name | OSIRIS JSON SDK Migration, Compatibility and Rollback Guide |
| OSIRIS JSON Specification ID | OSIRIS-1.0 |
| OSIRIS JSON Specification URI | [OSIRIS-1.0](https://github.com/osirisjson/osiris/tree/main/specification/v1.0/OSIRIS-JSON-v1.0.md) |
| OSIRIS JSON Schema URI | [OSIRIS-1.0](https://osirisjson.org/schema/v1.0/osiris.schema.json) |
| OSIRIS JSON SDK release | `go.osirisjson.org/sdk` v0.3.0 |
| License   | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) |
| Repository | [github.com/osirisjson/osiris-sdk](https://github.com/osirisjson/osiris-sdk) |

This guide is for teams that validate OSIRIS JSON documents with the
NPM package `@osirisjson/cli` 0.1.0 (run as `npx @osirisjson/cli
validate` or as an installed `osirisjson` command) and are moving to
the `osirisjson` command or the Go package of the OSIRIS JSON SDK. It
describes the differences we observed, how to compare both tools on
your documents and how to pin a release or roll back.

`@osirisjson/cli` remains installable during the migration. It is
planned for deprecation after OSIRIS JSON SDK `v0.3.0`, which adds Level
3 OSIRIS JSON Lexicon advice.

# Table of contents<!-- omit in toc -->
- [1 What stays the same](#1-what-stays-the-same)
- [2 Installing side by side](#2-installing-side-by-side)
- [3 Command line differences](#3-command-line-differences)
- [4 Exit status differences](#4-exit-status-differences)
- [5 JSON output differences](#5-json-output-differences)
- [6 Diagnostic differences](#6-diagnostic-differences)
- [7 Migrating Go programs](#7-migrating-go-programs)
- [8 Switching procedure](#8-switching-procedure)
- [9 Pinning a release](#9-pinning-a-release)
- [10 Rolling back](#10-rolling-back)
- [11 Detecting compatibility changes](#11-detecting-compatibility-changes)

# 1 What stays the same

- The command name and form: `osirisjson validate [flags] [input ...]`.
- Inputs: files, the `*.json` files directly inside a directory,
  `-` and implicit standard input.
- The flags `--profile`, `--format`, `--color`, `--verbose`,
  `--schema`, `-h`/`--help` and `-v`/`--version`, with the same
  values.
- Exit statuses `0`, `1` and `2` with the same meaning, and the
  highest status across inputs.
- The `--format json` envelope members `file`, `status`, `valid`,
  `profile`, `counts`, `diagnostics` and `operationalError`, a single
  indented object for one input and NDJSON for several.
- The `operationalError.kind` values `file_not_found`, `read_error`
  and `invalid_json`.
- The `V-*` codes and their meaning, with the reassignments listed in
  [6](#6-diagnostic-differences).
- No network access during validation.

We compared both tools under all three profiles on 85 frozen examples
and test documents plus 124 generated variations. Of the 627 cases,
516 matched, 99 differed in diagnostics or counts, and 12 changed
verdict. The 12 were four non-object roots under three profiles.

# 2 Installing side by side

Both tools install a command named `osirisjson`. Install the OSIRIS JSON
SDK command as described in [INSTALL.md](../../../INSTALL.md) and check
which one a shell finds:

```bash
command -v osirisjson
osirisjson --version
```

The OSIRIS JSON SDK release prints `osirisjson 0.3.0` and
`@osirisjson/cli` prints `0.1.0`. Use separate executable paths for the
[comparison](#8-switching-procedure). For example, keep a project-local
npm installation in `./node_modules/.bin/` and the OSIRIS JSON SDK in
`./bin/`.

The OSIRIS JSON SDK command needs no Node.js runtime. It is a single
static binary for Linux, macOS and Windows on amd64 and arm64.

# 3 Command line differences

| Area | `@osirisjson/cli` 0.1.0 | OSIRIS JSON SDK `osirisjson` | Action |
|---|---|---|---|
| Text report stream | standard error, standard output empty | standard output | Redirect or capture standard output for the text report. Inputs that could not be validated are still reported on standard error. |
| Usage with no arguments | standard output, exit `2` | standard error, exit `2` | None, unless a script captured the usage text. |
| Text layout | table and summary row | one header line per input, diagnostics, a `Rules` section and a totals line | Do not parse text output; use `--format json`. |
| `--schema <value>` | used as a version hint | a `MAJOR.MINOR.PATCH` value is a version hint; any other value is the path of a local schema file | A version keeps working. A path now loads that schema, and results are marked as not canonical. |
| `--schema-version` | not available | version hint | Optional, clearer than `--schema` for a version. |
| `--verbose` | accepted | adds line, column and a document excerpt to text output | Excerpts show document content; see the CLI guideline before enabling it in shared logs. |
| `--` | unknown flag | ends flag parsing | None. |
| `help`, `version` words | unknown command | same as `--help`, `--version` | None. |
| Update check | checks the NPM registry from an interactive terminal | never | None. |

# 4 Exit status differences

These cases change the exit status for the same input. Review them
before a CI gate switches tools.

| Input | `@osirisjson/cli` 0.1.0 | OSIRIS JSON SDK `osirisjson` | Why |
|---|---|---|---|
| Root is not an object (`[]`, `null`, `"x"`, `1`) | `2`, `operational_error` | `1`, V-DOC-001 at `""` | The input is well-formed JSON that fails the OSIRIS JSON Specification: a conformance failure, not an operational one. |
| An otherwise valid document has `"$schema": "https://example.org/unrelated.schema.json"` | `0` | `1`, V-DOC-006 | The OSIRIS JSON SDK checks the OSIRIS schema identifier before using it for version routing. |
| `--schema` names a file that does not exist | `1`, a V-DOC-004 diagnostic | `2`, `--schema: file not found` on standard error | A missing schema means no validation took place. |
| A directory without `.json` files | `0`, no result | `2`, `operationalError.kind` `no_inputs` | An empty export MUST NOT pass a gate silently. |

# 5 JSON output differences

The OSIRIS JSON SDK envelope keeps the members listed in [1](#1-what-stays-the-same)
and adds others. A parser that ignores unknown members keeps working,
except for the renamed diagnostic members below.

| Member | `@osirisjson/cli` 0.1.0 | OSIRIS JSON SDK `osirisjson` |
|---|---|---|
| `diagnostics[].path` | JSON Pointer of the finding | renamed `pointer` |
| `diagnostics[].stage` | validation level | renamed `level` |
| Root pointer | `/` | `""`, as RFC 6901 defines the document root |
| `counts` | listed diagnostics only | every finding, including those beyond the caps |
| `envelopeVersion` | absent | `"1.0"` |
| `complete`, `levelsRun`, `levelsUnavailable`, `truncated` | absent | present |
| `diagnostics[].title`, `keyword`, `schemaPointer`, `related` | absent | present when applicable |
| `codes` | absent | description and OSIRIS JSON Specification reference of each code present |
| `report` | absent | contract and engine versions, input digest, declared version, schema and registry identities |
| `status: "incomplete"` | absent | reserved; not produced in this release |
| `operationalError.kind` | 3 kinds | adds `no_inputs`, `budget_exceeded`, `cancelled` and `internal_error` |

To list diagnostics with `jq`, use the pointer field for the
corresponding CLI. The `?` handles envelopes without diagnostics.
Check the process exit status and `operationalError` separately.

```bash
# @osirisjson/cli 0.1.0
jq -r '.diagnostics[]? | "\(.code) \(.path)"'
# OSIRIS JSON SDK osirisjson
jq -r '.diagnostics[]? | "\(.code) \(.pointer)"'
```

# 6 Diagnostic differences

The OSIRIS JSON SDK reports some findings with a more specific code, at
the offending member, or once instead of twice. Codes keep their
registered meaning; findings move to the code that describes them.

| Finding | `@osirisjson/cli` 0.1.0 | OSIRIS JSON SDK `osirisjson` |
|---|---|---|
| `metadata.timestamp` fails the schema pattern check | V-META-001 | V-META-002 |
| `metadata.timestamp` fails the date-time format check | V-META-002 | V-META-002 |
| A non-empty resource, connection or group `type` fails the naming pattern | V-RES-004, V-CONN-006, V-GRP-004 | V-TYPE-006 (an empty `type` keeps V-RES-004, V-CONN-006, V-GRP-004) |
| Resource `provider` without `name`, with an empty name, or with a name failing the pattern | V-RES-001 | V-PROV-001, V-PROV-002, V-PROV-003 |
| Extension namespace key without the `osiris.` prefix, the empty key included | V-RES-001, V-CONN-001 or V-GRP-001, twice, at `/extensions` | V-EXT-001 once, at the offending key |
| Extension namespace key with the prefix that fails the namespace pattern | as above | V-EXT-002 once, at the offending key |
| `$schema` that is not a string or not a URI | V-DOC-002 | V-DOC-006 |
| An unrelated URI contains a version segment, for example `https://example.org/v2.0/whatever.json` | V-DOC-004 at `/version` | V-DOC-006 at `/$schema` |
| Declared `version` MAJOR other than 1 while `$schema` or `--schema` selects v1.0 | V-DOC-002 | V-DOC-004 |
| `provider.name` is `custom` without a namespace | V-RES-001 twice | V-RES-001 once |
| A group lists itself in `children` | V-REF-005 twice | V-REF-005 once |
| Several findings in one document | schema evaluation order | instance pointer with numeric array indices, then schema pointer, then Level 2 rule order |

One timestamp can fail both checks. For `sometime last tuesday` the
OSIRIS JSON SDK reports V-META-002 twice, once per keyword.
For `2026-02-31T12:00:00Z` only the format check fails in both tools.

Match on `code` and `pointer`. The OSIRIS JSON SDK uses different
message wording, and the legacy CLI can include document values in
messages.

# 7 Migrating Go programs

A Go OSIRIS JSON Producer or OSIRIS JSON Consumer that ran
`npx @osirisjson/cli validate` as a subprocess can call the engine
directly and validate the exact bytes it publishes or imports:

```go
import "go.osirisjson.org/sdk/validation"

eng, err := validation.New(validation.Config{}) // once, at start
if err != nil {
	return err
}

rep, err := eng.Validate(ctx, data, validation.Options{})
if err != nil {
	return fmt.Errorf("not validated: %w", err) // fail closed
}
if !rep.Complete || !rep.Conforms {
	return fmt.Errorf("document does not conform: %d errors",
		rep.Counts.Errors)
}
```

This removes the Node.js dependency and the subprocess, and the report
records the engine version and artifact digests for the publication or
import record. The [engine guideline](OSIRIS-JSON-SDK-VALIDATION-ENGINE.md)
describes the report and its errors. Programs that MUST keep a
subprocess boundary can run the OSIRIS JSON SDK `osirisjson` command
with `--format json`.

# 8 Switching procedure

1. **Install** the OSIRIS JSON SDK command or add the Go module at a
   pinned version (see [9](#9-pinning-a-release)), next to the current
   tool.
2. **Compare** the two executables with the
   [comparison script](../../../scripts/compare-validators.sh).
   Run it from the OSIRIS JSON SDK checkout with Bash, `jq` and `cmp`.
   Replace the example paths with your npm and OSIRIS JSON SDK
   executables, in that order.

   ```bash
   bash scripts/compare-validators.sh \
     ./node_modules/.bin/osirisjson ./bin/osirisjson exports/*.json
   ```

   The script runs both tools with the `default` profile. It prints a
   temporary directory and saves each input path, both exit statuses,
   raw JSON reports and normalized results in a numbered subdirectory.
   It maps the legacy root pointer to `""`, sorts findings and compares
   verdicts, counts, codes, severities, levels and pointers.

   | Comparison exit | Meaning |
   |---|---|
   | `0` | Results match. Both validators MAY have rejected the same document. |
   | `1` | Results differ and both tools returned verdicts. |
   | `2` | A tool failed, a result was unreadable or a verdict was unavailable. |

   Use [the validator itself](OSIRIS-JSON-SDK-CLI.md#9-ci-usage) to decide
   whether to publish a document. Save the comparison directory with
   your migration records before temporary files are cleared. Protect
   the raw reports as you would the original snapshots.

3. **Review** differences using the [exit statuses](#4-exit-status-differences),
   [JSON fields](#5-json-output-differences) and [diagnostics](#6-diagnostic-differences).
   If a difference remains unexplained, report it with a minimal
   synthetic example, sanitized output from both tools and their
   versions.
4. **Update** scripts for the stream and member changes in
   [3](#3-command-line-differences) and [5](#5-json-output-differences).
5. **Switch** the gate to the OSIRIS JSON SDK command or package,
   keeping the previous invocation available for rollback until the new
   gate has run in production.
6. **Record** the OSIRIS JSON SDK version, profile, schema hint if
   supplied, and schema and registry digests for the run.

# 9 Pinning a release

| Installation | Pin |
|---|---|
| Go package | Run `go get go.osirisjson.org/sdk@v0.3.0` and retain `go.mod` and `go.sum` with the project. |
| `go install` | `go install go.osirisjson.org/sdk/cmd/osirisjson@v0.3.0` |
| Release archive | Choose the [archive for your platform](../../../INSTALL.md#31-select-the-correct-archive) from the v0.3.0 release and verify it against `osirisjson_0.3.0_checksums.txt`. Store the expected checksum in the pipeline. |

Pin the release used to decide publication or import. During `v0.x`
a minor release MAY change results.

# 10 Rolling back

| From | To | How |
|---|---|---|
| OSIRIS JSON SDK command | `@osirisjson/cli` 0.1.0 | Run `npx @osirisjson/cli@0.1.0 validate` again, and restore scripts that read text from standard error or the `path` and `stage` members. |
| OSIRIS JSON SDK v0.3.0 | OSIRIS JSON SDK v0.2.0 | `go get go.osirisjson.org/sdk@v0.2.0`, or reinstall the v0.2.0 binary. |
| OSIRIS JSON SDK v0.2.0 | OSIRIS JSON SDK v0.1.0 | `go get go.osirisjson.org/sdk@v0.1.0`, or reinstall the v0.1.0 binary. |

Rolling back to OSIRIS JSON SDK v0.2.0 keeps verdicts and exit statuses
of `validate` with the embedded schema, and changes the following:

- `--profile strict` has no Level 3 advice: V-DOM-001 and V-DOM-004
  are not reported, and the report lists Level 3 in
  `levelsUnavailable`.
- `osirisjson log validate`, `osirisjson lexicon` and the Go package
  `logvalidation` are not available.
- `Report.Lexicon` and `ArtifactIdentity.Status` do not exist; Go code
  using them does not compile. `contractVersion` is `0.2`.
- A `--schema` file is not checked against the Draft 2020-12
  meta-schema, and the keywords added in v0.3.0, such as `anyOf`, are
  rejected.

Rolling back to OSIRIS JSON SDK v0.1.0 also changes results:

- `--profile strict` without errors exits `2` with status
  `incomplete`, because v0.1.0 treats the missing Level 3 as no verdict.
  Use `--profile default` with v0.1.0.
- `--schema`, `--color`, `--verbose` and `-v` are not available;
  `--profile`, `--format`, `--schema-version` and `--version` are.
- The v0.2.0 code reassignments in [6](#6-diagnostic-differences) for
  V-DOC-004, V-DOC-006, V-PROV-*, V-EXT-* and empty `type` values are
  reverted. The OSIRIS JSON SDK `CHANGELOG.md` lists each one.
- `Report.LevelsUnavailable`, `Config.LocalSchema` and
  `ArtifactIdentity.Local` do not exist; Go code using them does not
  compile.

Keep the previous version's pin and normalized results from step 2 of
[8](#8-switching-procedure) until the new version has been accepted,
so a rollback restores known results.

# 11 Detecting compatibility changes

| Signal | Where | Means |
|---|---|---|
| `envelopeVersion` | JSON envelope | The envelope shape. Members are only added within one version. |
| `report.contractVersion` | JSON envelope, `Report.ContractVersion` | The shape and meaning of the engine report. |
| `report.engineVersion` | JSON envelope, `Report.EngineVersion` | The OSIRIS JSON SDK release. |
| `report.schema.sha256`, `report.registry.sha256` | JSON envelope, `Report.Schema`, `Report.Registry` | The exact schema and code registry used. A different digest can change results for the same document. |

A pipeline can fail fast when one of these values differs from the one
it was validated against, and then repeat the comparison in
[8](#8-switching-procedure) before accepting the new version.
