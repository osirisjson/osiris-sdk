# Contributing to the OSIRIS JSON SDK

The OSIRIS JSON SDK is developed in public and welcomes contributions
of any size: bug reports, conformance documents, documentation fixes,
reviews and code.

The SDK in it's initial release is the reference validator for
OSIRIS JSON, so its results are relied on by producers before they
publish a document and by consumers before they import one. Correctness,
stable codes and reproducible results matter more here than new features.

## Quick principles

- **Quality over volume.** A few well-scoped contributions beat many
  low-impact issues or pull requests.
- **Context matters.** Explain *why* a change is needed, not only
  *what* you changed.
- **Be kind and patient.** Maintainers review issues and pull
  requests alongside their regular jobs, mostly in the evenings and at
  weekends.

## What you can contribute

### Documentation (recommended starting point)

- Fix typos, broken links and unclear wording.
- Improve examples of the `osirisjson` command and the Go package.
- Clarify a diagnostic code's title or description.

### Conformance documents

The shared corpus in `testdata/conformance/v1.0` is read by both the
Go package tests and the `osirisjson` command tests. A new document that
exercises an untested rule or an edge case is one of the most useful
contributions. See the corpus `README.md` for its directories and for
how to record the expected outcome.

### Bug reports and validation differences

If a document gets a verdict, code or JSON Pointer you believe is
wrong, open a **Validation result difference** issue with a minimal,
sanitized document that reproduces it.

### Code

Fixes to the engine, the command and the tests. For a new capability,
open a feature request first so the design can be agreed before you
write code.

### Specification and schema

