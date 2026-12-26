# OSIRIS JSON SDK guidelines v1.0

> [!NOTE]
> These guidelines describe SDK `v0.2.0` for OSIRIS JSON v1.0 documents.
> The OSIRIS JSON specification defines what a valid document is.

| If you are | Start here | What you will learn |
|---|---|---|
| Embedding validation in a Go program | [Validation engine](OSIRIS-SDK-VALIDATION-ENGINE.md) | Build an engine, read a report and understand version routing, diagnostic codes, ordering and caps |
| Checking the logs of an OSIRIS JSON Producer | [Producer logs](OSIRIS-SDK-CLI.md#10-producer-logs) | Validate logs with `osirisjson log validate` or the Go package `logvalidation`, separate from document validation |
| Running `osirisjson` in a terminal or CI | [Command line](OSIRIS-SDK-CLI.md) | Choose inputs and flags, read text and JSON output and handle exit statuses |
| Moving from `@osirisjson/cli` or upgrading the SDK | [Migration and rollback](OSIRIS-SDK-MIGRATION.md) | Compare results on your documents, pin a release and roll back |
| Working on the specification or schema | [OSIRIS JSON specification](https://github.com/osirisjson/osiris/tree/main/specification/v1.0/OSIRIS-JSON-v1.0.md) | Understand the normative rules the SDK enforces |
| Implementing or evolving validation rules | [Validation levels](https://github.com/osirisjson/osiris/tree/main/docs/guidelines/v1.0/OSIRIS-VALIDATION-LEVELS.md) | Understand the validation levels, severities and how rules evolve |

The guidelines are licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
The OSIRIS JSON SDK code is licensed under the [Apache License 2.0](../../../LICENSE).
