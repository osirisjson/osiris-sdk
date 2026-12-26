# The OSIRIS JSON SDK

[![GitHub License](https://img.shields.io/github/license/osirisjson/osiris-sdk?style=flat-square&color=142C49&labelColor=23355F)](https://github.com/osirisjson/osiris-sdk/blob/main/LICENSE)
[![Go Reference](https://img.shields.io/badge/Go-Reference-142C49?style=flat-square&labelColor=23355F&logo=go&logoColor=white)](https://pkg.go.dev/go.osirisjson.org/sdk)
[![GitHub Release](https://img.shields.io/github/v/release/osirisjson/osiris-sdk?style=flat-square&color=142C49&labelColor=23355F)](https://github.com/osirisjson/osiris-sdk/releases/latest)
[![Security Rating](https://sonarcloud.io/api/project_badges/measure?project=osirisjson_osiris-sdk&metric=security_rating)](https://sonarcloud.io/component_measures?metric=security_rating&id=osirisjson_osiris-sdk)

> [!NOTE]
> During `v0.x`, OSIRIS JSON SDK behavior may change between minor
> releases. We record changes in the [changelog](CHANGELOG.md). We plan
> to deprecate `osirisjson/osiris-toolbox` after OSIRIS JSON SDK `v0.3.0`
> introduces Level 3 validation. See the [migration guide](docs/guidelines/v1.0/OSIRIS-JSON-SDK-MIGRATION.md)
> if you use `@osirisjson/cli`.

The **OSIRIS JSON SDK** is the reference validation engine for
[OSIRIS JSON](https://github.com/osirisjson/osiris) documents.
It ships as Go packages and as a command, `osirisjson`, that share the
same rules, codes and results. See [Go packages](#go-packages).

## Where the OSIRIS JSON SDK fits

OSIRIS JSON is an Open Specification that describe infrastructures at a
point in time generating a vendor-neutral JSON document: its resources,
how they connect and how they are grouped. The OSIRIS JSON SDK is the
part that checks documents against the rules of the OSIRIS JSON
Specification.

```mermaid
flowchart LR
  SPEC["OSIRIS JSON Specification and schema"] -- "define the rules" --> SDK["OSIRIS JSON SDK"]
  PROD["OSIRIS JSON Producer"] -- "writes" --> DOC["OSIRIS JSON document"]
  DOC -- "is read by" --> CONS["OSIRIS JSON Consumer"]
  SDK -- "validates" --> DOC
```

| Part | What it does | Repository |
|---|---|---|
| OSIRIS JSON Specification | Defines the vendor-neutral format, its JSON Schema and the OSIRIS JSON Lexicon of types and property names | [osiris](https://github.com/osirisjson/osiris) |
| OSIRIS JSON SDK | Validates documents, OSIRIS JSON Producer logs and OSIRIS JSON Lexicon sources | This repository |
| OSIRIS JSON Producers | Read infrastructure from a vendor and write OSIRIS JSON documents | [osiris-producers](https://github.com/osirisjson/osiris-producers) |
| OSIRIS JSON Consumers | Read OSIRIS JSON documents and turn them into documentation and diagrams | [osiris-consumers](https://github.com/osirisjson/osiris-consumers) |

An OSIRIS JSON Producer can validate a document before it publishes it,
and an OSIRIS JSON Consumer before it imports it. You can also run
`osirisjson` yourself, on any document.

## Principles

| Principle | Description |
|---|---|
| Offline | The OSIRIS JSON schema and the diagnostic code registry are embedded and verified by SHA-256 digest. Validation never touches the network and never fetches a schema named by a document. |
| Exact | The engine reads the exact input bytes. It never rounds numbers, never drops unknown members and never modifies the input. |
| Fail closed | Malformed JSON, cancellation or an exceeded budget return an error, never a conforming result. |
| Explainable | Every finding carries a stable `V-*` code, an RFC 6901 JSON Pointer and a link to the OSIRIS JSON specification section it enforces. |
| Standard Go library only | The module has no third-party dependencies. |

## Getting started

This example sets up a Go project that validates an OSIRIS JSON document
with the OSIRIS JSON SDK. It needs Go 1.25 or later.

**Create the project**

```bash
mkdir -p ~/osirisjson/hello
cd ~/osirisjson/hello
go mod init osirisjsonhello
```

**Add the OSIRIS JSON SDK dependency**

```bash
go get go.osirisjson.org/sdk@v0.3.0
```

**Write the code** in `main.go`

```go
package main

import (
	"context"
	"fmt"
	"os"

	"go.osirisjson.org/sdk/validation"
)

func main() {
	data, err := os.ReadFile("snapshot.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	// Build the engine once and reuse it across documents.
	eng, err := validation.New(validation.Config{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	rep, err := eng.Validate(context.Background(), data,
		validation.Options{Profile: validation.ProfileDefault})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	if rep.Complete && rep.Conforms {
		fmt.Println("conforms")
		return
	}
	for _, d := range rep.Diagnostics {
		info, _ := eng.LookupCode(d.Code)
		fmt.Printf("%s %s %s: %s\n", d.Severity, d.Code, d.Pointer, info.Title)
	}
	if !rep.Complete {
		fmt.Fprintln(os.Stderr, "validation incomplete")
		os.Exit(2)
	}
	os.Exit(1)
}
```

A `Report` is a positive assertion only when both `Complete` and
`Conforms` are true. It also records the engine version, the input
SHA-256 digest and the identities of the schema and registry that were
used. `Counts` and the verdict always cover every finding, even when the
diagnostic list is capped (see `validation.Limits`).

**Save a document** as `snapshot.json` in the project directory.
You can use this minimal example or a snapshot from an
[OSIRIS JSON producer](https://github.com/osirisjson/osiris-producers).

```json
{
  "version": "1.0.0",
  "metadata": { "timestamp": "2026-01-01T00:00:00Z" },
  "topology": { "resources": [] }
}
```

**Build and run** the program to check the document.

```bash
go build -o check .
./check
```

The example prints `conforms` and exits with `0`. The program exits
with `1` for an invalid document or `2` if it cannot reach a verdict.
For example, saving the [duplicate ID fixture](testdata/conformance/v1.0/invalid-graph/duplicate-resource-id.json)
as `snapshot.json` and running `./check` again produces this diagnostic
and exits with `1`.

```text
error V-ID-001 /topology/resources/1/id: Duplicate resource id
```

## Installation and command line

The `osirisjson` command validates files, directories and standard
input without writing any Go code. [INSTALL.md](INSTALL.md) explains
how to install it from a prebuilt archive or with `go install`, how to
verify and how to use its flags and exit statuses.

## Validation levels and profiles

| Level | Checks | `basic` | `default` | `strict` |
|---|---|---|---|---|
| 1 Structural | Document guards, version routing, JSON Schema Draft 2020-12 with `date-time` and `uri` formats | Yes | Yes | Yes |
| 2 Semantic | Unique ids per scope, connection endpoints, group members and children, group hierarchy cycles, custom type naming | - | Yes | Yes |
| 3 Domain advice | Resource types and property values compared with the OSIRIS JSON Lexicon | - | - | Yes |

Levels 2 and 3 run only when Level 1 found no errors.

> [!IMPORTANT]
> Level 3 findings are warnings and info, so `strict` reaches the same
> verdict as `default`. They come from the draft OSIRIS JSON v1.1
> OSIRIS JSON Lexicon, which so far covers `network` resource types.
> Types of other categories are not checked. See
> [Level 3 domain advice](docs/guidelines/v1.0/OSIRIS-JSON-SDK-VALIDATION-ENGINE.md#43-level-3-domain-advice).

When [version routing](docs/guidelines/v1.0/OSIRIS-JSON-SDK-VALIDATION-ENGINE.md#5-version-routing)
selects a newer minor of a supported major, the OSIRIS JSON SDK uses the newest
bundled schema of that major and reports `V-DOC-005`. An unsupported
declared major stops validation with `V-DOC-004`.

## Go packages

| Package | Checks | Input | Codes |
|---|---|---|---|
| `go.osirisjson.org/sdk/validation` | An OSIRIS JSON document | The whole document in memory | `V-*` |
| `go.osirisjson.org/sdk/logvalidation` | The operational log of an OSIRIS JSON Producer | A stream, read line by line | `L-*` |

The packages are separate because a log is not an OSIRIS JSON document:
a conforming log says nothing about the documents the OSIRIS JSON
Producer wrote.
`logvalidation` has no profiles or validation levels, and has its own
`Options` and `Report`. Packages under `internal/` are implementation
details that other Go modules cannot import.

## OSIRIS JSON Producer logs

`osirisjson log validate run.jsonl` checks the operational log that an
OSIRIS JSON Producer writes in JSON mode, one JSON record per line. Go
programs use the package `go.osirisjson.org/sdk/logvalidation`. Findings
carry `L-*` codes and say nothing about the validity of a document. The
log contract is a draft for OSIRIS JSON v1.1. See [OSIRIS JSON Producer logs](docs/guidelines/v1.0/OSIRIS-JSON-SDK-CLI.md#10-osiris-json-producer-logs).

## OSIRIS JSON Lexicon sources

`osirisjson lexicon check lexicon/v1.1` checks the source files of the
[OSIRIS JSON Lexicon](https://github.com/osirisjson/osiris) before you
open a pull request there, and `osirisjson lexicon generate` builds the
files derived from them. Findings carry `T-*` codes. The
[OSIRIS JSON Lexicon guidelines](docs/guidelines/v1.0/OSIRIS-JSON-SDK-LEXICON.md)
explain how to add a property or a type, what to do about each code and
how to run the checks in CI. The v1.1 OSIRIS JSON Lexicon is a draft on
a [feature branch](https://github.com/osirisjson/osiris/tree/feature/osiris-1-1-spec-and-taxonomy/lexicon/v1.1)
of the OSIRIS JSON Specification repository and is not on its `main`
branch yet.

## Guidelines

The [OSIRIS JSON SDK guidelines](docs/guidelines/v1.0/README.md)
describe the validation engine, the `osirisjson` command, the OSIRIS
JSON Lexicon checks and how to migrate, pin a release and roll back.

## Opening issues

If you encounter a bug in the OSIRIS JSON SDK for Go, we would like to
hear about it. Search the existing issues to see whether others are
experiencing the same problem before opening a new one. Please include
the version of the OSIRIS JSON SDK for Go, the Go version and the
operating system you are using, and a reproduction case when
appropriate.

GitHub issues are intended for bug reports and feature requests.
Do not report security vulnerabilities in a public issue, follow
[SECURITY.md](SECURITY.md) instead.

## Feedback and contributing

You can open pull requests for fixes or additions to the OSIRIS JSON
SDK for Go, read [CONTRIBUTING.md](CONTRIBUTING.md) first. All pull
requests must be submitted under the Apache 2.0 license and are
reviewed before being merged. Accompanying unit tests, where possible,
are really appreciated. Participation is governed by the
[Code of Conduct](CODE_OF_CONDUCT.md).

We welcome ideas and feedback, you can [start a discussion](https://github.com/orgs/osirisjson/discussions).

## Related projects

| Project | Role |
|---|---|
| [OSIRIS JSON Specification](https://github.com/osirisjson/osiris) | OSIRIS JSON specification and JSON Schema, the source of the embedded schema. |
| [OSIRIS JSON Producers](https://github.com/osirisjson/osiris-producers) | Discover and normalize infrastructure resources across public and on-premises environments. Generate portable, vendor-neutral OSIRIS JSON snapshots for topology analysis, documentation, audits, automation and integrations under your control, with optional AI, agents, and MCP workflows. |
| [OSIRIS JSON Consumers](https://github.com/osirisjson/osiris-consumers) | Turn OSIRIS JSON portable infrastructure snapshots into PDF, Markdown and Excel infrastructure documentation and editable draw.io topology diagrams without AI, licenses or vendor-specific applications. |

## License

The OSIRIS JSON SDK is licensed under the [Apache License 2.0](LICENSE).
The JSON Schema Test Suite files under `internal/schema/testdata` keep
their MIT license. The JSON Schema Draft 2020-12 meta-schemas under
`internal/schema/metaschema`, embedded in the OSIRIS JSON SDK and the
`osirisjson` command, are used under the BSD 3-clause license in
[their `LICENSE`](internal/schema/metaschema/LICENSE). The guidelines
under `docs/guidelines` are licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
