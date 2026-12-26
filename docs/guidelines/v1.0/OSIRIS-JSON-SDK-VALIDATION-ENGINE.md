# OSIRIS JSON SDK Validation Engine Guidelines<!-- omit in toc -->
| Field     | Value |
| --------- | ----- |
| Authors   | Tia Zanella [skhell](https://github.com/skhell) |
| Revision  | 1.0.0-DRAFT |
| Creation date      | 17 December 2026 |
| Last revision date | 26 December 2026 |
| Status    | Draft |
| Document ID | OSIRIS-ADG-SDK-VE-1.0 |
| Document URI | [OSIRIS-ADG-SDK-VE-1.0](https://github.com/osirisjson/osiris-sdk/tree/main/docs/guidelines/v1.0/OSIRIS-JSON-SDK-VALIDATION-ENGINE.md) |
| Document Name | OSIRIS JSON SDK Validation Engine Guidelines |
| OSIRIS JSON Specification ID | OSIRIS-1.0 |
| OSIRIS JSON Specification URI | [OSIRIS-1.0](https://github.com/osirisjson/osiris/tree/main/specification/v1.0/OSIRIS-JSON-v1.0.md) |
| OSIRIS JSON Schema URI | [OSIRIS-1.0](https://osirisjson.org/schema/v1.0/osiris.schema.json) |
| OSIRIS JSON SDK release | `go.osirisjson.org/sdk` v0.3.0 |
| License   | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) |
| Repository | [github.com/osirisjson/osiris-sdk](https://github.com/osirisjson/osiris-sdk) |

This document describes the behavior of the OSIRIS JSON validation
engine, the Go package `go.osirisjson.org/sdk/validation`: what it
accepts, the order in which it checks a document, how it selects a
schema, what a report asserts and how diagnostic codes evolve. It is
written for developers who embed the engine in an OSIRIS JSON Producer,
an OSIRIS JSON Consumer, an editor integration or a CI tool, and for
contributors who change the engine.

The OSIRIS JSON Specification and core Schema define what a valid
document is. This guideline defines how the OSIRIS JSON SDK reports on
it. The [package reference](https://pkg.go.dev/go.osirisjson.org/sdk/validation)
documents every exported identifier. The `osirisjson` command is
described in [OSIRIS-ADG-SDK-CLI-1.0](OSIRIS-JSON-SDK-CLI.md).

The operational logs of OSIRIS JSON Producers are not OSIRIS JSON
documents. A separate package, `go.osirisjson.org/sdk/logvalidation`,
validates them, with its own report and `L-*` codes. This guideline does
not cover it; see [OSIRIS JSON Producer logs](OSIRIS-JSON-SDK-CLI.md#10-osiris-json-producer-logs)
in the CLI guideline.

# Table of contents<!-- omit in toc -->
- [1 Principles](#1-principles)
- [2 Engine lifecycle](#2-engine-lifecycle)
  - [2.1 Building an engine](#21-building-an-engine)
  - [2.2 Local schemas](#22-local-schemas)
  - [2.3 Engine version](#23-engine-version)
- [3 Validating a document](#3-validating-a-document)
  - [3.1 Input contract](#31-input-contract)
  - [3.2 Options and profiles](#32-options-and-profiles)
  - [3.3 Report or error](#33-report-or-error)
- [4 Validation pipeline](#4-validation-pipeline)
  - [4.1 Level 1 structural](#41-level-1-structural)
  - [4.2 Level 2 semantic](#42-level-2-semantic)
  - [4.3 Level 3 domain advice](#43-level-3-domain-advice)
- [5 Version routing](#5-version-routing)
- [6 The report](#6-the-report)
  - [6.1 Verdict](#61-verdict)
  - [6.2 Artifact identities](#62-artifact-identities)
- [7 Diagnostics](#7-diagnostics)
  - [7.1 Diagnostic fields](#71-diagnostic-fields)
  - [7.2 Ordering](#72-ordering)
  - [7.3 Caps and counts](#73-caps-and-counts)
- [8 Diagnostic code registry](#8-diagnostic-code-registry)
  - [8.1 Registry entries](#81-registry-entries)
  - [8.2 Stability rules](#82-stability-rules)
  - [8.3 Changing the engine safely](#83-changing-the-engine-safely)
- [9 Schema evaluator](#9-schema-evaluator)
- [10 Compatibility and versioning](#10-compatibility-and-versioning)

# 1 Principles

| Principle | What it means for callers |
|---|---|
| Offline | The schema, the diagnostic registry and the OSIRIS JSON Lexicon catalog are embedded in the module and verified by SHA-256 digest when an engine is built. Validation makes no network request and never fetches a schema named by a document. |
| Exact | The engine reads the exact input bytes. It never rounds numbers through floating point, never drops unknown members and never modifies or rewrites the input. |
| Fail closed | Input that cannot be validated returns an error, never a conforming report. A report is a positive assertion only when it is complete and conforming. |
| Explainable | Every finding carries a registered `V-*` code, an RFC 6901 JSON Pointer and, through the registry, a link to the OSIRIS JSON Specification section it enforces. |
| Diagnostic messages | Messages omit document values. Pointers can include input property names, and the report records the declared version when it is a string. |
| Standard library only | The module has no third-party dependencies. |

# 2 Engine lifecycle

## 2.1 Building an engine

`validation.New(cfg)` builds an `Engine`. It:

1. loads the embedded artifact manifest and verifies the SHA-256 digest
   of every embedded artifact, among them the OSIRIS JSON v1.0 Schema,
   the v1.0 diagnostic registry and the OSIRIS JSON Lexicon catalog;
2. compiles the OSIRIS JSON Schema and the property profiles of the
   catalog, rejecting any keyword, format or
   reference form the evaluator does not implement (see
   [9 Schema evaluator](#9-schema-evaluator));
3. checks that every code the engine can emit is registered, not
   deprecated and assigned to the level that emits it.

Any failure returns an error and no engine. A program that cannot
build an engine has no trustworthy validator and MUST NOT continue as
if documents were valid.

An `Engine` is immutable and safe for concurrent use. Build it once,
at program start, and share it: `New` does the expensive work, and each
`Validate` call allocates only its own per-call state.

## 2.2 Local schemas

`Config.LocalSchema` replaces the embedded OSIRIS JSON v1.0 Schema with
a caller-supplied schema, for example a draft under review or a mirrored
copy. Document guards and version routing are unchanged: the local
schema takes the place of the OSIRIS JSON v1.0 Schema. The engine
assumes JSON Schema Draft 2020-12 when the local schema omits its
dialect. It rejects other dialects and unsupported keywords.

> [!NOTE]
> Reports produced with a local schema set `Report.Schema.Local` and
> record the caller's `Source` and the schema digest. Such a report is
> not a canonical OSIRIS JSON verdict. An OSIRIS JSON Producer
> publication gate or an OSIRIS JSON Consumer import policy MUST NOT
> accept it as one.

## 2.3 Engine version

`validation.EngineVersion` names the OSIRIS JSON SDK release in every
report. Release builds of `osirisjson` set it at link time. Any other
build takes the `go.osirisjson.org/sdk` module version from the Go build
information, without the leading `v`: `0.3.0` for a program that
requires `v0.3.0`, a pseudo-version for a build from a git checkout,
and `(devel)` when no version is recorded.

# 3 Validating a document

```go
eng, err := validation.New(validation.Config{})
if err != nil {
	return err // no validator
}
rep, err := eng.Validate(ctx, data, validation.Options{
	Profile: validation.ProfileDefault,
})
if err != nil {
	return err // no verdict for this input
}
if rep.Complete && rep.Conforms {
	// publish or import
}
```

## 3.1 Input contract

`Validate` takes the document as `[]byte`, not as a decoded Go value,
so the engine checks exactly the bytes that are stored, sent or
published. The input MUST be:

- valid UTF-8, without a byte order mark;
- exactly one JSON value; trailing non-whitespace is rejected.

Input that breaks these rules returns a `*validation.SyntaxError`
holding the byte offset of the problem and a message that never quotes
input content. Duplicate object member names are accepted and the last
value is used.

Numbers are compared exactly as written, so a value outside the range
of a Go `float64` or an integer with many digits is neither rounded
nor rejected by the decoder.

## 3.2 Options and profiles

| `Options` field | Meaning |
|---|---|
| `Profile` | `basic`, `default` or `strict`. Empty means `default`. Any other value is an error. |
| `SchemaHint` | A `MAJOR.MINOR.PATCH` version that selects the schema in place of the document's `$schema` and `version`, for example a CLI flag or an editor workspace pin. See [5 Version routing](#5-version-routing). |
| `Limits` | Bounds on the listed diagnostics and on schema evaluation. Zero fields use the defaults. Negative values are an error. See [7.3 Caps and counts](#73-caps-and-counts). |

| Profile | Levels required | Use it for |
|---|---|---|
| `basic` | 1 | Fast structural checks, for example while an OSIRIS JSON Producer is being written. |
| `default` | 1, 2 | Publication and import gates. A document that passes is structurally valid and referentially sound. |
| `strict` | 1, 2, 3 | Reviews that also want Level 3 advice. Its findings are warnings and info, so `strict` reaches the same verdict as `default`. |

## 3.3 Report or error

`Validate` separates a document that fails validation from a document
that could not be validated.

| Outcome | Returned | Example |
|---|---|---|
| Conformance failure | a `Report` with `Conforms` false | a duplicate resource id, a missing `version` |
| No verdict | a non-nil error and an empty `Report` | malformed JSON, cancellation, deadline, exceeded budget, invalid options |

| Error | Cause |
|---|---|
| `*validation.SyntaxError` | The input is not one well-formed JSON value in UTF-8. |
| `validation.ErrBudgetExceeded` | Schema evaluation exceeded `Limits.MaxSchemaSteps`. |
| `context.Canceled`, `context.DeadlineExceeded` | The context ended before a verdict. |
| other | Invalid options, such as an unknown profile or a negative limit. |

Callers MUST treat every error as "not validated". A publication or
import gate that reaches an error MUST fail closed.

# 4 Validation pipeline

```mermaid
flowchart TD
  IN["Input bytes"] --> DEC{"One JSON value
  in UTF-8?"}
  DEC -- "no" --> ERR["SyntaxError
  no verdict"]
  DEC -- "yes" --> G["Level 1 document guards
  V-DOC-001..004"]
  G -- "guard failed" --> R["Report"]
  G -- "passed" --> RT["Version routing
  V-DOC-004, 005, 006"]
  RT -- "unsupported major" --> R
  RT --> S["Level 1 schema
  classified V-* codes"]
  S -- "Level 1 errors or basic" --> R
  S -- "no errors, default or strict" --> L2["Level 2 semantic
  V-ID, V-REF, V-TYPE-007"]
  L2 -- "default" --> R
  L2 -- "strict" --> L3["Level 3 domain advice
  V-DOM-001, 004"]
  L3 --> R
```

Each level assumes the guarantees of the levels before it. Level 1
errors stop validation: Levels 2 and 3 do not run, because a
structurally invalid document cannot be checked reliably and more levels
cannot clear an error. Level 2 errors do not stop Level 3, whose rules
do not use ids or references. Level 1 warnings, such as V-DOC-005, do
not stop validation.

## 4.1 Level 1 structural

Level 1 runs in three steps.

1. **Document guards.** The document MUST be a JSON object
   (V-DOC-001) with a `version` member (V-DOC-002) that is a
   `MAJOR.MINOR.PATCH` string (V-DOC-003). A declared MAJOR other than
   1 is V-DOC-004. Any guard failure produces one error and stops
   validation before the schema runs. An object holding none of
   `version`, `metadata` and `topology` gets a V-DOC-002 message saying
   that an OSIRIS JSON document was expected.
2. **Version routing** selects the schema, see [5 Version routing](#5-version-routing).
3. **Schema evaluation and classification.** The document is evaluated
   against the selected schema, with the `date-time` and `uri` formats
   asserted. Each schema error is classified into a `V-*` code by its
   instance location, failing keyword and, for `required`, the missing
   property name, with path prefix fallbacks such as V-RES-001 for any
   other failure inside a resource.

Classification rules worth knowing:

| Finding | Code |
|---|---|
| empty resource, connection or group `type` | V-RES-004, V-CONN-006, V-GRP-004 |
| any other `type` that fails the naming pattern | V-TYPE-006 |
| `metadata.timestamp` that is not RFC 3339 | V-META-002 |
| resource `provider` without `name`, with an empty name, or with a name failing the pattern | V-PROV-001, V-PROV-002, V-PROV-003 |
| extension namespace key without the `osiris.` prefix, the empty key included | V-EXT-001 |
| extension namespace key with the prefix that fails the namespace pattern | V-EXT-002 |
| `$schema` that is not a string | V-DOC-006 |

## 4.2 Level 2 semantic

Level 2 checks relationships within one document. Rules run in this
order, each in document order:

1. Id uniqueness per scope: resources (V-ID-001), connections
   (V-ID-002) and groups (V-ID-003). The second and later occurrences
   are reported, each related to the first. The three scopes are
   separate namespaces.
2. Connection endpoints: `source` (V-REF-001) and `target`
   (V-REF-002) MUST name a resource.
3. Groups: a group listing its own id in `children` (V-REF-005),
   `members` that name no resource (V-REF-003) and `children` that name
   no group (V-REF-004).
4. Group hierarchy cycles (V-REF-005), found by an iterative search
   that cannot exhaust the stack. A group MAY have several parents;
   only a path that returns to a group is a cycle. A self reference
   found in step 3 is not reported again.
5. Custom type naming (V-TYPE-007): a type with the `osiris.` prefix
   needs at least three segments, `osiris.<namespace>.<type>`.

When an id occurs more than once, references resolve to its first
occurrence. Cycles apply only to the group hierarchy, never to the
connection graph.

## 4.3 Level 3 domain advice

Level 3 compares resources with the embedded OSIRIS JSON Lexicon
catalog. Rules run in this order, each in document order:

1. Resource types (V-DOM-001, warning): the catalog does not define the
   type, although it defines other types of the same category, the first
   segment of the type.
2. Property values (V-DOM-004, info): a value in the `properties` of a
   known type fails the property profile of that type.

| Resource in the document | Finding |
|---|---|
| `network.switch.port` with `"mtu": 9000` | none |
| `network.switch.port` with `"mtu": "9000"` | V-DOM-004 at the `mtu` value, because the profile expects an integer |
| `network.switch.port` with a property the profile does not declare | none, because the profiles allow additional properties |
| `network.switch.ports` | V-DOM-001 |
| `compute.vm` | none, because the catalog in this release defines no `compute` types |
| `osiris.example.widget` | none, a custom type |

Level 3 findings are advice. They never fail a document, and an unknown
type remains valid. No finding does not mean that a type is standard: a
category the catalog does not cover is not checked. The catalog in this
release covers `network` resource types. It defines no connection or
group types, so those are not checked either.

> [!IMPORTANT]
> The embedded catalog is a draft for OSIRIS JSON v1.1, as
> `Report.Lexicon.Status` records. The engine applies it to every
> OSIRIS JSON 1.x document, including those that declare `1.0.0`. Types
> and profiles MAY change before publication, and findings with them.

# 5 Version routing

Routing decides which bundled schema checks the document. It never
fetches anything.

| Step | Rule |
|---|---|
| 1 | The declared `version` MAJOR MUST be 1, whatever selects the schema. Otherwise V-DOC-004, and validation stops. A schema hint never hides the declared version. |
| 2 | `$schema` is optional. When it is a string it MUST identify a published OSIRIS JSON core schema, `https://osirisjson.org/schema/vMAJOR.MINOR/osiris.schema.json`, with no leading zeros in MAJOR or MINOR. Any other string is V-DOC-006 and takes no part in routing. |
| 3 | The routing version is, in order of precedence: `Options.SchemaHint`, then the MAJOR.MINOR of a recognized `$schema`, then `version`. |
| 4 | A routing MAJOR other than 1, or a hint that is not `MAJOR.MINOR.PATCH`, is V-DOC-004, and validation stops. |
| 5 | A routing MINOR newer than the newest bundled schema of MAJOR 1 (`1.0` in this release) is validated against that schema with a V-DOC-005 warning: fields introduced by the newer MINOR are not checked. |
| 6 | A different PATCH is always accepted. |

| Document | Result |
|---|---|
| `"version": "1.0.0"` | v1.0 schema |
| `"version": "1.0.7"` | v1.0 schema |
| `"version": "1.3.0"` | v1.0 schema, V-DOC-005 warning |
| `"version": "2.0.0"` | V-DOC-004 |
| `"version": "2.0.0"` and a `1.0.0` hint | V-DOC-004 |
| `"$schema": "https://example.org/x.json"` | V-DOC-006, routed by `version` |
| `"$schema": "https://osirisjson.org/schema/v1.00/osiris.schema.json"` | V-DOC-006, routed by `version` |

A V-DOC-005 report can conform, but it asserts only what the bundled
schema checks. Callers that MUST check every field of a newer MINOR
need an OSIRIS JSON SDK release that bundles that schema.

# 6 The report

| Field | Meaning |
|---|---|
| `ContractVersion` | Shape and semantics of `Report`, see [10](#10-compatibility-and-versioning). `0.3` in this release. |
| `EngineVersion` | OSIRIS JSON SDK release that produced the report. |
| `InputSHA256` | Lowercase hex SHA-256 of the exact input bytes. |
| `DeclaredVersion` | The document's `version` when it is a string, otherwise empty. |
| `Schema`, `Registry` | Identities of the artifacts used, see [6.2](#62-artifact-identities). |
| `Lexicon` | Identity of the embedded OSIRIS JSON Lexicon catalog when `Profile` is `strict`, otherwise nil. Level 3 does not run after a Level 1 error, see `LevelsRun`. |
| `Profile` | The effective profile. |
| `LevelsRun` | Levels that ran, in order. |
| `LevelsUnavailable` | Levels the profile selects that this release cannot run. Empty in this release. |
| `Complete` | The verdict is final for the profile. |
| `Conforms` | `Complete` and no error diagnostic. |
| `Counts` | Errors, warnings and infos over every finding. |
| `Diagnostics` | The listed findings, capped and ordered. |
| `Truncated` | Some findings are not listed. |

## 6.1 Verdict

A report is a positive assertion only when `Complete` and `Conforms`
are both true. Warnings and info findings never fail a document.

`Complete` is true when every available level of the profile ran, or
when a Level 1 failure decided the outcome. In this release every report
returned without an error is complete.
Callers SHOULD still check `Complete`: a future release MAY return an
incomplete report, for example when a required level cannot run.

`Limits.MaxPerCode` and `Limits.MaxDiagnostics` cap the list without
changing the verdict or `Counts`. Exceeding `Limits.MaxSchemaSteps`
returns `validation.ErrBudgetExceeded` and leaves the caller without
a verdict.

## 6.2 Artifact identities

`Report.Schema` and `Report.Registry` record the `Kind`, `Version`,
`SHA256` and `Source` of the artifacts the engine used. The embedded
schema's `Source` is its published URL; the diagnostic registry is
maintained in this OSIRIS JSON SDK and has no `Source`. `Local` is true
for a schema supplied through `Config.LocalSchema`.

`Report.Lexicon` has the same members. Its `Status` is the publication
status of the catalog, such as `draft`, and its `Source` is the source
tree it was generated from, at one commit. `Status` is empty for the
other artifacts.

To reproduce a decision, retain the input digest, the artifact
digests, `EngineVersion`, `Profile` and any `Options.SchemaHint` and
custom limits used for the call. Record the hint and limits alongside
the report because the report does not include them.

# 7 Diagnostics

## 7.1 Diagnostic fields

| Field | Meaning |
|---|---|
| `Code` | Registered `V-*` code. Its level and severity come from the registry. |
| `Level` | Validation level that produced it. |
| `Severity` | `error`, `warning` or `info`. |
| `Pointer` | RFC 6901 JSON Pointer of the offending value. The document root is the empty pointer `""`, never `/`, which names the member whose name is empty. |
| `Keyword`, `SchemaPointer` | For schema findings, the failing keyword and its location in the schema. For V-DOM-004 the location is in the OSIRIS JSON Lexicon catalog. |
| `Message` | A fixed template filled only with text of the schema or the OSIRIS JSON Lexicon catalog, never with document values. |
| `Related` | Other locations involved: the first occurrence of a duplicate id, or the groups on a cycle in path order. |

A missing property is reported at the containing object; the message
names the property. Messages are explanations for people and are not
part of the contract. Program against `Code`, `Pointer` and `Severity`.

## 7.2 Ordering

The same input and configuration always yield the same list in the
same order:

1. Level 1 routing findings (V-DOC-006 for an unrecognized `$schema`
   string, then V-DOC-005);
2. Level 1 schema findings by instance pointer, comparing array
   indices numerically so `/10` follows `/2`, then by schema pointer;
3. Level 2 findings in rule order (see [4.2](#42-level-2-semantic)),
   each rule in document order;
4. Level 3 findings in rule order (see [4.3](#43-level-3-domain-advice)),
   each rule in document order, and those of one resource by pointer.

Reordering arrays in a document can change pointers and order but not
the set of violations.

## 7.3 Caps and counts

| `Limits` field | Default | Effect |
|---|---|---|
| `MaxPerCode` | 50 | At most this many diagnostics of one code are listed. The next one is replaced by a notice with the same code that further occurrences were suppressed. |
| `MaxDiagnostics` | 500 | Once this many entries are listed, a V-DIAG-001 warning at `""` is appended and listing stops. |
| `MaxSchemaSteps` | 50,000,000 | Subschema evaluations allowed in Level 1 and, separately, in each property profile Level 3 applies. Exceeding it returns `ErrBudgetExceeded`, no verdict. |

`Counts` covers every finding, including those not listed, and
excludes the V-DIAG-001 notice. `Truncated` is true when any finding is
not listed.

# 8 Diagnostic code registry

For OSIRIS JSON v1.0, OSIRIS JSON SDK `v0.3.0` uses the
[bundled diagnostic registry](../../../internal/bundle/assets/diagnostics/v1.0/codes.json)
as the authoritative list of codes it can emit. We maintain this
version of the registry in the OSIRIS JSON SDK. The engine embeds it in
the module and identifies it by version and SHA-256 digest.

## 8.1 Registry entries

| Member | Meaning |
|---|---|
| `code` | `V-<AREA>-<NNN>`, for example `V-REF-002`. |
| `stage` | Validation level that emits the code: 1, 2 or 3. |
| `defaultSeverity` | `error`, `warning` or `info`. |
| `title`, `description` | Short name and full explanation. |
| `specRef`, `specUrl` | The OSIRIS JSON Specification section the code enforces, when it enforces one. |
| `tags` | Free classification. |
| `deprecated`, `replacedBy` | A deprecated code is no longer emitted and names its replacement. |

The registry also reserves codes no engine emits yet, such as
`V-DOM-002` for connection types. Read entries through
`Engine.LookupCode(code)` and `Engine.Codes()`. The JSON output of
`osirisjson` includes the title of each diagnostic and the description
and OSIRIS JSON Specification reference of each code present.

## 8.2 Stability rules

- A code is never removed, reused or renamed, and its meaning never
  changes. A rule that needs a different meaning gets a new code.
- A code that is no longer emitted is deprecated with `replacedBy`
  naming a current code. The registry is rejected if a replacement is
  missing, deprecated or the code itself.
- We record changes to diagnostic assignments, stages and default
  severities in the [changelog](../../../CHANGELOG.md). Changing a
  registry entry changes its digest. The engine can also assign an
  existing code to a different finding without changing the registry.
  Check the engine version even when both artifact digests match.
- Severity changes follow the promotion paths of the
  [validation levels guideline](https://github.com/osirisjson/osiris/tree/main/docs/guidelines/v1.0/OSIRIS-VALIDATION-LEVELS.md):
  findings MAY move towards `error` only in a release that announces it.
- Message wording MAY improve in any release.

## 8.3 Changing the engine safely

| Change | Where | Verification |
|---|---|---|
| New or changed classification of a schema error | `validation/level1.go` | A fixture under `testdata/conformance/v1.0` with the expected code and pointer per profile; the Go API and the CLI share it. |
| New or changed Level 2 rule | `validation/level2.go` | A fixture under `testdata/conformance/v1.0/invalid-graph`. |
| New or changed Level 3 rule | `validation/level3.go` | A test with a synthetic catalog, and a `strict` expectation in the corpus. |
| New code or changed code text | the embedded registry and its manifest digest | `New` MUST still succeed; the CHANGELOG records the digest change. |
| Updated OSIRIS JSON schema | the embedded schema, byte-identical to the published file, and its manifest digest | The schema MUST compile with the supported keyword subset. |

A code the engine emits MUST be added to `level1Codes`, `level2Codes` or
`level3Codes` so that `New` verifies it against the registry.

# 9 Schema evaluator

Level 1 uses a JSON Schema Draft 2020-12 evaluator written with the Go
standard library for the keyword subset the OSIRIS JSON schemas and the
Draft 2020-12 meta-schemas use.
The evaluator is closed: compiling a schema that uses a keyword,
format or reference form outside the subset fails, so a schema change
can never be ignored silently.

| Group | Supported |
|---|---|
| Core | `$schema`, `$id` and `$vocabulary` at the resource root, `$ref` and `$dynamicRef` with a JSON Pointer fragment or a `$dynamicAnchor` name, `$dynamicAnchor`, `$defs`, `$comment` |
| Applicators | `allOf`, `anyOf`, `oneOf`, `not`, `if`, `then`, `else`, `properties`, `additionalProperties`, `items`, `propertyNames` |
| Validation | `type`, `enum`, `const`, `minimum`, `exclusiveMinimum`, `maximum`, `minLength`, `pattern`, `minItems`, `uniqueItems`, `required` |
| Formats, asserted | `date-time` (RFC 3339), `uri` and `uri-reference` (RFC 3986), `ipv4` (RFC 2673), `ipv6` (RFC 4291), `regex` (Go RE2 syntax) |
| Annotations | `title`, `description`, `default`, `examples`, `deprecated`, `readOnly`, `writeOnly`, `x_osiris_unit`, `x_osiris_suggested_values`, `x_osiris_replacement` |

Patterns use Go RE2 syntax; a pattern RE2 cannot compile is rejected
when the schema is compiled. Level 1 compiles one schema document, so
every `$ref` and `$dynamicRef` MUST target that document: either an RFC
6901 JSON Pointer to a schema location, never to other data such as an
`examples` entry, or the name of a `$dynamicAnchor` the document
defines. `$anchor` is not supported. Nothing is read from disk or the
network. Every reference is resolved when the schema is compiled,
including references in unused `$defs`. A reference cycle that never
descends into the instance is rejected: a static cycle anywhere in the
schema, and a cycle through a `$dynamicRef` to an anchor only when the
dynamic scope of an evaluation from the entry selects that anchor
(Draft 2020-12 section 8.2.3.2).
`minimum`, `exclusiveMinimum` and `maximum` compare exact decimal
values.

A schema that compiles with the subset is then checked against the
official Draft 2020-12 meta-schema and its vocabulary meta-schemas,
embedded unmodified and verified by digest. This catches schemas that
use only supported keywords but are still invalid, such as a
`$dynamicAnchor` name that is not an identifier, a `required` list with
duplicates or a `title` that is not a string. The compiler keeps every
failed meta-schema assertion of the first schema resource that does
not conform, each with its location in the schema and in the
meta-schema. The `osirisjson` command reports, for a `--schema` file,
how many assertions failed and the first one. The `regex` format, and
so the meta-schema check of `pattern`, uses Go RE2 syntax instead of
ECMA-262; a pattern RE2 cannot compile is reported as unsupported
before the meta-schema check runs. A `$vocabulary` that requires a
vocabulary outside Draft 2020-12 is rejected.

The evaluator is tested against a vendored subset of the official JSON
Schema Test Suite.

# 10 Compatibility and versioning

| Identifier | Where | Changes when |
|---|---|---|
| OSIRIS JSON SDK release | git tag, `Report.EngineVersion` | Every release. During `v0.x` a minor release MAY change results, the API or the command line; a patch release only fixes defects. |
| `ContractVersion` | `Report.ContractVersion` | The shape or meaning of `Report` changes. `0.2` added `LevelsUnavailable` and `ArtifactIdentity.Local`; `0.3` added `Lexicon` and `ArtifactIdentity.Status`. |
| Schema identity | `Report.Schema` | A new OSIRIS JSON schema is bundled. |
| Registry identity | `Report.Registry` | Any registry entry changes. |
| OSIRIS JSON Lexicon identity | `Report.Lexicon` | A new OSIRIS JSON Lexicon catalog is bundled. Level 3 findings MAY change; the verdict does not. |

The OSIRIS JSON specification version that documents declare is
independent of the OSIRIS JSON SDK version: OSIRIS JSON SDK `v0.3.0`
validates OSIRIS JSON `1.x` documents.

Every change in behavior is listed in the OSIRIS JSON SDK `CHANGELOG.md`.
Before upgrading, read the entries between the two releases and compare
results on your own documents; the [migration guide](OSIRIS-JSON-SDK-MIGRATION.md)
describes a side-by-side procedure and how to roll back.
