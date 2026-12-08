# What does this PR change?

## Why is it needed?
<!-- Link the issue or discussion this follows, or explain why none exists. -->

## How was it tested?
<!-- Commands run, documents used, new or changed tests. -->

## Change type
- [ ] Editorial (docs or comments only, no behavior change)
- [ ] Internal (refactor or tests, no change to results or exported Go identifiers)
- [ ] Validation behavior (a verdict, code, JSON Pointer, diagnostic
      order, envelope field or exit status changes)
- [ ] Go package or command line (new or changed exported symbol,
      flag or output format)
- [ ] Breaking (callers or scripts must change)

## Checklist
- [ ] I linked the relevant issue or discussion (or explained why none
      exists)
- [ ] I kept the scope focused and avoided unrelated changes
- [ ] I added or updated tests, and conformance documents or expected
      outputs where behavior changed
- [ ] I updated the README or package documentation (if applicable)
- [ ] I added an entry under `[Unreleased]` in `CHANGELOG.md` (if
      behavior, the Go package or the command line changed)
- [ ] I did not add a third-party dependencies, only used Go standard library
- [ ] I did not include real production data (IP addresses, hostnames,
      credentials, serial numbers) in code, tests or docs
- [ ] Registry changes: no released code changed meaning or was reused,
      and the manifest digest is updated
- [ ] `gofmt -l .` prints nothing
- [ ] `go vet ./...`, `go build ./...` and `go test -count=1 ./...`
      pass
- [ ] `./scripts/integration-test.sh` passes
- [ ] Commit messages follow Conventional Commits

## Breaking changes
<!-- If none, write "None". Otherwise describe what callers must change. -->
