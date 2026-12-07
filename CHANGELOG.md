# Changelog - OSIRIS JSON SDK

All notable behavioral changes to the `go.osirisjson.org/sdk` are
documented in this file.

The format follows:
- [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)

Versioning follows:
- [Semantic Versioning](https://semver.org/spec/v2.0.0.html)

To maintain a consistent line width across `CHANGELOG.md` and all
documents (excluding links, code examples, and tables), we adhere to:
- [RFC 7994](https://datatracker.ietf.org/doc/html/rfc7994#section-4.3)

---

## [Unreleased]

### Added

- `validation` package: `New`, `Engine.Validate` and a versioned
  `Report` that records the engine version, input digest, schema
  identity, profile, levels run, completeness, verdict, full counts
  and a bounded, deterministically ordered diagnostic list.
  Truncating diagnostics never changes the verdict or the counts.
- Level 1 structural validation against the embedded OSIRIS JSON
  v1.0 schema, using a standard-library JSON Schema Draft 2020-12
  evaluator for the keyword subset the schema uses. Unsupported keywords
  formats and reference forms are rejected when the schema is compiled.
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