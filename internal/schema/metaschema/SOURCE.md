# OSIRIS JSON SDK - JSON Schema Draft 2020-12 meta-schemas

This directory holds unmodified copies of the official JSON Schema
Draft 2020-12 meta-schema and its vocabulary meta-schemas. The schema
evaluator in `internal/schema` embeds them and checks every compiled
schema against them, offline.

- Upstream project: [json-schema-org/json-schema-spec](https://github.com/json-schema-org/json-schema-spec)
- Upstream branch and revision: `2020-12` at `601a66c8b0f25246bf0e1fb488c5b5f030a79b72` (2026-02-27)
- Upstream paths: `schema.json` and `meta/*.json`
- Published at `https://json-schema.org/draft/2020-12/<path>` without
  the `.json` suffix; the published files are byte-identical to the
  copies here
- License: the upstream repository is licensed under the BSD 3-clause
  license or the Academic Free License v3.0. The OSIRIS JSON SDK uses
  these files under the BSD 3-clause license. `LICENSE` is the
  upstream license file, unmodified, from the `main` branch at
  `aa9b2d32fc1a346fd20a2bb642408b9cc384dc81`.

| File | Registered as | SHA-256 |
|---|---|---|
| `draft2020-12/schema.json` | `https://json-schema.org/draft/2020-12/schema` | `41da76f5afb7ce062d248f762463a92f7ca47e4e0f905b224ba6afeef91ded0f` |
| `draft2020-12/meta/core.json` | `https://json-schema.org/draft/2020-12/meta/core` | `21f79d143fab1f180245c331e5657057045b36794d41fe151e6e4fed65035299` |
| `draft2020-12/meta/applicator.json` | `https://json-schema.org/draft/2020-12/meta/applicator` | `bf273b26f9f735b93ece78f2b61b36676e1d122ce78ab37ad5a2e45dfa1ca2b1` |
| `draft2020-12/meta/unevaluated.json` | `https://json-schema.org/draft/2020-12/meta/unevaluated` | `fc99f32188da41689a9382af174dd42e8b255e4374965c157b8286556b4ab2bc` |
| `draft2020-12/meta/validation.json` | `https://json-schema.org/draft/2020-12/meta/validation` | `e921c5b79264d3689af01c1af1ffdf692e09f1c45df90a0f08eb7288c9acdeab` |
| `draft2020-12/meta/meta-data.json` | `https://json-schema.org/draft/2020-12/meta/meta-data` | `c664d438a84d58889c8edecd248ce2f945a4bc0e3b087323b11303dc136abfbe` |
| `draft2020-12/meta/format-annotation.json` | `https://json-schema.org/draft/2020-12/meta/format-annotation` | `5c79404f831dd905c0f40fefac7c6f3e51bf3729b4a876a5c2020178d97f3bcc` |
| `draft2020-12/meta/content.json` | `https://json-schema.org/draft/2020-12/meta/content` | `a10456605b2b5bb12a1b4dcfc0300f02f54d3e8bb3646bed7724583866627682` |

`TestMetaSchemaDigests` fails if a file no longer matches its digest.
Never edit these files. To update, copy the same paths from a newer
upstream revision, confirm they still match the published files,
record the revision and digests above and in `metaschema.go`, and
rerun `go test ./internal/schema/`.
