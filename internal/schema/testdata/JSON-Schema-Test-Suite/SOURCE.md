# OSIRIS JSON SDK - JSON Schema Test Suite subset

This directory holds an unmodified subset of the official
[JSON Schema Test Suite](https://github.com/json-schema-org/JSON-Schema-Test-Suite),
used to verify the OSIRIS JSON schema evaluator in `internal/schema`.
The files are test data only and are distributed under the MIT
license reproduced in `LICENSE`.

- Upstream revision: `e2a68a15cd490750fd6b95e604e4054d7d978d1f` (2026-11-16)
- Upstream path: `validation/tests/`
- Dialect under test: Draft 2020-12, format assertion enabled

Only files for keywords and formats that the OSIRIS JSON v1.0 schema
uses are copied, plus optional numeric and regex fidelity files. To
update, sync the same file names from a newer upstream revision,
record the revision above and rerun `go test ./internal/schema/`.