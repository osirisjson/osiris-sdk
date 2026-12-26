# OSIRIS JSON SDK Command Line Guidelines<!-- omit in toc -->
| Field     | Value |
| --------- | ----- |
| Authors   | Tia Zanella [skhell](https://github.com/skhell) |
| Revision  | 1.0.0-DRAFT |
| Creation date      | 17 December 2026 |
| Last revision date | 26 December 2026 |
| Status    | Draft |
| Document ID | OSIRIS-ADG-SDK-CLI-1.0 |
| Document URI | [OSIRIS-ADG-SDK-CLI-1.0](https://github.com/osirisjson/osiris-sdk/tree/main/docs/guidelines/v1.0/OSIRIS-SDK-CLI.md) |
| Document Name | OSIRIS JSON SDK Command Line Guidelines |
| Specification ID | OSIRIS-1.0 |
| Specification URI | [OSIRIS-1.0](https://github.com/osirisjson/osiris/tree/main/specification/v1.0/OSIRIS-JSON-v1.0.md) |
| Schema URI | [OSIRIS-1.0](https://osirisjson.org/schema/v1.0/osiris.schema.json) |
| SDK release | `go.osirisjson.org/sdk` v0.2.0 |
| License   | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) |
| Repository | [github.com/osirisjson/osiris-sdk](https://github.com/osirisjson/osiris-sdk) |

This document describes the `osirisjson` command of the OSIRIS JSON
SDK: its inputs, flags, output formats, streams and exit statuses. It
is written for people who run the command in a terminal or a CI
pipeline and for developers who parse its output. The command calls
the validation engine described in [OSIRIS-ADG-SDK-VE-1.0](OSIRIS-SDK-VALIDATION-ENGINE.md)
and adds no validation rule of its own: the Go package and the command
report the same verdict, codes and pointers for the same input.

Installation is described in [INSTALL.md](../../../INSTALL.md).

# Table of contents<!-- omit in toc -->
- [1 Principles](#1-principles)
- [2 Commands](#2-commands)
- [3 Inputs](#3-inputs)
- [4 Flags](#4-flags)
  - [4.1 Schema selection](#41-schema-selection)
- [5 Exit status](#5-exit-status)
- [6 Streams](#6-streams)
- [7 Text output](#7-text-output)
  - [7.1 Verbose locations](#71-verbose-locations)
  - [7.2 Color](#72-color)
- [8 JSON output](#8-json-output)
  - [8.1 Result envelope](#81-result-envelope)
  - [8.2 Diagnostics and codes](#82-diagnostics-and-codes)
  - [8.3 Operational errors](#83-operational-errors)
  - [8.4 Envelope stability](#84-envelope-stability)
- [9 CI usage](#9-ci-usage)
- [10 OSIRIS JSON Producer logs](#10-osiris-json-producer-logs)

# 1 Principles

- **Offline and read-only.** The `validate` command validates against the schema
  and registry embedded in the binary. It makes no network request,
  checks for no updates, fetches no schema named by a document and
  MUST never modifies an input.
- **Results on standard output, problems on standard error.** A
  caller can redirect the report and still see why an input was not
  validated.
- **Deterministic.** The same inputs and flags give the same output in
  the same order. Color never changes the content of JSON output.
- **No silent pass.** An input that cannot be validated, an empty
  directory or an invalid command line exits with `2`.

# 2 Commands

```text
osirisjson validate [flags] [input ...]
osirisjson log validate [flags] [input ...]
osirisjson lexicon check [flags] [path ...]
osirisjson lexicon generate [flags] [root]
osirisjson --version | -v | version
osirisjson --help | -h | help
```

`--version` prints `osirisjson <version>`, for example
`osirisjson 0.2.0`; the version is the SDK release recorded in every
report. `--help` prints an overview of the commands, and
`osirisjson validate --help` prints the flags of `validate`. `-v`,
`--version`, `-h` and `--help` are also accepted after `validate`.
With no arguments the command prints the overview on standard error
and exits with `2`. An unknown command exits with `2`.

Sections 3 to 9 describe `validate`, and section 10 `log validate`.
`lexicon check` checks the sources
of an OSIRIS JSON Lexicon tree for contributors and maintainers; run
`osirisjson lexicon check --help` for its paths, flags and exit statuses.

`lexicon generate` writes the files at the root of that tree that are
derived from its sources, and is the only command that writes files. With
`--check` it writes nothing and exits with `1` when a file is missing,
changed or unexpected, so CI can detect drift. Its report is JSON by
default, unlike the other commands; use `--format text` to read it in a
terminal. Run `osirisjson lexicon generate --help` for the files, flags
and exit statuses.

# 3 Inputs

| Input | Meaning |
|---|---|
| `<file>` | One document. |
| `<dir>` | The regular files directly inside the directory whose names end in `.json`. Subdirectories are not visited. A directory without such files is an operational error, `no_inputs`. |
| `-` | One document read from standard input. It MAY be given once. |
| none | Standard input, unless it is a terminal; then the command exits with `2`. |

Files are validated and reported in lexicographic order of their
slash-separated paths, whatever the argument or directory order;
standard input comes last. Paths are shown as given, with `/` as the
separator on every operating system, and standard input is shown as
`-` in JSON and `<stdin>` in text.

Flags and inputs MAY be interleaved. `--` ends flag parsing, so a file
whose name starts with `-` can follow it.

# 4 Flags

| Flag | Values | Default | Meaning |
|---|---|---|---|
| `--profile` | `basic`, `default`, `strict` | `default` | Validation levels a document MUST pass. `basic` runs Level 1, `default` Levels 1 and 2, `strict` Levels 1, 2 and 3. Level 3 reports only warnings and info, so `strict` reaches the same verdict and exit status as `default`. |
| `--format` | `text`, `json` | `text` | Output format, see [7](#7-text-output) and [8](#8-json-output). |
| `--color` | `always`, `never`, `auto` | `auto` | Color in text output, see [7.2](#72-color). |
| `--verbose` | | off | Text output adds line, column and a document excerpt for each diagnostic, see [7.1](#71-verbose-locations). |
| `--schema-version` | `MAJOR.MINOR.PATCH` | none | Select the schema by this version in place of the document's `$schema` and `version`. |
| `--schema` | `MAJOR.MINOR.PATCH` or a path | none | A version works as `--schema-version`. Any other value is a local schema file, see [4.1](#41-schema-selection). |
| `-h`, `--help` | | | Print usage on standard output and exit `0`. |
| `-v`, `--version` | | | Print the version on standard output and exit `0`. |

Unknown flags and invalid `--profile`, `--format` or `--color` values
produce a usage error on standard error and exit `2`. The engine
checks `--schema-version` during validation. For example, on a valid
document `--schema-version nonsense` produces `V-DOC-004` and exit `1`.

## 4.1 Schema selection

By default the engine routes each document by its own `$schema` and
`version` (see the engine guideline, section 5). Two flags change
this.

- `--schema-version 1.0.0` or `--schema 1.0.0` is a version hint. It
  selects the schema for every input, but never hides a document's
  declared MAJOR: a document declaring `2.0.0` is still V-DOC-004.
  If both flags supply version hints, the versions MUST match.
- `--schema ./draft/osiris.schema.json` replaces the embedded v1.0
  schema with a local file, for example a draft or a mirrored copy.
  You can combine a local path with `--schema-version` to select the
  routing version. Write `./1.0.0` for a file named like a version.
  The engine assumes Draft 2020-12 when the schema omits its dialect.
  An unreadable file, a different dialect or a keyword outside the
  [supported subset](OSIRIS-SDK-VALIDATION-ENGINE.md#9-schema-evaluator)
  causes exit `2` before validation.

> [!NOTE]
> Results produced with a local schema are not canonical OSIRIS JSON
> verdicts. Text output prints a note with the file and its digest,
> and JSON output marks the schema with `"local": true`.

# 5 Exit status

| Status | Meaning |
|---|---|
| `0` | Every input conforms. Warnings and info findings are allowed. |
| `1` | At least one input has an error diagnostic. |
| `2` | At least one input could not be validated or reached no verdict, or the command line is invalid. |

With several inputs the command exits with the highest status of any
input. Interrupting the command (Ctrl-C) cancels validation and the
inputs not yet validated are reported as `cancelled`, exit `2`.

# 6 Streams

| Content | `--format text` | `--format json` |
|---|---|---|
| Results and diagnostics | standard output | standard output |
| Input not validated (missing file, malformed JSON, cancellation) | standard error | standard output, in that input's envelope |
| Usage errors, `--schema` errors, failure to build the engine | standard error | standard error |
| `--help`, `--version` | standard output | standard output |

With `--format json`, standard output holds only envelopes, so it can
be piped to a JSON parser.

# 7 Text output

Text output is a plain ASCII layout for terminals and CI logs. Each
validated input starts with a line naming the input and its outcome,
followed by notes and diagnostics in engine order. A `Rules` section
explains each code shown, once. With several inputs a totals line
closes the output.

```text
exports/core.json: valid
exports/edge.json: invalid, 1 error
  error V-ID-001 Duplicate resource id
    /topology/resources/1/id: duplicate resource id; first used at /topology/resources/0/id
    related /topology/resources/0/id: first occurrence

Rules
  V-ID-001 Duplicate resource id
    Every resource id MUST be unique within the document.
    OSIRIS-1.0.0 chapter 9.3.2, https://osirisjson.org/en/specification#9-validation

2 inputs: 1 valid, 1 invalid, 0 no verdict, 0 not validated
```

With `--profile strict` each input that Level 3 checked also carries a
note naming the OSIRIS JSON Lexicon version and its status, such as
`note: Level 3 advice comes from the OSIRIS JSON Lexicon 1.1 (draft)`.
With a local schema a note names the file and its digest.

| Outcome word | Meaning |
|---|---|
| `valid` | Conforms; counts of warnings and info findings follow when any. |
| `invalid` | Has error diagnostics; counts follow. |
| `no verdict` | The profile needs a level this release does not provide. Not produced in this release, reserved for future levels. |

The document root is shown as `(root)`. An input that was not validated
appears only on standard error as `<input>: not validated: <reason>` and
is counted in the totals line.

The text layout is for people and MAY change between releases. Use
`--format json` in scripts.

## 7.1 Verbose locations

With `--verbose` each diagnostic and related location also shows its
1-based line and byte column, and the document lines around it, the
located line marked with `>`:

```text
  error V-TYPE-006 Type does not match required pattern
    /topology/connections/0/type: value does not match pattern ^[a-z0-9]+(?:\.[a-z0-9]+)*$
    --> snapshot.json:44:17
      43 |         "id": "link-ab",
    > 44 |         "type": "Network",
      45 |         "source": "node-a",
```

Excerpts print document content, which MAY include sensitive values.
Do not enable `--verbose` where logs are kept longer or shared more
widely than the documents themselves. Without `--verbose`, the CLI
omits excerpts. JSON output still includes the declared version when
it is a string. Pointers in text and JSON MAY contain input property
names, including extension keys.

## 7.2 Color

With color, the outcome of each input is a badge: capital letters on a
colored background, such as `VALID` on green, `INVALID` on red and
`NO VERDICT` on yellow. The severity of each diagnostic is bold colored
text. Both use ANSI color sequences, so the exact shades depend on the
terminal theme. Without color the outcome words are in lowercase, as
shown above. `auto` colors when standard output is
a terminal, the `NO_COLOR` environment variable is empty and `TERM` is
not `dumb`. `always` and `never` override the detection. JSON output
is never colored.

# 8 JSON output

`--format json` prints one result envelope per input. A single input
is printed as one indented JSON object. Several inputs are printed as
newline-delimited JSON (NDJSON): one compact object per line, in input
order.

## 8.1 Result envelope

```json
{
  "envelopeVersion": "1.0",
  "file": "snapshot.json",
  "status": "validation_error",
  "valid": false,
  "profile": "default",
  "complete": true,
  "levelsRun": [1, 2],
  "levelsUnavailable": [],
  "counts": { "error": 1, "warning": 0, "info": 0 },
  "truncated": false,
  "diagnostics": [
    {
      "code": "V-ID-001",
      "title": "Duplicate resource id",
      "severity": "error",
      "level": 2,
      "pointer": "/topology/resources/1/id",
      "message": "duplicate resource id; first used at /topology/resources/0/id",
      "related": [
        { "pointer": "/topology/resources/0/id", "message": "first occurrence" }
      ]
    }
  ],
  "codes": {
    "V-ID-001": {
      "description": "Every resource id MUST be unique within the document.",
      "specRef": "OSIRIS-1.0.0 chapter 9.3.2",
      "specUrl": "https://osirisjson.org/en/specification#9-validation"
    }
  },
  "report": {
    "contractVersion": "0.3",
    "engineVersion": "0.2.0",
    "inputSha256": "<sha256 of the input bytes>",
    "declaredVersion": "1.0.0",
    "schema": {
      "kind": "schema",
      "version": "1.0",
      "sha256": "<sha256 of the schema>",
      "source": "https://osirisjson.org/schema/v1.0/osiris.schema.json"
    },
    "registry": {
      "kind": "diagnostics",
      "version": "1.0",
      "sha256": "<sha256 of the registry>"
    }
  }
}
```

| Member | Meaning |
|---|---|
| `envelopeVersion` | Shape of this envelope, see [8.4](#84-envelope-stability). |
| `file` | The input path with `/` separators, or `-` for standard input. |
| `status` | `success`, `validation_error`, `incomplete` or `operational_error`. |
| `valid` | `true` only for `success`: complete and no error diagnostic. |
| `profile` | The effective profile. |
| `complete` | The verdict is final for the profile. |
| `levelsRun`, `levelsUnavailable` | Levels that ran, and selected levels this release cannot run. |
| `counts` | Errors, warnings and infos over every finding, including findings not listed. |
| `truncated` | Some findings are not listed. |
| `diagnostics` | Present when validation ran, possibly empty. |
| `codes` | Description and specification reference of each code present. |
| `report` | Contract and engine versions, input digest, declared `version`, and the schema and registry identities. A local schema adds `"local": true` and its `source` is the path given. With `--profile strict`, `lexicon` names the embedded OSIRIS JSON Lexicon catalog and its `status`. |
| `operationalError` | Present only for `operational_error`. |

| `status` | `valid` | Exit status |
|---|---|---|
| `success` | `true` | `0` |
| `validation_error` | `false` | `1` |
| `incomplete` | `false` | `2` |
| `operational_error` | `false` | `2` |

`incomplete` is not produced in this release; it is reserved for a
profile whose required level cannot run.

## 8.2 Diagnostics and codes

Each diagnostic carries `code`, `title`, `severity`, `level`, `pointer`
and `message`, plus `keyword` and `schemaPointer` for schema findings
and `related` when other locations are involved. The `schemaPointer` of
a Level 3 finding is a location in the OSIRIS JSON Lexicon catalog.
`pointer` is an RFC 6901 JSON Pointer; the document root is `""`.
Diagnostics are listed in the engine's deterministic order and capped as
the engine describes: at most 50 per code, followed by one suppression
notice, and at most 500 in total, followed by a V-DIAG-001 notice.

Each envelope stands alone: titles, descriptions and specification
references come from the registry embedded in the same binary, so an
envelope can be read without the SDK at hand.

## 8.3 Operational errors

An input that could not be validated still produces an envelope:

```json
{
  "envelopeVersion": "1.0",
  "file": "exports/broken.json",
  "status": "operational_error",
  "valid": false,
  "profile": "default",
  "complete": false,
  "levelsRun": [],
  "levelsUnavailable": [],
  "counts": { "error": 0, "warning": 0, "info": 0 },
  "truncated": false,
  "operationalError": {
    "kind": "invalid_json",
    "message": "<reason> (line 42, column 5)"
  }
}
```

| `kind` | Cause |
|---|---|
| `file_not_found` | The input does not exist. |
| `read_error` | The input exists but cannot be read. |
| `no_inputs` | A directory holds no `.json` file. |
| `invalid_json` | Not one well-formed JSON value in UTF-8. The message gives the 1-based line and byte column. |
| `budget_exceeded` | Validation exceeded its evaluation budget. |
| `cancelled` | The command was interrupted. |
| `internal_error` | Any other failure. |

Program against `kind`. Messages never quote document content, but their
wording MAY change.

## 8.4 Envelope stability

Within one `envelopeVersion`, members are added but never removed,
renamed or given a new meaning. Parsers SHOULD ignore members they do
not know. A change that removes or redefines a member gets a new
`envelopeVersion`, announced in the SDK `CHANGELOG.md`. The `report`
member also carries the engine `contractVersion`.

# 9 CI usage

Fail a pipeline on any invalid or unvalidated document:

```bash
osirisjson validate ./exports/
```

To keep the results as a build artifact, capture the exit status before
listing failures with `jq`. This also works when Bash exits on errors
(`set -e`). The file contains one JSON object for a single input or one
object per line for multiple inputs.

```bash
status=0
osirisjson validate --format json ./exports/ > validation.json || status=$?
jq -c 'select(.status != "success") | {file, status, counts, operationalError}' validation.json || exit 2
exit "$status"
```

Record the profile, any schema hint, `report.engineVersion`,
`report.schema.sha256` and `report.registry.sha256` with the results.
[Pin the CLI version](OSIRIS-SDK-MIGRATION.md#9-pinning-a-release)
to reproduce a run later.

# 10 OSIRIS JSON Producer logs

`osirisjson log validate` checks the operational log that an OSIRIS JSON
Producer writes in JSON mode: JSON Lines, one record per line. The rules
come from the draft log contract of the OSIRIS JSON Lexicon, embedded in
the binary. The result says nothing about the documents the Producer
wrote. Go programs run the same checks with the package
`go.osirisjson.org/sdk/logvalidation`.

```bash
osirisjson log validate run.jsonl
osirisjson log validate --format json ./logs/ > logs.json
```

Inputs, `--format`, `--color`, `--verbose`, streams and exit statuses
work as for `validate`, except that a directory contributes its `*.jsonl`
files. There are no profiles and no schema flags.

| Codes | What they report |
|---|---|
| `L-LIN-*` | A line that is blank, is not one JSON value or repeats a member name, or a last line without a newline |
| `L-REC-*` | A record that is not an object, declares another contract version, or has missing, unregistered or invalid attributes |
| `L-EVT-*` | An unregistered event, or attributes, a message, a severity or a scope that do not fit the event |

```text
run.jsonl: invalid, 1 error, 42 records
  note: log contract 1.1.0-draft.1 (draft)
  error L-EVT-004 Message differs from the registered event message
    run.jsonl:7:96 /message in target_collected: value must be "target collected"
```

- A record that declares another well-formed `log_contract_version` gets
  `L-REC-002` and no further checks. Well-formed means a Semantic
  Versioning 2.0.0 version; any other value is `L-REC-005`.
- Records are checked one at a time. Missing or misplaced lifecycle
  events are not reported, because a log can be filtered by severity.
- For the same reason a log without records conforms. A pipeline that
  expects records checks `records` in the JSON output.
- One mistake can repeat on every line, so at most 50 findings of a code
  and 500 in total are listed. The counts cover all of them, and
  `truncated` is `true` when some are not listed.
- A line longer than 1 MiB is not validated and exits with `2`,
  operational error `line_too_long`.
- With `--verbose` the output contains excerpts of the log.

Each JSON envelope has `command` set to `log validate`, and `file`,
`status`, `valid`, `counts`, `truncated`, `codes` and `operationalError`
as in [8.1](#81-result-envelope). It adds `lines` and `records`, and has
`findings` in place of `diagnostics`: each has `code`, `title`,
`severity`, `line`, `column`, `pointer`, `message` and, where they apply,
`event`, `keyword` and `schemaPointer`. `report` names the log contract
version, the log record schema and the registry of `L-*` codes.
