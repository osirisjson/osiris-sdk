#!/usr/bin/env bash
# OSIRIS JSON SDK - integration test at the process and module boundary.
#
# The Go tests exercise the validation package and the osirisjson
# command in process. This script checks what they cannot:
#
#   1. a release-style build of osirisjson (-trimpath, version set with
#      -ldflags) reports the injected version;
#   2. the built binary, run from outside the repository, returns the
#      documented exit status for every conformance corpus bucket and
#      prints parseable JSON envelopes;
#   3. a separate Go module that imports only the public validation
#      package builds and reaches the same verdicts as the binary.
#
# Usage:
#
#   ./scripts/integration-test.sh
#
# Requires go and jq.
#
# Environment:
#
#   OSIRISJSON_BIN  path of an already built osirisjson binary to test
#                   instead of building one (the version check is then
#                   skipped)
#
# Exit status is 0 when every check passes and 1 otherwise.

set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
corpus="$root/testdata/conformance/v1.0"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

failures=0
fail() {
	echo "FAIL: $*" >&2
	failures=$((failures + 1))
}

# expect_exit WANT ARGS... runs osirisjson with ARGS and checks its
# exit status.
expect_exit() {
	local want="$1"
	shift
	local got=0
	"$bin" "$@" >"$work/stdout" 2>"$work/stderr" || got=$?
	if [[ "$got" -ne "$want" ]]; then
		fail "osirisjson ${*//$root\//}: exit $got, want $want"
		sed 's/^/  stderr: /' "$work/stderr" >&2
	else
		echo "ok   exit $want: osirisjson ${*//$root\//}"
	fi
}

# 1. Release-style build.
version="0.0.0-integration"
if [[ -n "${OSIRISJSON_BIN:-}" ]]; then
	bin="$OSIRISJSON_BIN"
else
	bin="$work/osirisjson"
	(cd "$root" && CGO_ENABLED=0 go build -trimpath \
		-ldflags "-X go.osirisjson.org/sdk/validation.EngineVersion=$version" \
		-o "$bin" ./cmd/osirisjson)
	got="$("$bin" --version)"
	if [[ "$got" != "osirisjson $version" ]]; then
		fail "--version printed \"$got\", want \"osirisjson $version\""
	else
		echo "ok   version: $got"
	fi
fi

# 2. Exit status per corpus bucket, run from outside the repository.
cd "$work"
expect_exit 0 validate "$corpus/valid"
expect_exit 0 validate --profile basic "$corpus/valid"
expect_exit 1 validate "$corpus/invalid-schema"
expect_exit 1 validate "$corpus/invalid-graph"
expect_exit 0 validate --profile basic "$corpus/invalid-graph"
expect_exit 2 validate "$corpus/malformed"
expect_exit 0 validate --profile strict "$corpus/valid"
expect_exit 1 validate --profile strict "$corpus/invalid-graph"
expect_exit 0 validate - <"$corpus/valid/no-provider.json"
expect_exit 2 validate --profile unknown "$corpus/valid"
mkdir -p "$work/empty"
expect_exit 2 validate "$work/empty"
expect_exit 0 log validate "$root/testdata/log/valid"
expect_exit 1 log validate "$root/testdata/log/invalid"
expect_exit 0 log validate - <"$root/testdata/log/valid/contract-examples.jsonl"
expect_exit 2 log validate "$work/empty"

# Every NDJSON line of a multi-input run must be a JSON object.
"$bin" validate --format json "$corpus/valid" "$corpus/invalid-graph" \
	>"$work/envelopes.ndjson" || true
lines=0
while IFS= read -r line; do
	lines=$((lines + 1))
	if ! printf '%s' "$line" | jq -e 'type == "object"' >/dev/null 2>&1; then
		fail "--format json line $lines is not a JSON object"
	fi
done <"$work/envelopes.ndjson"
want=$(find "$corpus/valid" "$corpus/invalid-graph" -maxdepth 1 \
	-name '*.json' -type f | wc -l)
if [[ "$lines" -ne "$want" ]]; then
	fail "--format json printed $lines envelopes, want $want"
else
	echo "ok   json: $lines envelopes"
fi

# 3. External module importing only the exported validation package.
example="$work/example"
mkdir -p "$example"
cat >"$example/go.mod" <<EOF
module example.com/validation-example

go 1.25.0

require go.osirisjson.org/sdk v0.0.0

replace go.osirisjson.org/sdk => $root
EOF
cat >"$example/main.go" <<'EOF'
// Command validation-example prints "conforms" or "does not conform"
// for each OSIRIS JSON file named on the command line, using only the
// exported identifiers of the validation package.
package main

import (
	"context"
	"fmt"
	"os"

	"go.osirisjson.org/sdk/validation"
)

func main() {
	eng, err := validation.New(validation.Config{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, path := range os.Args[1:] {
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		rep, err := eng.Validate(context.Background(), data,
			validation.Options{})
		switch {
		case err != nil:
			fmt.Println("no verdict")
		case rep.Complete && rep.Conforms:
			fmt.Println("conforms")
		default:
			fmt.Println("does not conform")
		}
	}
}
EOF
(cd "$example" && GOFLAGS=-mod=mod GOPROXY=off go build -o example .)

for file in "$corpus"/valid/*.json "$corpus"/invalid-schema/*.json \
	"$corpus"/invalid-graph/*.json; do
	pkg="$("$example/example" "$file")"
	cli=0
	"$bin" validate "$file" >/dev/null 2>&1 || cli=$?
	case "$pkg:$cli" in
	"conforms:0" | "does not conform:1") ;;
	*) fail "$(basename "$file"): package says \"$pkg\", CLI exits $cli" ;;
	esac
done
echo "ok   package and command agree on every corpus document"

if [[ "$failures" -ne 0 ]]; then
	echo "$failures integration check(s) failed" >&2
	exit 1
fi
echo "all integration checks passed"
