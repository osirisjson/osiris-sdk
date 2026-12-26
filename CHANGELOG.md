# Changelog - OSIRIS JSON SDK

All notable behavioral changes to the `go.osirisjson.org/sdk` are
documented in this file.

The format follows:
- [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)

Versioning follows:
- [Semantic Versioning](https://semver.org/spec/v2.0.0.html)

To maintain a consistent line width across `CHANGELOG.md` and all
documents (excluding links, code examples and tables), we adhere to:
- [RFC 7994](https://datatracker.ietf.org/doc/html/rfc7994#section-4.3)

---

## [Unreleased]

## [0.3.0] - 2026-12-26

This release adds Level 3 domain advice, validation of OSIRIS JSON
Producer logs, and offline checks and file generation for OSIRIS JSON
Lexicon sources. Verdicts and exit statuses of `validate` with the
embedded schema are unchanged from v0.2.0, but `--profile strict` can
now report warnings and info. Programs that expect a `strict` report
without them, or that use `--schema` with their own schema file, should
review the Changed section below. The OSIRIS JSON v1.1 Lexicon files
embedded in this release are drafts, so the advice and the log contract
can change in a later release. The [migration guide](docs/guidelines/v1.0/OSIRIS-JSON-SDK-MIGRATION.md)
describes how to pin and roll back a release.

### Added

- The schema evaluator supports the keywords introduced in the draft
  OSIRIS JSON v1.1 core and OSIRIS JSON Lexicon schemas use: `anyOf`,
  `oneOf`, `not`, `minimum` and `maximum` (exact decimal comparison),
  the `ipv4` and `ipv6` formats, and the `x_osiris_unit`,
  `x_osiris_suggested_values` and `x_osiris_replacement` annotations,
  which never affect validity. A failing `anyOf`, `oneOf` or `not` is
  reported once; `oneOf` tells no match from more than one.
- Schemas made of several files: references between registered
  resources resolve against each file's URI, offline, and a schema
  can be compiled from an entry such as `#/$defs/proposals`.
- Compile errors name their category (invalid schema, unsupported
  feature, unresolved reference, reference cycle) and the schema
  location of the offending keyword.
- Every schema is checked against the official JSON Schema Draft
  2020-12 meta-schema and vocabulary meta-schemas, embedded unmodified
  and verified by digest, after it compiles with the supported keyword
  subset. A schema that does not conform is rejected; the compiler keeps
  every failed meta-schema assertion of the first such schema with its
  location, and `osirisjson` prints their count and the first one.
- The schema evaluator supports `$dynamicAnchor` and `$dynamicRef`
  (resolved through the dynamic scope; a cycle through a dynamic
  reference is rejected only when an evaluation from the entry can
  select it), `$vocabulary`,
  `exclusiveMinimum` and the `uri-reference` and `regex` formats, which
  the meta-schemas use. The `regex` format checks Go RE2 syntax, not
  ECMA-262.
- Release archives include the license of the embedded meta-schemas
  in `third_party/json-schema-meta-schemas/LICENSE`.
- An OSIRIS JSON Lexicon authoring diagnostic registry of `T-*` codes is
  embedded and verified by digest alongside the `V-*` registry. `T-*`
  codes report problems in OSIRIS JSON Lexicon sources; `V-*` codes
  remain reserved for OSIRIS JSON documents. The OSIRIS JSON Lexicon
  defines the `T-*` codes in `validate/authoring.json`, which the SDK
  embeds unchanged.
- An internal checker for the OSIRIS JSON v1.1 Lexicon sources in
  `log/`, `naming/` and `resources/<category>/`, with resource
  categories discovered by convention. It reports invalid JSON and
  duplicate member names, naming schemas and property profiles that do
  not compile, inconsistent module metadata, duplicate or misspelled
  types, profile properties without a naming definition or whose
  declared type or unit disagrees with it, property examples at any
  depth and example resources that fail the naming schema, their
  profile or the core resource schema, and unresolved names in the
  log contract, including attributes named in conditions and
  constraints. A source holding `null` is reported, and a broken
  naming schema disables only the checks that depend on it.
  Documented mode is the default; draft mode checks values and
  declarations against the category proposals together with the shared
  proposals of `naming/properties.json`.
- The OSIRIS JSON Lexicon checker compares the naming definitions with
  each other, so a repeated or conflicting definition is reported on the
  naming schema when it is written, even before a module uses the
  property. `T-NAM-006` (warning) reports a property a category naming
  schema defines again although `naming/properties.json` or the same
  file already defines it, a proposal identical to the definition it
  would change, and a definition repeated identically in two categories,
  which belongs in `naming/properties.json`. `T-NAM-007` (error) reports
  two definitions that apply together and that no value can satisfy,
  because their types do not overlap or their `x_osiris_unit` values
  differ. A proposal that changes a documented definition and different
  definitions of one name in two categories are not reported.
- `osirisjson lexicon check [path ...]` checks OSIRIS JSON Lexicon
  sources offline and read-only. A path is the OSIRIS JSON Lexicon root,
  such as `lexicon/v1.1`, a category directory under `resources/`,
  `naming/`, `log/` or one source file; with no path the working
  directory is used. The whole root is always checked and only findings
  in the given paths are reported; a category also covers its naming
  schema. A path the checker never reads, such as a module directly
  under `resources/`, a README, a directory below a category or a
  category without modules, exits with `2` instead of passing unchecked.
  Example resources are checked against the OSIRIS JSON v1.1 core schema
  embedded in the SDK. The schema is not published yet, so this release
  embeds none and reads `schema/v1.1/osiris.schema.json` two levels
  above the root; the command exits with `2` when it is missing.
  `--mode documented|draft` selects the naming checks,
  `--format text|json`, `--color` and `--verbose` work as for
  `validate`. Each finding shows its `T-*` code, file, JSON Pointer and,
  for a schema evaluation, the schema and keyword location; text output
  closes with the description of every code shown, and json output adds
  the line and column of each finding and the digests of the core schema
  and the registry. The exit status is `0` without error findings, `1`
  with error findings and `2` when the sources could not be checked.
- The schema of one operational log record is derived from
  `log/log.json`: closed record, scope and generator objects, value
  registries as enumerations, and for each event its attributes,
  message, scope class, ordered severity rules and constraints.
- `osirisjson lexicon check` derives that schema too. `T-LOG-003`
  (error) reports an attribute schema, severity condition or
  constraint that does not compile, and `T-LOG-004` (error) an example
  record that fails the schema; example records are read from the
  optional top-level `examples` array of `log/log.json`. `T-LOG-001`
  and `T-LOG-002` also cover the record attributes the events rely on,
  attribute locations, scope classes and a `log_contract_version`
  that differs from the contract version. `T-CAT-001` rejects an entry
  member named `category`, `module` or `source`, which the registry
  sets.
- The OSIRIS JSON Lexicon checker bounds the schema walks of its
  declaration and example checks: at most 1000 nesting levels, and in
  total the step budget of `Limits.MaxSteps`. A walk past either bound,
  or a canceled context, stops the check at once with an error that
  wraps the evaluation budget error and no findings, wherever the budget
  runs out, so a large or recursive profile cannot exhaust memory.
- `osirisjson lexicon generate [root]` writes the files at the
  OSIRIS JSON Lexicon root from the sources: `registry.json` (every type
  definition with its property profile, category, module and source
  location), `resources.json` (index of the resource types),
  `properties.json` (naming definitions and profile declarations of
  each property, at any depth, with JSON types, unit and source
  location) and the schemas `osiris.lexicon.schema.json`,
  `osiris.properties.schema.json` and `osiris.log.schema.json`. The
  same sources always give the same bytes. The sources are checked
  first and nothing is generated when an error is found; warnings are
  counted. Only files that are missing or differ are written, each
  through a temporary file. `--check` writes nothing and exits with
  `1` when a file is missing or changed. A JSON file at the root that
  is not generated exits with `1` in both forms and is never deleted.
  The report is JSON by default; `--format text` prints it as text.
  `connections.json` and `groups.json` are not generated, because the
  sources define no connection or group types.
- `osirisjson log validate [input ...]` checks the operational logs that
  OSIRIS JSON Producers write in JSON mode against the draft log
  contract `1.1.0-draft.1` of the OSIRIS JSON Lexicon. An input is a
  file, a directory with `*.jsonl` files or standard input. Each finding
  has an `L-*` code, line, column, JSON Pointer and event: `L-LIN-*` for
  JSON Lines rules, `L-REC-*` for rules every record shares and
  `L-EVT-*` for rules of its event. `--format`, `--color`, `--verbose`
  and the exit statuses work as for `validate`. A record of another
  contract version gets `L-REC-002` only. The order of events is not
  checked, and a log without records conforms.
- The Go package `go.osirisjson.org/sdk/logvalidation` runs the same
  checks on an `io.Reader`. Messages never quote values of the log. At
  most 50 findings of one code and 500 in total are listed, while
  `Report.Counts` covers all of them. A line longer than 1 MiB ends the
  validation without a verdict. The limits can be changed.
- The `L-*` registry, `validate/log-records.json` of the OSIRIS JSON
  Lexicon, is embedded unchanged with the other OSIRIS JSON Lexicon
  files, all from the same commit.
- Two files generated from the draft OSIRIS JSON v1.1 Lexicon are
  embedded: its catalog, `registry.json`, with 48 network resource
  types, and the log record schema, `osiris.log.schema.json`. For these
  files and the `T-*` registry, the manifest records the digest, the
  status, such as `draft`, and the source tree at a full commit hash. A
  file that does not match its entry, or files from different sources,
  fail the engine construction.
- `Report.Lexicon`, and `report.lexicon` in the json envelope, name the
  embedded OSIRIS JSON Lexicon catalog when the profile is `strict`.
  `ArtifactIdentity.Status`, json `status`, is its publication status.
- Level 3 domain advice for `--profile strict` and `ProfileStrict`,
  from the embedded OSIRIS JSON Lexicon catalog. V-DOM-001 (warning)
  reports a resource type the catalog does not define in a category it
  covers, and V-DOM-004 (info) a property value that fails the profile
  of its resource type. Neither fails a document. Types of categories
  without catalog entries, custom types, connection and group types and
  undeclared properties get no finding. The catalog is a draft for
  OSIRIS JSON v1.1, covers `network` resource types and is applied to
  every 1.x document.
- [OSIRIS JSON Lexicon guidelines](docs/guidelines/v1.0/OSIRIS-JSON-SDK-LEXICON.md)
  for contributors and maintainers of the OSIRIS JSON Lexicon: how to
  check a change, add a property, a type or a category, generate the
  derived files and detect drift, an example GitHub Actions job and a
  reference of every `T-*` code with the action to take. The migration
  guide describes how to roll back to v0.2.0.
- Every test binary of the module stops itself with exit status 2 and
  the stacks of its goroutines once the memory it holds passes 1 GiB,
  and caps the goroutine stack at 256 MiB. The limit applies to each
  test binary on its own, and a lower `GOMEMLIMIT` is kept.
  `OSIRIS_TEST_MEMORY_MIB` changes the memory limit, `0` disables it.
  Continuous integration runs the tests under `-timeout 5m`, and on
  Linux also under `ulimit -v`.

### Changed

- `Report.ContractVersion` is now `0.3`, for the new `Report.Lexicon`
  and `ArtifactIdentity.Status`.
- A `strict` report lists Level 3 in `LevelsRun` instead of
  `LevelsUnavailable`, and can hold warnings and info that `default`
  does not. Verdicts and exit statuses are unchanged. Text output names
  the OSIRIS JSON Lexicon version and status in a `note:` line instead
  of saying that Level 3 ran no checks.
- `Limits.MaxSchemaSteps` also bounds each Level 3 property profile.
- Colored text output shows the outcome of `validate`, `lexicon check`
  and `lexicon generate` as a badge, capital letters on a colored
  background, and severities in bold. Output without color and JSON
  output are unchanged.
- Every reference is resolved when a schema is compiled, including
  references in unused `$defs`, and a reference cycle that never
  descends into the instance is rejected at compile time instead of
  during validation. Results for OSIRIS JSON v1.0 documents are
  unchanged.
- A `$ref` must be a valid RFC 6901 JSON Pointer to a schema location.
  A reference to other data, such as an `examples` entry, is rejected;
  a pointer such as `~2`, or an array index such as `+0`, `-0` or
  `00`, no longer resolves.
- The error printed for a `--schema` file that cannot be compiled now
  ends with the schema location, for example `at #/$schema`.
- A `--schema` file must also conform to the Draft 2020-12 meta-schema;
  for example a `title` that is not a string is now rejected.
- A `$ref` to an anchor name that no `$dynamicAnchor` defines is
  reported as an unresolved reference instead of an unsupported
  feature. `$anchor` remains unsupported.
- `osirisjson --help`, and `osirisjson` with no arguments, print an
  overview of all commands instead of the `validate` usage, which
  `osirisjson validate --help` prints.
  Usage errors of `validate` now point to `osirisjson validate --help`.
- The guideline files are renamed from `OSIRIS-SDK-*.md` to
  `OSIRIS-JSON-SDK-*.md`; links to the old names on `main` break.

## [0.2.0] - 2026-12-17

This release changes results for some documents. `--profile strict`
now exits `0` for a document without errors, and several findings are
reported under more specific `V-*` codes. Programs that compare exit
statuses or diagnostic codes with SDK v0.1.0 should review the
Changed section below. The [migration guide](docs/guidelines/v1.0/OSIRIS-JSON-SDK-MIGRATION.md)
lists the differences from `@osirisjson/cli` 0.1.0 and how to pin and
roll back a release.

### Added

- [SDK guidelines](docs/guidelines/v1.0/README.md) for the validation
  engine, the `osirisjson` command and migration from `@osirisjson/cli`,
  including pinning and rollback instructions.
- A [comparison script](scripts/compare-validators.sh) that saves both
  validators reports and exit statuses for each file during migration.
- Diagnostic code V-DOC-006 "Invalid $schema value" (error, Level 1)
  for a `$schema` member that is not a string identifying a published
  OSIRIS JSON core schema; a non-string `$schema` was reported as
  V-DOC-002. The diagnostic registry now defines 74 V-* codes and its
  digest changes accordingly.
- `Report.LevelsUnavailable` and the json envelope member
  `levelsUnavailable`: levels the profile selects that have no rules in
  this release. Text output prints a `note:` line for each.
- `Config.LocalSchema` replaces the embedded v1.0 schema with a
  caller-supplied one, for drafts or mirrored copies. Reports name it
  with the new `ArtifactIdentity.Local` (json `"local": true`) and are
  not canonical OSIRIS JSON verdicts.
- `osirisjson validate --schema`: a `MAJOR.MINOR.PATCH` value works as
  `--schema-version`; any other value is the path of a local schema
  file. Text output prints a `note:` line naming the local schema and
  its digest.
- `osirisjson validate --verbose`: text output adds the line and column
  of each diagnostic and related location, and an excerpt of the
  document lines around each diagnostic.
- `osirisjson validate --color always|never|auto`: colors outcome and
  severity words in text output. `auto`, the default, colors when
  standard output is a terminal, `NO_COLOR` is empty and `TERM` is not
  `dumb`.
- `-v` for `--version`, also accepted after `validate`.

### Changed

- `--profile strict` now reaches a verdict from Levels 1 and 2, since
  Level 3 has no rules yet: a document without errors conforms (exit
  `0`) instead of getting no verdict (exit `2`). The report lists Level
  3 as unavailable so the missing checks stay visible.
- `Report.ContractVersion` is now `0.2`.
- A declared `version` whose MAJOR is not 1 is V-DOC-004 even when
  `$schema` or `Options.SchemaHint` selects the v1.0 schema; it was
  reported as V-DOC-002. A MAJOR with a leading zero (`01.0.0`) is
  V-DOC-004 as well.
- An empty resource, connection or group `type` is V-RES-004,
  V-CONN-006 or V-GRP-004 instead of V-TYPE-006; other naming pattern
  failures stay V-TYPE-006.
- A resource provider without `name` is V-PROV-001, an empty provider
  name V-PROV-002 and any other name that fails the provider name
  pattern V-PROV-003; all three were reported as V-RES-001. V-PROV-003
  moves from registry stage 2 to stage 1, where the schema enforces it,
  and the diagnostic registry digest changes accordingly.
- The V-TYPE-006 description now quotes the patterns the v1.0 schema
  applies: one for resource and group types, which need two or more
  segments, and one for connection types, which need one or more. It
  quoted a pattern the schema does not use. The diagnostic registry
  digest changes accordingly.
- An extension namespace key without the `osiris.` prefix is V-EXT-001
  and one with the prefix that fails the namespace pattern is V-EXT-002,
  on resources, connections and groups; both were reported as V-RES-001,
  V-CONN-001 or V-GRP-001. V-EXT-001 and V-EXT-002 move from registry
  stage 2 to stage 1, where the schema enforces them, and the V-EXT-002
  description now quotes the schema pattern. The diagnostic registry
  digest changes accordingly.
- An empty extension namespace key is V-EXT-001 on resources,
  connections and groups; it was reported as V-RES-001, V-CONN-001 or
  V-GRP-001.
- A `$schema` string that does not identify a published OSIRIS JSON
  core schema is V-DOC-006. Only an identifier of the form
  `https://osirisjson.org/schema/vMAJOR.MINOR/osiris.schema.json`
  takes part in version routing; for any other string the declared
  `version` routes. MAJOR and MINOR in the identifier have no leading
  zeros, so `v01.0` or `v1.00` is V-DOC-006 too. `$schema` stays
  optional and is never fetched.
- A JSON object holding none of `version`, `metadata` and `topology` is
  reported as V-DOC-002 with the message `expected an OSIRIS JSON
  document containing "version", "metadata" and "topology"`.
- Pattern failure messages print the pattern as written in the schema,
  `value does not match pattern ^[a-z0-9]+(?:\.[a-z0-9]+)+$`, instead
  of a Go-quoted string that doubled every backslash.

## [0.1.0] - 2026-12-08

### Added

- `validation` package: `New`, `Engine.Validate` and a versioned
  `Report` that records the engine version, input digest, schema
  identity, profile, levels run, completeness, verdict, full counts
  and a bounded, deterministically ordered diagnostic list.
  Truncating diagnostics never changes the verdict or the counts.
- Level 1 structural validation against the embedded OSIRIS JSON
  v1.0 schema, using a standard-library JSON Schema Draft 2020-12
  evaluator for the keyword subset the schema uses. Unsupported
  keywords, formats and reference forms are rejected when the schema
  is compiled.
- `date-time` (RFC 3339) and `uri` (RFC 3986) format assertions.
- Exact numeric comparison: numbers are never rounded through floating
  point.
- Embedded artifact bundle with a manifest of SHA-256 digests and
  published source URLs, verified at engine construction.
- Fail-closed errors: malformed JSON, trailing data, invalid UTF-8,
  cancellation and exceeded evaluation budgets return an error and never
  a conforming report.
- Conformance tests against a vendored subset of the official JSON
  Schema Test Suite (MIT).
- Shared conformance corpus in `testdata/conformance/v1.0`: synthetic
  valid, Level 1 invalid, Level 2 invalid and malformed documents with
  their expected verdict, codes and JSON Pointers per profile. The Go
  package and the `osirisjson` command are tested against the same
  expectations.
- Diagnostic code registry v1.0, embedded and digest-verified. This
  SDK is its authoritative home. It defines 73 V-* codes, including
  V-DOC-005 (newer minor version validated with a fallback schema).
  Every code for an OSIRIS JSON Specification rule links to its section
  of the OSIRIS JSON specification.
- Every `Diagnostic` carries a registered V-* `Code`; its level and
  severity come from the registry. `Report.Registry` identifies the
  registry used and `Engine.LookupCode` and `Engine.Codes` expose
  each code's title, description, OSIRIS JSON Specification reference
  and OSIRIS JSON Specification link. `New` fails if the engine could
  emit a code that is missing or deprecated in the registry.
- Level 1 document guards (V-DOC-001 to V-DOC-003) and version
  routing from `Options.SchemaHint`, then a `$schema` URI, then
  `version`. An unsupported major version stops validation with
  V-DOC-004; a newer minor version falls back to the 1.0 schema with a
  V-DOC-005 warning. Schema errors are classified into V-* codes by
  location and keyword.
- Diagnostic caps: at most `Limits.MaxPerCode` (default 50) entries
  per code plus one suppression notice and a V-DIAG-001 notice once
  `Limits.MaxDiagnostics` (default 500) entries are listed. Counts
  and the verdict still cover every finding.
- Diagnostic messages never quote document values. The document root
  is the empty JSON Pointer `""` (RFC 6901). Diagnostics are listed in
  a deterministic order: instance pointer, with numeric array
  indices, then schema pointer.
- Level 2 semantic validation, run by the `default` and `strict`
  profiles once Level 1 finds no errors: id uniqueness per scope
  (V-ID-001 to V-ID-003), connection endpoints (V-REF-001,
  V-REF-002), group members and children (V-REF-003, V-REF-004),
  group hierarchy cycles (V-REF-005) and custom `osiris.` types with
  fewer than three segments (V-TYPE-007). Resource, connection and
  group ids are separate namespaces and a group may have several
  parents. Cycles are found by an iterative search, so deep
  hierarchies cannot exhaust the stack, and a group that lists itself
  in `children` is reported once.
- `Diagnostic.Related` lists other locations involved in a finding:
  the first occurrence of a duplicate id, or the ids of the groups on
  a cycle in path order. Level 2 messages never quote ids or types.
- The `default` profile now yields a complete verdict. `strict` stays
  incomplete until Level 3 is available.
- `osirisjson` command, installed with
  `go install go.osirisjson.org/sdk/cmd/osirisjson@latest`.
  `osirisjson validate` checks files, the `*.json` files directly
  inside a directory, or standard input (`-` and the default when
  standard input is not a terminal). Flags: `--profile`,
  `--format text|json` and `--schema-version`, which pins the schema
  version in place of the document's `$schema` and `version`.
  Validation runs offline with the embedded artifacts.
- `osirisjson validate --format json` prints one result envelope per
  input (`envelopeVersion` 1.0): an indented object for one input and
  newline-delimited JSON for several. An envelope carries the status,
  verdict, completeness, levels run, counts, diagnostics with their
  code titles, a `codes` object with each present code's description
  and OSIRIS JSON Specification reference, and the engine, input digest,
  schema and registry identities. Inputs that could not be validated
  carry an `operationalError` with a `kind` and message instead.
- Text output lists each input's outcome and diagnostics, then a
  `Rules` section that explains every code shown once.
- Exit status: 0 when every input conforms (warnings allowed), 1 when
  any input has an error diagnostic, 2 when an input could not be
  validated or reached no verdict, or the command line is invalid. An
  empty directory and `--profile strict` without errors give 2, never
  a silent pass.
- Prebuilt `osirisjson` archives for Linux, macOS and Windows on
  amd64 and arm64, with SHA-256 checksums, attached to each GitHub
  release. Release builds are reproducible (`-trimpath`, no cgo) and
  report the release version in `--version` and
  `Report.EngineVersion`. They are built with the Go toolchain pinned
  in `go.mod` (go1.26.11); the module itself requires Go 1.25 or later.
- `Report.EngineVersion` and `osirisjson --version` name the SDK module
  version from the Go build information when it is not set at link time,
  so a program that requires a tagged release, or an `osirisjson`
  installed with `go install`, reports that release (for example
  `0.1.0`).

### Changed

- A resource, connection or group `type` that fails the naming
  pattern is now reported as V-TYPE-006 instead of the per-kind "type
  is empty" codes, and a `metadata.timestamp` that fails the schema
  pattern as V-META-002 instead of V-META-001.
- Diagnostic code registry: V-META-001 is now titled "Missing or
  invalid metadata" and also covers metadata values that fail the
  schema other than the timestamp format.

[Unreleased]: https://github.com/osirisjson/osiris-sdk/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/osirisjson/osiris-sdk/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/osirisjson/osiris-sdk/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/osirisjson/osiris-sdk/releases/tag/v0.1.0
