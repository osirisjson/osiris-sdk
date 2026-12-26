# OSIRIS JSON SDK - Conformance corpus v1.0

Small, reviewed, synthetic OSIRIS JSON v1.0 documents with the outcome
the validation engine MUST report for each. The Go package tests
(`validation/conformance_test.go`) and the `osirisjson` command tests
(`cmd/osirisjson`) read the same files, so both entry points MUST agree
on every verdict, code and pointer.

Every document carries neutral synthetic data only.
Several documents deliberately carry hostile or unusual string content
that a correct validator MUST accept unchanged.

## Directories

| Directory | Contract |
|---|---|
| `valid/` | Conforms under the `basic`, `default` and `strict` profiles. |
| `invalid-schema/` | Fails Level 1 (document guards, version routing or the JSON Schema) under every profile. |
| `invalid-graph/` | Passes Level 1 but fails Level 2 (ids and references), so it conforms under `basic` only. `strict` reaches the `default` verdict. |
| `malformed/` | Not exactly one well-formed JSON value; refused before validation runs. |
| `expected/` | `outcomes.json`: the verdict and the ordered diagnostic codes and JSON Pointers per document and profile. A `strict` entry is present only where Level 3 adds advice. |

### valid/

| File | Covers |
|---|---|
| `mixed-provider.json` | Several providers, plus resource and connection types the OSIRIS JSON Lexicon does not define. |
| `lexicon-advice.json` | Level 3 advice under `strict`: V-DOM-001 for an unknown `network` type and V-DOM-004 for a string `mtu`. An undeclared property, a custom type, a `compute` type and a connection type get none. |
| `no-provider.json` | A document whose provider is not a well-known one. |
| `unknown-fields.json` | Declares version `1.4.0` and adds unknown members at every level. Its `$schema` names v1.0, which takes precedence in version routing, so no fallback warning is reported. |
| `injection-strings.json` | Markup, control characters and quoting in string values. |

### invalid-schema/

| File | Expected code |
|---|---|
| `bad-semver.json` | V-DOC-003 |
| `bad-timestamp.json` | V-META-002 |
| `custom-provider-no-namespace.json` | V-RES-001 once, at the provider object |
| `empty-type.json` | V-CONN-006, V-GRP-004 and V-RES-004 for empty types |
| `extension-bad-key.json` | V-EXT-001 at the offending extension member |
| `extension-empty-key.json` | V-EXT-001 for an empty extension namespace key on a connection, a group and a resource |
| `extension-namespace.json` | V-EXT-002 for a connection and a group namespace with the `osiris.` prefix but a malformed remainder, V-EXT-001 for a resource key containing `/` |
| `missing-version.json` | V-DOC-002 |
| `not-osiris-document.json` | V-DOC-002 at the root pointer `""` for a JSON object holding none of `version`, `metadata` and `topology` |
| `provider-name.json` | V-PROV-001, V-PROV-002 and V-PROV-003 for a missing, empty and uppercase provider name |
| `provider-namespace-misuse.json` | V-RES-001 |
| `root-not-object.json` | V-DOC-001 at the root pointer `""` |
| `schema-hint-hides-major.json` | V-DOC-004: declares `2.0.0` while `$schema` names v1.0 |
| `schema-not-uri.json` | V-DOC-006 |
| `schema-unrelated.json` | V-DOC-006: an otherwise valid document whose `$schema` names an unrelated schema |
| `several-errors.json` | V-META-002, V-CONN-001, V-GRP-006 and V-TYPE-006 in pointer order |
| `type-pattern.json` | V-TYPE-006 for a resource, a connection and a group type |
| `wrong-major-semver.json` | V-DOC-004 |

### invalid-graph/

| File | Expected code |
|---|---|
| `dangling-connection.json` | V-REF-002 |
| `duplicate-resource-id.json` | V-ID-001 |
| `group-self-child.json` | V-REF-005 once for a group that is its own child |

### malformed/

| File | Problem |
|---|---|
| `malformed-json.json` | Not well-formed JSON. |
| `trailing-json.json` | Data after the top-level value. |

## Changing the corpus

Add a document to the bucket that states its contract, add its entry
to `expected/outcomes.json`, and run `go test ./...`. Review a changed
outcome as a change in validation behavior: it belongs in the
CHANGELOG.