The OSIRIS JSON specification and JSON Schema are maintained in
[osirisjson/osiris](https://github.com/osirisjson/osiris). Propose
changes to them there, not here.

## Rules specific to this repository

### Diagnostic codes

The diagnostic code registry,
`internal/bundle/assets/diagnostics/v1.0/codes.json`, is maintained in
this SDK and is the authoritative list of OSIRIS JSON `V-*` codes.

- Never change the meaning of a released code and never reuse one.
- To retire a code, mark it deprecated and name its replacement.
- A new code needs a title, a description, a `stage` (the validation
  level that emits it), a default severity and, for a specification
  rule, a `specRef` and `specUrl` for the OSIRIS JSON specification
  section it enforces.
- After editing the registry, update its SHA-256 digest in
  `internal/bundle/assets/manifest.json`. The engine refuses to start
  with a wrong digest, and `New` fails when the engine could emit a
  code that is missing or deprecated.

### Embedded schema

`internal/bundle/assets/schema/v1.0/osiris.schema.json` is a
byte-identical copy of the published OSIRIS JSON schema, recorded with
its source URL and digest in the bundle manifest. Never edit it by hand:
a schema change starts in the specification repository and is imported
here once it is published.

### Embedded Lexicon files

The files in `internal/bundle/assets/lexicon/v1.1/` come from the
OSIRIS JSON Lexicon in the
[specification repository](https://github.com/osirisjson/osiris):

- `validate/authoring.json`, the authoritative list of `T-*` codes, is a
  source file of the Lexicon;
- `registry.json`, the catalog, and `osiris.log.schema.json`, the log
  record schema, are generated from its sources.

Never edit them here. A new `T-*` code is added to the Lexicon first and
imported with the check that reports it. To import or refresh the files:

1. Check out the specification repository at a pushed commit, without
   local changes, and run `osirisjson lexicon generate` on its Lexicon
   root.
2. Copy the three files unchanged to the same paths below
   `internal/bundle/assets/lexicon/v1.1/`.
3. Update their `lexicon-diagnostics`, `lexicon` and `log-schema`
   entries in the bundle manifest, all with version `1.1`, the `status`
   of the sources, the digest and the same source URL,
   `https://github.com/osirisjson/osiris/tree/<commit>/lexicon/v1.1`,
   with the full commit hash.

### Behavior changes

Any change to a verdict, a code, a JSON Pointer, the order of
diagnostics, a `--format json` envelope field or an exit status is a
change in validation behavior.

It needs:

- an updated expected outcome in `testdata/conformance/v1.0/expected`
  or `testdata/cli`, reviewed as part of the pull request;
- an entry in [CHANGELOG.md](CHANGELOG.md) under `[Unreleased]`.

### Dependencies

The module uses the Go standard library only.
Do not add a third-party dependency, if you believe one is needed,
open an issue to discuss it first.

### Test data

Use synthetic data only. Never include real production data (IP
addresses, hostnames, credentials, serial numbers, MAC addresses) in
code, tests or documentation. Use the RFC documentation ranges:

| Kind | Use |
|---|---|
| IPv4 | `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24` (RFC 5737) |
| IPv6 | `2001:db8::/32` (RFC 3849) |
| MAC | `00:00:5E:00:53:00` to `00:00:5E:00:53:FF` (RFC 9542) |
| DNS names | `example.com`, `example.net`, `example.org` (RFC 2606) |
| Device names | `LAB-`, `TEST-`, `FAKE-` or `STUB-` prefixes |
| Serial numbers | `TST` prefix, e.g. `TST0000001` |

### Code style

- Format with `gofmt` and follow
  [Go doc comment style](https://go.dev/doc/comment).
- Every `.go` file starts with a short comment that explains what it
  contains.
- Keep comments and Markdown prose within 72 columns (RFC 7994),
  excluding links, code and tables.
- Plain ASCII: use `->` for arrows and `-` for dashes.
- Diagnostic messages never quote document values.

## Getting started

1. Fork the repository and clone.
2. Create a branch from `dev`: `feature/<short-topic>` or
   `fix/<short-topic>`.
3. Make your changes in small, focused commits.
4. Run the checks below.
5. Open a pull request against `dev`. Open it as a draft early if you
   want feedback.

```bash
gofmt -l .
go vet ./...
go build ./...
go test -count=1 ./...
./scripts/integration-test.sh
```

Each test binary stops itself with exit status 2 and a
`testguard: memory use ...` message, followed by the goroutine stacks,
once the memory it holds passes 1 GiB. The stacks show which walk or
evaluation ran away. The limit applies to each test binary on its own:
`go test ./...` runs several package binaries at once, so the whole run
can hold several times the limit. A lower `GOMEMLIMIT` you set is kept.
Set `OSIRIS_TEST_MEMORY_MIB` to another number of MiB to change the
limit, or to `0` while profiling. A new test package must call
`testguard.Start` from its `TestMain`; copy the `main_test.go` of an
existing package. To bound the whole run on Linux, compiler included,
as continuous integration does:

```bash
(ulimit -v 8388608; go test -count=1 -timeout 5m ./...)
```

`main` holds released versions only, it is updated from `dev` when a
release is cut.

## Commit messages

Use [Conventional Commits](https://www.conventionalcommits.org/):
`type(scope): description`, for example
`fix(validation): report duplicate group ids once`. Common types are
`feat`, `fix`, `docs`, `test`, `refactor` and `chore`. Mark a breaking
change with `!`, for example `feat(cli)!: rename --schema-version`.

## AI-assisted contributions

Using AI as a helper is fine. Mass-producing issues or pull requests
without understanding the project is not.

**If you use AI:**

- You are responsible for correctness and scope.
- Read and understand the code and specification you are changing.
- Run the tests and checks yourself.
- Do not open issues you have not reproduced.
- Avoid drive-by refactors that rename or reformat large areas
  without purpose.

**Maintainers may close without extended discussion:**

- Duplicate issues.
- Issues without reproducible steps or context.
- Pull requests that are clearly low-effort, auto-generated or not
  aligned with the project direction.

## Code of Conduct

Participation in the OSIRIS JSON community is governed by the
[Code of Conduct](CODE_OF_CONDUCT.md).

## Licensing

By contributing, you agree that your contributions are licensed under
the project's [Apache License 2.0](LICENSE).
