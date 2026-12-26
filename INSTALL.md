# Installing the OSIRIS JSON SDK<!-- omit in toc -->

The OSIRIS JSON SDK comes in two forms:

- the **Go package** `go.osirisjson.org/sdk/validation`, which you add
  to a Go module to use it from your own code;
- the **`osirisjson` command**, which validates OSIRIS JSON documents
  from a terminal or a CI pipeline.

Prebuilt `osirisjson` binaries are provided for Linux, macOS and
Windows, so **Go is not required** to use the command.

**Useful links:** [Latest releases](https://github.com/osirisjson/osiris-sdk/releases), [README](README.md), [CHANGELOG](CHANGELOG.md)

## Table of contents<!-- omit in toc -->
- [1. Choose an installation method](#1-choose-an-installation-method)
- [2. Add the Go package to a module](#2-add-the-go-package-to-a-module)
- [3. Install from a release archive](#3-install-from-a-release-archive)
  - [3.1 Select the correct archive](#31-select-the-correct-archive)
  - [3.2 Verify the downloaded archive](#32-verify-the-downloaded-archive)
  - [3.3 Linux extract and install](#33-linux-extract-and-install)
  - [3.4 Apple macOS extract and install](#34-apple-macos-extract-and-install)
  - [3.5 Microsoft Windows extract and add to PATH](#35-microsoft-windows-extract-and-add-to-path)
- [4. Install with Go](#4-install-with-go)
- [5. Verify the installation](#5-verify-the-installation)
- [6. How to use it](#6-how-to-use-it)
- [7. Update an existing installation](#7-update-an-existing-installation)
- [8. Troubleshooting and security prompts](#8-troubleshooting-and-security-prompts)
  - [Command not found](#command-not-found)
  - [Permission denied or wrong architecture](#permission-denied-or-wrong-architecture)
  - [Apple macOS security prompts](#apple-macos-security-prompts)
  - [Microsoft Windows SmartScreen prompts](#microsoft-windows-smartscreen-prompts)
- [9. Documentation and support](#9-documentation-and-support)

## 1. Choose an installation method

| You want to | Method | Requires |
|---|---|---|
| From Go code | [`go get`](#2-add-the-go-package-to-a-module) | Go 1.25 or later |
| Linux, macOS or Windows | [Release archive](#3-install-from-a-release-archive) | Nothing |
| You already have Go | [`go install`](#4-install-with-go) | Go 1.25 or later |

Package manager installs (Homebrew, WinGet, Scoop, `.deb`, `.rpm`) are
not available yet.

## 2. Add the Go package to a module

From the directory of your Go module:

```bash
go get go.osirisjson.org/sdk@v0.3.0
```

Then import `go.osirisjson.org/sdk/validation`. The
[README](README.md#getting-started) has a complete example.
The commands in this guide target OSIRIS JSON SDK `v0.3.0`. If you are installing
another release, use its version throughout.

The module uses the Go standard library only, so `go get` adds no
other dependency to your `go.mod`.

## 3. Install from a release archive

A manual installation does not require Go.

### 3.1 Select the correct archive

On the [Releases page](https://github.com/osirisjson/osiris-sdk/releases)
choose the archive that matches your operating system and CPU
architecture:

| Operating system | Architecture | Asset file name |
|---|---|---|
| Linux | x86-64 | `osirisjson_<version>_linux_amd64.tar.gz` |
| Linux | ARM64 | `osirisjson_<version>_linux_arm64.tar.gz` |
| macOS | Intel (x86-64) | `osirisjson_<version>_darwin_amd64.tar.gz` |
| macOS | Apple Silicon (ARM64) | `osirisjson_<version>_darwin_arm64.tar.gz` |
| Windows | x86-64 | `osirisjson_<version>_windows_amd64.zip` |
| Windows | ARM64 | `osirisjson_<version>_windows_arm64.zip` |

`<version>` is the release version without the leading `v`, for
example `0.3.0`. Check your architecture with `uname -m` on Linux and
macOS (`x86_64` means `amd64`, `aarch64` or `arm64` means `arm64`).
On Windows, open **Settings -> System -> About -> System type**.

Each archive contains the `osirisjson` binary (`osirisjson.exe` on
Windows) at its top level, together with `LICENSE`, `README.md`,
`INSTALL.md` and `CHANGELOG.md`. The license of the JSON Schema
meta-schemas built into the binary is in
`third_party/json-schema-meta-schemas/LICENSE`.

### 3.2 Verify the downloaded archive

Download `osirisjson_<version>_checksums.txt` from the same release,
into the same directory as the archive.
**Do not install or run a downloaded file if its checksum does not
match.** Checksums detect a changed or corrupted download, they do not
on their own prove who published it.

**Linux**

```bash
VERSION=0.3.0
sha256sum --check --ignore-missing "osirisjson_${VERSION}_checksums.txt"
```

**macOS** (`shasum` is included with macOS)

```bash
VERSION=0.3.0
shasum -a 256 --check --ignore-missing "osirisjson_${VERSION}_checksums.txt"
```

**Windows (PowerShell)** then compare the printed hash with the
matching line of the checksums file

```powershell
$Version = '0.3.0'
(Get-FileHash ".\osirisjson_${Version}_windows_amd64.zip" -Algorithm SHA256).Hash.ToLower()
Select-String "windows_amd64.zip" ".\osirisjson_${Version}_checksums.txt"
```

### 3.3 Linux extract and install

For x86-64:

```bash
tar -xzf "osirisjson_${VERSION}_linux_amd64.tar.gz" osirisjson
sudo install -m 0755 osirisjson /usr/local/bin/osirisjson
osirisjson --version
```

For ARM64, use `linux_arm64` in the archive file name. Without
administrator rights, install into a directory on your `PATH` that you
own instead, such as `~/.local/bin`.

### 3.4 Apple macOS extract and install

For Apple Silicon:

```bash
tar -xzf "osirisjson_${VERSION}_darwin_arm64.tar.gz" osirisjson
sudo install -m 0755 osirisjson /usr/local/bin/osirisjson
osirisjson --version
```

For Intel Macs, use `darwin_amd64` in the archive file name. See
[Apple macOS security prompts](#apple-macos-security-prompts) if macOS
blocks the executable.

### 3.5 Microsoft Windows extract and add to PATH

1. Download and verify the Windows `.zip` archive.
2. Extract it and copy `osirisjson.exe` to
   `%LOCALAPPDATA%\Programs\osirisjson\` (create the directory if
   needed).
3. In **PowerShell**, add that directory to your **user** PATH without
   changing the system PATH:

```powershell
$Bin = Join-Path $env:LOCALAPPDATA 'Programs\osirisjson'
$UserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
$UserEntries = @($UserPath -split ';' | Where-Object { $_ })
if ($UserEntries -notcontains $Bin) {
    [Environment]::SetEnvironmentVariable('Path', (($UserEntries + $Bin) -join ';'), 'User')
}
$env:Path += ";$Bin"  # Make the executable available in this PowerShell session
osirisjson --version
```

Open a new terminal for the permanent PATH change to take effect.

## 4. Install with Go

With **Go 1.25 or later**

```bash
go install go.osirisjson.org/sdk/cmd/osirisjson@v0.3.0
```

The binary is placed in `GOBIN`, or in `$(go env GOPATH)/bin` if
`GOBIN` is not set. Add that directory to your PATH if necessary.
Keep the version pin to reproduce the installation.

## 5. Verify the installation

```bash
osirisjson --version
osirisjson --help
```

The first command prints the installed OSIRIS JSON SDK version, for example
`osirisjson 0.3.0`. The second prints the command usage.

> [!NOTE]
> **OSIRIS JSON SDK version vs. OSIRIS JSON specification version:** the OSIRIS JSON SDK
> version is not the version of the OSIRIS JSON documents it accepts.
> Documents follow the
> [OSIRIS JSON v1.0 specification](https://github.com/osirisjson/osiris/blob/main/specification/v1.0/OSIRIS-JSON-v1.0.md)
> and [schema](https://osirisjson.org/schema/v1.0/osiris.schema.json),
> which this OSIRIS JSON SDK embeds. Every validation result records the engine
> version and the schema it used.

## 6. How to use it

Validate a file, a directory (its `*.json` files, not recursive) or
`-` for standard input. Standard input is also read when no input is
given and it is not a terminal:

```bash
osirisjson validate snapshot.json
osirisjson validate ./exports/
osirisjson validate --profile basic --format json snapshot.json
some-producer | osirisjson validate
```

**Example output**

```text
snapshot.json: invalid, 1 error
  error V-ID-001 Duplicate resource id
    /topology/resources/1/id: duplicate resource id; first used at /topology/resources/0/id
    related /topology/resources/0/id: first occurrence

Rules
  V-ID-001 Duplicate resource id
    Every resource id MUST be unique within the document.
    OSIRIS-1.0.0 chapter 9.3.2, https://osirisjson.org/en/specification#9-validation
```

The command also checks [OSIRIS JSON Producer logs](docs/guidelines/v1.0/OSIRIS-JSON-SDK-CLI.md#10-osiris-json-producer-logs)
with `osirisjson log validate` and [OSIRIS JSON Lexicon sources](docs/guidelines/v1.0/OSIRIS-JSON-SDK-LEXICON.md)
with `osirisjson lexicon check`.

For the complete [flag reference](docs/guidelines/v1.0/OSIRIS-JSON-SDK-CLI.md#4-flags)
and [CI examples](docs/guidelines/v1.0/OSIRIS-JSON-SDK-CLI.md#9-ci-usage),
see the command line guide.

| Flag | Values | Default | Meaning |
|---|---|---|---|
| `--profile` | `basic`, `default`, `strict` | `default` | Validation levels a document must pass, see [Validation levels and profiles](README.md#validation-levels-and-profiles). |
| `--format` | `text`, `json` | `text` | `json` prints one result envelope per input: indented for one input, newline-delimited JSON for several. |
| `--schema-version` | `MAJOR.MINOR.PATCH` | none | Select the schema by this version in place of the document's `$schema` and `version`. |

| Exit status | Meaning |
|---|---|
| `0` | Every input conforms. Warnings and info findings are allowed. |
| `1` | At least one input has an error diagnostic. |
| `2` | An input could not be validated or reached no verdict, or the command line is invalid. |

An empty directory exits with `2`, never with a silent pass.

## 7. Update an existing installation

Use the method you installed with:

| Installation method | Update |
|---|---|
| Go package | `go get go.osirisjson.org/sdk@latest`, then `go mod tidy` |
| Release archive | Download, verify and replace the binary with the newer release |
| `go install` | Run `go install` again with `@latest` or a chosen version |

Read [CHANGELOG.md](CHANGELOG.md) before updating: during initial
development (`v0.x`) a minor release may change results or the
command line. Run `osirisjson --version` again after updating.

## 8. Troubleshooting and security prompts

### Command not found

Check that the directory holding `osirisjson` is on your PATH and
reopen the terminal after changing PATH. For `go install`, check
`go env GOPATH` and `go env GOBIN`. On Linux and macOS use
`command -v osirisjson`, on Windows use `Get-Command osirisjson` in
PowerShell.

### Permission denied or wrong architecture

Make sure the binary is executable (`chmod +x osirisjson`) and that
the archive matches your operating system and CPU architecture. On
managed machines, use an approved user-writable location rather than
changing system-wide permissions.

### Apple macOS security prompts

The release binaries are not notarized yet, so macOS Gatekeeper may
block a binary installed from a `.tar.gz`. Verify its checksum first.
If you trust the release, use the macOS **Open** / **Open Anyway**
workflow for that specific file, or remove the download quarantine
attribute from it:

```bash
xattr -d com.apple.quarantine /usr/local/bin/osirisjson
```

Do not disable Gatekeeper system-wide. `go install` builds the binary
locally and is not affected.

### Microsoft Windows SmartScreen prompts

The release binaries are not signed yet, so Windows may warn about an
unfamiliar application. Verify the checksum first and do not bypass a
warning for an unexpected file. If your security policy permits it
and you trust the verified release, choose **More info -> Run anyway**,
or use the file's **Properties -> Unblock** option. Do not disable
SmartScreen globally.

## 9. Documentation and support

- [README](README.md): Go package example and validation levels
- [Go package reference](https://pkg.go.dev/go.osirisjson.org/sdk/validation)
- [Releases and checksums](https://github.com/osirisjson/osiris-sdk/releases)
- [Issues and support](https://github.com/osirisjson/osiris-sdk/issues)
- [Security policy](SECURITY.md) for reporting vulnerabilities
