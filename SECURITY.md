# OSIRIS JSON SDK security policy

## Supported versions

| Version | Supported |
|---|---|
| Latest `v0.x` release | Yes |
| Older releases | No |

During initial development (`v0.x`) only the most recent tagged
release receives security fixes. Upgrade rather than patch an older
version.

## Reporting a vulnerability

**Please do not open a public GitHub issue for security vulnerabilities.**

Use one of the following private channels:

1. **GitHub private security advisory (preferred)**
   Open a [private security advisory](https://github.com/osirisjson/osiris-sdk/security/advisories/new).
   This keeps the report confidential until a fix is published.

2. **Email**
   Send a report to [tiazanella@osirisjson.org](mailto:tiazanella@osirisjson.org).
   Encrypt sensitive reports with the maintainer's GPG public key,
   fetched from a keyserver:

   `gpg --keyserver hkps://keys.openpgp.org --recv-keys 29B75E5B135F6B87`

### What to include

- A description of the vulnerability and its impact.
- The affected version (`osirisjson --version` or the module version
  in your `go.mod`) and package (`validation`, `cmd/osirisjson`).
- A minimal, sanitized OSIRIS JSON document or input that reproduces
  it, and the command or Go call used.
- The output you received, preferably `--format json`.
- Your suggested severity (Critical, High, Medium, Low or
  Informational).

### Response timeline

| Event | Target |
|---|---|
| Acknowledgement | Within 3 business days |
| Initial assessment | Within 7 business days |
| Fix or mitigation | Depends on severity, critical issues are prioritized immediately |
| Public disclosure | Coordinated with the reporter, typically after a fix is released |

If you have not received an acknowledgement within 3 business days,
follow up by email.

## Disclosure policy

This project follows **coordinated disclosure**:

1. The reporter submits a private report.
2. Maintainers confirm the issue and work on a fix.
3. A patched release is published.
4. A GitHub Security Advisory (with a CVE where applicable) is published.
5. The reporter is credited unless they ask to stay anonymous.

## Scope

This policy covers the `go.osirisjson.org/sdk` Go module and the
`osirisjson` release binaries:

- `validation` - the public validation package
- `internal/` - the embedded artifacts, registry and schema evaluator
- `cmd/osirisjson` - the command line

In scope, for example:

- **Verdict integrity:** a document that violates a Level 1 or
  Level 2 rule is reported as conforming, or an error that should stop
  validation produces a conforming report instead.
- **Artifact integrity:** the engine starts with an embedded schema or
  registry whose digest does not match the manifest.
- **Unbounded work:** an input that makes validation run without
  bound despite the evaluation budget (`Limits.MaxSchemaSteps`), or
  that crashes the process.
- **Network access:** any validation path that performs DNS lookups,
  network connections or fetches a schema named by the input.
- **Information leaks:** diagnostic messages or errors that quote
  document values beyond what the documented output contains.

## Out of scope

- Memory use proportional to input size. The engine and the command
  read the whole document into memory; applications that accept
  untrusted input must bound its size before calling `Validate`.
- Vulnerabilities in the Go toolchain or standard library; report
  those to the [Go project](https://go.dev/security/policy).
- Problems in an OSIRIS JSON other applications, report those to the
  project concerned repository.
- Social engineering attacks on maintainers.
- Theoretical vulnerabilities without a working proof of concept.

## Security practices for contributors

- The module uses the Go standard library only. Do not add dependencies.
- Validation never performs network access and never resolves
  external `$ref` or `$schema` URIs.
- Diagnostic messages never quote document values, they name
  locations with JSON Pointers.
- Fail closed: when validation cannot finish, return an error, never
  a conforming report.
- Every evaluation loop must respect the context and the evaluation
  budget.
- Never commit credentials, tokens or real infrastructure data. Use
  the synthetic test data described in
  [CONTRIBUTING.md](CONTRIBUTING.md).
- Release binaries are built from tagged commits with `-trimpath` and
  without cgo, their SHA-256 checksums are published with each release.

## Security contacts

| Role | Contact |
|---|---|
| Lead maintainer (email) | Tia Zanella `@skhell` - [tiazanella@osirisjson.org](mailto:tiazanella@osirisjson.org) |
| Lead maintainer (Matrix) | [@skhell:matrix.org](https://matrix.to/#/@skhell:matrix.org) |
| General community | [community@osirisjson.org](mailto:community@osirisjson.org) |
