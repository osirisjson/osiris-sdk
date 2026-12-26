# OSIRIS JSON SDK Lexicon Guidelines<!-- omit in toc -->
| Field     | Value |
| --------- | ----- |
| Authors   | Tia Zanella [skhell](https://github.com/skhell) |
| Revision  | 1.0.0-DRAFT |
| Creation date      | 26 December 2026 |
| Last revision date | 26 December 2026 |
| Status    | Draft |
| Document ID | OSIRIS-ADG-SDK-LEX-1.0 |
| Document URI | [OSIRIS-ADG-SDK-LEX-1.0](https://github.com/osirisjson/osiris-sdk/tree/main/docs/guidelines/v1.0/OSIRIS-JSON-SDK-LEXICON.md) |
| Document Name | OSIRIS JSON SDK Lexicon Guidelines |
| OSIRIS JSON Lexicon | [OSIRIS JSON Lexicon v1.1 draft](https://github.com/osirisjson/osiris/tree/feature/osiris-1-1-spec-and-taxonomy/lexicon/v1.1) |
| OSIRIS JSON SDK release | `go.osirisjson.org/sdk` v0.3.0 |
| License   | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) |
| Repository | [github.com/osirisjson/osiris-sdk](https://github.com/osirisjson/osiris-sdk) |

The OSIRIS JSON Lexicon defines resource types, property names, the
operational log vocabulary and diagnostic codes. Its sources are JSON
files in the [OSIRIS JSON specification repository](https://github.com/osirisjson/osiris),
under `lexicon/v1.1`. This guide explains how to check those sources
with `osirisjson lexicon check`, how to build the files derived from
them with `osirisjson lexicon generate`, and what to do about each
`T-*` code.

| If you are | Read |
|---|---|
| Changing a type, a property or an example | [2 Contributor guide](#2-contributor-guide) |
| Looking up a `T-*` code | [5 T-* reference](#5-t--reference) |
| Reviewing or releasing OSIRIS JSON Lexicon changes | [3 Maintainer guide](#3-maintainer-guide) |
| Setting up the checks on pull requests | [4 CI job](#4-ci-job) |

> [!NOTE]
> A `T-*` finding is about an OSIRIS JSON Lexicon source file. It never
> decides whether an OSIRIS JSON document is valid: that is the job of
> `osirisjson validate` and its `V-*` codes. A check that passes does
> not approve a type or a property either; that is decided in review.

# Table of contents<!-- omit in toc -->
- [1 What is checked](#1-what-is-checked)
  - [1.1 Source files](#11-source-files)
  - [1.2 What is not checked](#12-what-is-not-checked)
  - [1.3 OSIRIS JSON Core schema](#13-osiris-json-core-schema)
- [2 Contributor guide](#2-contributor-guide)
  - [2.1 Run the check](#21-run-the-check)
  - [2.2 Read a finding](#22-read-a-finding)
  - [2.3 Documented and draft mode](#23-documented-and-draft-mode)
  - [2.4 Add a property](#24-add-a-property)
  - [2.5 Add a resource type](#25-add-a-resource-type)
  - [2.6 Add a resource category](#26-add-a-resource-category)
- [3 Maintainer guide](#3-maintainer-guide)
  - [3.1 Generated files](#31-generated-files)
  - [3.2 Detect drift](#32-detect-drift)
  - [3.3 JSON output](#33-json-output)
  - [3.4 Change a T-\* code](#34-change-a-t--code)
  - [3.5 Import the OSIRIS JSON Lexicon into the OSIRIS JSON SDK](#35-import-the-osiris-json-lexicon-into-the-osiris-json-sdk)
- [4 CI job](#4-ci-job)
  - [4.1 Annotate pull requests](#41-annotate-pull-requests)
- [5 T-\* reference](#5-t--reference)
  - [5.1 T-SRC source files](#51-t-src-source-files)
  - [5.2 T-SCH schemas](#52-t-sch-schemas)
  - [5.3 T-META metadata](#53-t-meta-metadata)
  - [5.4 T-MOD resource modules](#54-t-mod-resource-modules)
  - [5.5 T-CAT type definitions](#55-t-cat-type-definitions)
  - [5.6 T-NAM property names](#56-t-nam-property-names)
  - [5.7 T-EXM examples](#57-t-exm-examples)
  - [5.8 T-LOG log contract](#58-t-log-log-contract)

# 1 What is checked

## 1.1 Source files

`osirisjson lexicon check` reads these files and no others. It makes no
network request and never changes a file.

| Source | Holds |
|---|---|
| `naming/resources.json` | The spelling rule for resource types |
| `naming/properties.json` | Property names shared by every category |
| `naming/resources.properties.<category>.json` | Property names of one category, such as `network` |
| other `naming/*.json` | Other naming schemas, such as those for connection and group types |
| `resources/<category>/*.json` | Resource modules: type definitions, property profiles and examples |
| `log/log.json` | The vocabulary of OSIRIS JSON Producer logs |

A **resource category** is the first segment of a resource type:
`network` in `network.router`. Every directory under `resources/` that
holds a module is a category, so a new one needs no OSIRIS JSON SDK change.

A **property profile** is the `properties_schema` of a type definition:
a JSON Schema for the `properties` object of a resource of that type.

## 1.2 What is not checked

> [!IMPORTANT]
> A tree that passes can still have the problems below. Check them
> separately or in review.

- The `examples` inside the naming schemas. Examples in property
  profiles are checked.
- The diagnostic registries under `validate/`.
- JSON files in places the check does not read, such as
  `resources/devices.json`, `resources/network/drafts/a.json` or
  `log/other.json`. Naming one on the command line exits with `2`, but
  a check of the whole tree does not mention it.

## 1.3 OSIRIS JSON Core schema

Each example resource is also checked against the OSIRIS JSON v1.1 core
schema. That schema is not published yet, so this release does not
embed it. The command reads `schema/v1.1/osiris.schema.json` two levels
above the OSIRIS JSON Lexicon root, where the OSIRIS JSON Specification
repository keeps it, and exits with `2` if it is missing. The output
names the file and its digest.

# 2 Contributor guide

You need the `osirisjson` command, see [INSTALL.md](../../../INSTALL.md),
and a clone of the OSIRIS JSON Specification repository. Run the
commands from the root of that clone.

> [!IMPORTANT]
> The OSIRIS JSON v1.1 Lexicon is a draft and is not on the `main`
> branch yet. Until it is merged, switch to the branch that holds it:
>
> ```bash
> git clone https://github.com/osirisjson/osiris.git
> cd osiris
> git switch feature/osiris-1-1-spec-and-taxonomy
> ```

## 2.1 Run the check

```bash
osirisjson lexicon check --mode documented lexicon/v1.1
osirisjson lexicon check --mode draft lexicon/v1.1
```

Run both before you open a pull request. Each can find problems the
other does not, see [2.3](#23-documented-and-draft-mode).

While you edit, name a smaller path to see fewer findings:

| Path | Findings shown |
|---|---|
| `lexicon/v1.1` | All |
| `lexicon/v1.1/resources/network` | The modules of the category and its naming schema |
| `lexicon/v1.1/resources/network/devices.json` | That file |
| `lexicon/v1.1/naming`, `lexicon/v1.1/log` | That directory |

The whole tree is checked every time, because one file can break
another. A path only selects what is shown, so finish with the root.

| Exit status | Meaning |
|---|---|
| `0` | No errors. Warnings are allowed. |
| `1` | At least one error in the paths given. |
| `2` | Nothing was checked: the command line is wrong, or a file could not be read. |

## 2.2 Read a finding

```text
error T-NAM-001 Profile property has no naming definition
  lexicon/v1.1/resources/network/devices.json#/resources/7/properties_schema/properties/rack_unit: property "rack_unit" has no definition in the naming schemas
```

1. **Severity and code.** Fix an error. Review a warning and explain it
   in the pull request if you keep it.
2. **File and location.** After `#` comes a JSON Pointer. `/resources/7`
   is the eighth entry of the array, because counting starts at 0.
3. **Message.** What is wrong at that location.

A finding from a schema has a further line, `schema:`, naming the rule
that failed. Add `--verbose` to see the line number and an excerpt of
the source. The `Rules` section at the end explains each code once, and
[chapter 5](#5-t--reference) says what to do about it.

One mistake can cause several findings. Fix `T-SRC-*` and `T-SCH-*`
first: a file that cannot be read or a schema that does not compile
turns off the checks that depend on it, so more findings can appear
afterwards.

## 2.3 Documented and draft mode

A naming schema has two parts. The documented names are the ones in
use. The proposals, under `#/$defs/proposals`, are names and value types
still under review.

| Your value | `documented` | `draft` |
|---|---|---|
| Fits the documented definition | Passes | Passes if the proposals accept it too |
| Fits only a proposal | `T-NAM-002`, a warning | Passes |
| Fits neither | `T-NAM-003`, an error | `T-NAM-003`, an error |
| Uses a new proposed name with the wrong type | Passes | `T-NAM-003` or `T-NAM-004`, an error |

The last row is why you run both modes. The documented names do not
include the new name, so only draft mode compares it with its proposal.

## 2.4 Add a property

This example adds `rack_unit`, a number, to `network.modem`.

**1. Look for an existing name** in shared `naming/properties.json` and
in specialized `naming/resources.properties.network.json`. Use it if the
meaning and the unit match.

**2. Add it to the profile and the example** in
`resources/network/devices.json`. In `properties_schema.properties`:

```json
"rack_unit": {
  "description": "Unit in the rack.",
  "type": "integer",
  "examples": [4]
}
```

In `osiris_example_resource.properties`:

```json
"rack_unit": 4
```

The check now reports `T-NAM-001`, because no naming schema defines the
name.

**3. Propose the name** in `naming/resources.properties.network.json`,
under `$defs.proposals.properties`:

```json
"rack_unit": {
  "description": "Unit in the rack.",
  "type": "integer"
}
```

Both modes now accept `rack_unit`. Had the proposal said
`"type": "string"`, documented mode would still pass and draft mode
would report:

```text
error T-NAM-004 Profile declaration is incompatible with the naming definition
  lexicon/v1.1/resources/network/devices.json#/resources/7/properties_schema/properties/rack_unit: declared as integer, the naming definition in naming/resources.properties.network.json allows string
```

If the property has a unit, record it as `x_osiris_unit` in both places,
for example `"x_osiris_unit": "Mbps"`. A difference is `T-NAM-005`.

Define a property once. A category schema already includes the shared
names through its `$ref`, so do not copy them (`T-NAM-006`).

Use the [approved test data](https://github.com/osirisjson/osiris/blob/feature/osiris-1-1-spec-and-taxonomy/lexicon/v1.1/README.md#approved-test-data-by-type)
in examples, never values from a real infrastructures.

## 2.5 Add a resource type

Add an entry to the `resources` array of a module in
`resources/<category>/`. This is a complete entry:

```json
{
  "kind": "resource",
  "type": "network.console",
  "approval_status": "draft",
  "title": "Console server",
  "definition": "Device that gives remote access to serial consoles.",
  "domains": ["it"],
  "related_types": ["network.switch"],
  "properties_schema": {
    "$schema": "https://json-schema.org/draft/2020-12/schema",
    "type": "object",
    "additionalProperties": true,
    "properties": {
      "serial_number": {
        "type": "string",
        "examples": ["TST0000001"]
      }
    }
  },
  "osiris_example_resource": {
    "id": "example::TST0000001",
    "type": "network.console",
    "name": "LAB-CONSOLE01",
    "provider": { "name": "example" },
    "properties": { "serial_number": "TST0000001" }
  }
}
```

| Member | Rule |
|---|---|
| `kind` | Always `resource` |
| `type` | Lowercase letters and digits, with dots between segments and no underscores. Starts with the category of the directory and is defined only once. |
| `approval_status`, `title`, `definition` | Text, not empty |
| `domains` | Any of `it`, `ot` and `iot` |
| `osiris_example_resource` | A full resource of the same type, valid against the core schema and the profile |
| `properties_schema` | Optional. Declares `$schema`; each property has a naming definition |
| `use_when`, `do_not_use`, `related_types`, `draft_notes`, `references` | Optional lists of text |

Do not add `category`, `module` or `source` to an entry. The generated
registry sets them.

## 2.6 Add a resource category

1. Create `resources/<category>/` with at least one module. Copy the
   `metadata` of an existing module: every module declares the same
   contract, version and status.
2. Set the module member `family` to the name of the directory. The
   module member `category` is something else: it names the group of
   types in the module, such as `devices`.
3. If the category needs its own property names, create
   `naming/resources.properties.<category>.json`. Include the shared
   names with `"$ref": "properties.json"`. Without this file, the shared
   names apply.

# 3 Maintainer guide

## 3.1 Generated files

```bash
osirisjson lexicon generate --format json lexicon/v1.1
```

This checks the sources in documented mode, then writes six files at the
OSIRIS JSON Lexicon root. With an error in the sources, it writes
nothing.

| File | Content |
|---|---|
| `registry.json` | Every type definition, with its profile, category, module and source location |
| `resources.json` | Index of the resource types |
| `properties.json` | Every definition and use of each property, nested ones included |
| `osiris.lexicon.schema.json` | Schema of `registry.json` |
| `osiris.properties.schema.json` | Schema of `properties.json` |
| `osiris.log.schema.json` | Schema of one log record |

- Never manually edit these root files. Change the source and generate
  again.
- `properties.json` at the root is generated.
  `naming/properties.json` is a source. They are different files.
- The files depend only on the sources and the OSIRIS JSON SDK release.
  They hold no date or commit, so generating twice gives the same bytes.
- The root is reserved for generated JSON. Any other JSON file there is
  reported as `unexpected` and exits with `1`. It is never deleted.
- There is no `connections.json` or `groups.json`, because the sources
  define no connection or group types yet.

## 3.2 Detect drift

`--check` compares without writing:

```text
$ osirisjson lexicon generate --check --format text lexicon/v1.1
lexicon/v1.1: out of date, 2 changed, 4 unchanged
```

| State | Meaning | With `--check` |
|---|---|---|
| `unchanged` | Matches the sources | exit `0` |
| `missing` | Not in the tree | exit `1` |
| `changed` | Differs from the sources | exit `1` |
| `unexpected` | A JSON file that is not generated | exit `1` |
| `written` | Created or replaced by this run | not used |

> [!IMPORTANT]
> Use `--check` only in a tree that keeps the generated files under
> version control. Where they are left out, all six are `missing` and
> the command always exits with `1`. Run `lexicon generate` without
> `--check` there: it shows that the sources can produce the files.

An OSIRIS JSON SDK upgrade can change the generated files even when the
sources did not change. Upgrade the OSIRIS JSON SDK and regenerate in
one commit.

## 3.3 JSON output

`lexicon check --format json` prints one object. `lexicon generate`
prints JSON by default and adds `check` and `files`.

| Member | Meaning |
|---|---|
| `command` | `lexicon check` or `lexicon generate` |
| `root`, `paths`, `mode` | The OSIRIS JSON Lexicon root, the paths given and the naming mode |
| `status` | `success`, `validation_error` or `operational_error`, for exit status `0`, `1` and `2` |
| `passed` | `true` only for `success` |
| `counts` | Number of errors, warnings and infos |
| `findings` | Each with `code`, `title`, `severity`, `file`, `pointer`, `message` and, where they apply, `line`, `column`, `schema` and `schemaLocation` |
| `codes` | Description of each code present |
| `report` | OSIRIS JSON SDK version, and the core schema and `T-*` registry used, with digests |
| `files` | `lexicon generate` only: `file`, `state` and `sha256` of each file. Absent when the sources have errors. |
| `operationalError` | `kind` and `message`, when nothing was checked |

| `operationalError.kind` | Cause |
|---|---|
| `no_lexicon_root` | The path is not inside an OSIRIS JSON Lexicon tree |
| `not_a_source` | The path is not one the command reads, or, for `lexicon generate`, not the root |
| `core_schema_error` | The core schema is missing or does not compile |
| `write_error` | A generated file could not be written |
| `file_not_found`, `read_error`, `budget_exceeded`, `cancelled`, `internal_error` | As for [`validate`](OSIRIS-JSON-SDK-CLI.md#83-operational-errors) |

Read `code`, `file` and `pointer` in scripts. Message wording MAY
change.

## 3.4 Change a T-* code

The OSIRIS JSON Lexicon owns the `T-*` codes, in
`validate/authoring.json`. The OSIRIS JSON SDK embeds a copy and does
not start with a copy that lacks a code it reports.

1. Add or edit the code in the OSIRIS JSON Lexicon and merge it there.
   Never change the meaning of a released code, and never reuse one.
2. Import the file into the OSIRIS JSON SDK, see [3.5](#35-import-the-osiris-json-lexicon-into-the-osiris-json-sdk),
   together with the check that reports the code and its tests.
3. Update [chapter 5](#5-t--reference). A test fails when its codes,
   severities or titles differ from the embedded registry.

A new code in the OSIRIS JSON Lexicon has no effect until an OSIRIS JSON
SDK release reports it.

## 3.5 Import the OSIRIS JSON Lexicon into the OSIRIS JSON SDK

The OSIRIS JSON SDK embeds the catalog behind Level 3 advice, the log
record schema and the `T-*` and `L-*` registries. All four files MUST
come from the same pushed commit of the OSIRIS JSON Specification
repository. The steps are in
[CONTRIBUTING.md](../../../CONTRIBUTING.md#embedded-osiris-json-lexicon-files).

# 4 CI job

This GitHub Actions workflow is for the OSIRIS JSON Specification
repository. It checks the sources in both modes, then confirms that the
derived files can be generated. It needs a branch that holds
`lexicon/v1.1`. Save it as `.github/workflows/lexicon.yml`.

```yaml
name: OSIRIS JSON Lexicon

on:
  pull_request:
  push:
    branches: [main, dev]

permissions:
  contents: read

jobs:
  lexicon:
    name: Lexicon sources
    runs-on: ubuntu-latest
    timeout-minutes: 10
    env:
      OSIRISJSON_VERSION: v0.3.0
      LEXICON: lexicon/v1.1

    steps:
      - name: Checkout
        uses: actions/checkout@11bd71901bbe5b1630ceea73d27597364c9af683 # v4.2.2
        with:
          persist-credentials: false

      - name: Set up Go
        uses: actions/setup-go@4a3601121dd01d1626a1e23e37211e3254c1c06c # v6.4.0
        with:
          go-version: '1.25.x'
          cache: false

      - name: Install osirisjson
        run: go install "go.osirisjson.org/sdk/cmd/osirisjson@${OSIRISJSON_VERSION}"

      # Run both modes even if the first one fails.
      - name: Check the sources
        run: |
          status=0
          for mode in documented draft; do
            osirisjson lexicon check --mode "$mode" "$LEXICON" || status=1
          done
          exit "$status"

      # Writes to the runner only. Add --check once the generated files
      # are committed, to fail when they do not match the sources.
      - name: Generate the derived files
        run: osirisjson lexicon generate --format text "$LEXICON"
```

- **Pin the OSIRIS JSON SDK.** A new release can report new findings.
  Change `OSIRISJSON_VERSION` in its own pull request, so that new
  findings are not mixed with a contribution.
- **Test an unreleased OSIRIS JSON SDK** by setting `OSIRISJSON_VERSION`
  to the full hash of a pushed commit.
- **Warnings do not fail the job.** They stay in the log for review.
- **Keep other checks.** This job does not cover the items in
  [1.2](#12-what-is-not-checked). A repository that already checks them
  in another way MUST keep doing so.

## 4.1 Annotate pull requests

To show errors next to the changed lines, add this step at the end of
the job. It runs only after a failure and needs `jq`, which GitHub's
Ubuntu runners include.

```yaml
      - name: Annotate errors
        if: failure()
        run: |
          for mode in documented draft; do
            osirisjson lexicon check --mode "$mode" --format json "$LEXICON" || true
          done | jq -r '
            def text: gsub("%"; "%25") | gsub("\r"; "%0D") | gsub("\n"; "%0A");
            def prop: text | gsub(":"; "%3A") | gsub(","; "%2C");
            (.operationalError // empty | "::error::\(.message | text)"),
            (.findings[]? | select(.severity == "error")
              | "::error file=\(.file | prop),line=\(.line // 1),title=\(.code)::"
                + ("\(.message) (#\(.pointer))" | text))
          ' | sort -u
```

File names, pointers and messages can contain text from the pull
request. `text` and `prop` escape them so that they cannot be read as
workflow commands.

# 5 T-* reference

Every code this release reports, with its severity. For the full
description of the codes found in your sources, read the `Rules` section
at the end of the `osirisjson lexicon check` output.

## 5.1 T-SRC source files

| Code | Severity | Title | What to do |
|---|---|---|---|
| `T-SRC-001` | error | Source file is not valid JSON | Fix the syntax. Look for a trailing comma, a missing quote or a comment, which JSON does not allow. Save as UTF-8 without a byte order mark. |
| `T-SRC-002` | error | Duplicate object member name | The same name appears twice in one object. Merge the two and keep one. |
| `T-SRC-003` | error | Required source file is missing | Restore the file. An OSIRIS JSON Lexicon needs `naming/properties.json`, `naming/resources.json`, `log/log.json` and at least one module. |

## 5.2 T-SCH schemas

These codes cover the naming schemas and the property profiles.

| Code | Severity | Title | What to do |
|---|---|---|---|
| `T-SCH-001` | error | Invalid schema | Fix the keyword at the location shown, for example `"type": "text"`, which is not a JSON type. |
| `T-SCH-002` | error | Unsupported schema feature | Use only the [supported keywords and formats](OSIRIS-JSON-SDK-VALIDATION-ENGINE.md#9-schema-evaluator). Check for a misspelled keyword first. |
| `T-SCH-003` | error | Unresolved schema reference | A `$ref` points to nothing. Check the file name and the path after `#`. References are never downloaded. |
| `T-SCH-004` | error | Schema reference cycle | A `$ref` leads back to itself without going into a property or an item. Remove one step of the loop. |
| `T-SCH-005` | error | Schema does not conform to the Draft 2020-12 meta-schema | Fix the location shown, for example a `title` that is not text or a `required` list with a repeated name. |
| `T-SCH-006` | error | Schema does not declare its dialect | Add `"$schema": "https://json-schema.org/draft/2020-12/schema"` at the root of the schema or of `properties_schema`. |

## 5.3 T-META metadata

These codes cover the `metadata` object of the resource modules and of
`log/log.json`, except `T-META-002`, which is for modules only.

| Code | Severity | Title | What to do |
|---|---|---|---|
| `T-META-001` | error | Source metadata field missing or invalid | Add the field named in the message, as text. |
| `T-META-002` | error | Module metadata differs from the other resource modules | Copy the value from the module named in the message. For a version change, update every module together. |
| `T-META-003` | error | Metadata schema dialect is not Draft 2020-12 | Set `schema_dialect` to `https://json-schema.org/draft/2020-12/schema`. |
| `T-META-004` | error | Metadata schema file does not name the generated schema | Set `schema_file` to the path from this file to the schema: `../../osiris.lexicon.schema.json` in a module, `../osiris.log.schema.json` in `log/log.json`. |

## 5.4 T-MOD resource modules

| Code | Severity | Title | What to do |
|---|---|---|---|
| `T-MOD-001` | error | Resource module structure is invalid | Give the module `metadata`, `family`, `category` and a `resources` array with at least one entry. |
| `T-MOD-002` | error | Module family member does not match its directory | Set `family` to the directory name, or move the module to the right directory. |

## 5.5 T-CAT type definitions

| Code | Severity | Title | What to do |
|---|---|---|---|
| `T-CAT-001` | error | Lexicon entry field missing or invalid | Compare the entry with the [example](#25-add-a-resource-type). Remove `category`, `module` and `source` if present. |
| `T-CAT-002` | error | Duplicate Lexicon entry | The message names the first definition. Merge the two and keep one. |
| `T-CAT-003` | error | Entry kind does not match its source directory | Set `kind` to `resource`. |
| `T-CAT-004` | error | Entry type fails the type naming schema | Use lowercase segments separated by dots, as `naming/resources.json` requires. |
| `T-CAT-005` | error | Entry type is outside the resource category of its module | Start the type with the category, or move the entry to a module of the right category. |
| `T-CAT-006` | error | Unknown domain | Use only `it`, `ot` and `iot`, in lowercase. |
| `T-CAT-007` | warning | Related type is not defined | Check the spelling. Keep it if the type is planned, and say so in the pull request. |

## 5.6 T-NAM property names

| Code | Severity | Title | What to do |
|---|---|---|---|
| `T-NAM-001` | error | Profile property has no naming definition | Use an existing name, or [propose the new one](#24-add-a-property). |
| `T-NAM-002` | warning | Value or declaration matches only a proposed naming definition | Expected while a proposal is under review. If you did not mean to use the proposal, change the value to the documented type. |
| `T-NAM-003` | error | Value fails the naming schema | Correct the example, or propose the new value type. The `schema:` line names the rule. |
| `T-NAM-004` | error | Profile declaration is incompatible with the naming definition | Give the profile and the naming definition the same JSON type. The message shows both. |
| `T-NAM-005` | error | Profile unit differs from the naming definition | Convert the values to the unit of the naming definition and record it as `x_osiris_unit`. |
| `T-NAM-006` | warning | Naming definition is repeated | Keep one definition. If two categories use it, move it to `naming/properties.json`. |
| `T-NAM-007` | error | Naming definitions of one property conflict | No value can satisfy both definitions. Keep the shared one, or use another name if the meaning differs. |

## 5.7 T-EXM examples

| Code | Severity | Title | What to do |
|---|---|---|---|
| `T-EXM-001` | error | Example resource fails the core resource schema | Make the example a complete OSIRIS JSON resource. A missing `provider` is a common cause. |
| `T-EXM-002` | error | Example resource type differs from the entry type | Set the example's `type` to the type of the entry. |
| `T-EXM-003` | error | Example resource properties fail the entry profile | Correct the example, or the profile if the example is right. |
| `T-EXM-004` | error | Property example fails its own definition | Correct the value in `examples`. For an array property each example is a whole array: `[["bgp", "ospf"]]`. |

## 5.8 T-LOG log contract

These codes are about the vocabulary in `log/log.json`. Problems in a
log that an OSIRIS JSON Producer wrote are `L-*` codes, see
[OSIRIS JSON Producer logs](OSIRIS-JSON-SDK-CLI.md#10-osiris-json-producer-logs).

| Code | Severity | Title | What to do |
|---|---|---|---|
| `T-LOG-001` | error | Log contract section or field missing or invalid | Add the section or field named in the message. Compare with an existing event or attribute. |
| `T-LOG-002` | error | Log contract reference does not resolve | Correct the name, or define it. For example, the `family` of an event must exist in `families`. |
| `T-LOG-003` | error | Log contract schema does not compile | Fix the attribute schema, condition or constraint shown. The `T-SCH-*` advice applies. |
| `T-LOG-004` | error | Example log record fails the log record schema | Correct the record in `examples`, or the event if the record is right. |

`T-LOG-003` and `T-LOG-004` are checked only when `log/log.json` has no
other finding.
