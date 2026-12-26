# OSIRIS JSON SDK guidelines v1.0

> [!NOTE]
> These guidelines describe OSIRIS JSON SDK `v0.3.0` for OSIRIS JSON
> v1.0 documents and the sources of the draft [OSIRIS JSON v1.1 Lexicon](https://github.com/osirisjson/osiris/tree/feature/osiris-1-1-spec-and-taxonomy/lexicon/v1.1).
> The OSIRIS JSON specification defines what a valid document is.
> `v1.0` in the folder name is the version of these guidelines, not of
> the OSIRIS JSON Lexicon.

New to OSIRIS JSON? [Where the OSIRIS JSON SDK fits](../../../README.md#where-the-osiris-json-sdk-fits)
explains how the OSIRIS JSON Specification, OSIRIS JSON Producers, the
OSIRIS JSON SDK and OSIRIS JSON Consumers work together.

| If you are | Start here | What you will learn |
|---|---|---|
| Embedding validation in a Go program | [Validation engine](OSIRIS-JSON-SDK-VALIDATION-ENGINE.md) | Build an engine, read a report and understand version routing, diagnostic codes, ordering and caps |
| Checking the logs of an OSIRIS JSON Producer | [OSIRIS JSON Producer logs](OSIRIS-JSON-SDK-CLI.md#10-osiris-json-producer-logs) | Validate logs with `osirisjson log validate` or the Go package `logvalidation`, separate from document validation |
| Running `osirisjson` in a terminal or CI | [Command line](OSIRIS-JSON-SDK-CLI.md) | Choose inputs and flags, read text and JSON output and handle exit statuses |
| Contributing to the OSIRIS JSON Lexicon, or maintaining it | [OSIRIS JSON Lexicon](OSIRIS-JSON-SDK-LEXICON.md) | Check your changes, look up a `T-*` code, generate the derived files and set up the CI job |
| Moving from `@osirisjson/cli` or upgrading the OSIRIS JSON SDK | [Migration and rollback](OSIRIS-JSON-SDK-MIGRATION.md) | Compare results on your documents, pin a release and roll back |
| Working on the OSIRIS JSON Specification or schema | [OSIRIS JSON specification](https://github.com/osirisjson/osiris/tree/main/specification/v1.0/OSIRIS-JSON-v1.0.md) | Understand the normative rules the OSIRIS JSON SDK enforces |
| Implementing or evolving validation rules | [Validation levels](https://github.com/osirisjson/osiris/tree/main/docs/guidelines/v1.0/OSIRIS-VALIDATION-LEVELS.md) | Understand the validation levels, severities and how rules evolve |

The guidelines are licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
The OSIRIS JSON SDK code is licensed under the [Apache License 2.0](../../../LICENSE).
