# Install and use the Dyad preview

The new Dyad preview is installed as `dyad-preview`. Dyad Classic remains the
separate `dyad` command. The preview does not replace Classic's executable,
configuration, SQLite database, or attachment directory.

The first public build is `v1.0.0-preview.1`. It is an experimental prerelease;
breaking changes may occur before stable `v1.0.0`. Install the exact preview
tag rather than relying on a moving `latest` selector.

## Install

### With Go

Use Go 1.27.3 or newer. Once the repository is public, install the exact
prerelease version:

```sh
go install github.com/albetnov/dyad/cmd/dyad-preview@v1.0.0-preview.1
```

For a source checkout, install the current checked-out version with:

```sh
go install ./cmd/dyad-preview
```

Go installs the executable into `$(go env GOBIN)` or `$(go env GOPATH)/bin`.
Add that directory to `PATH`. The command name is `dyad-preview`, so this
install leaves a Classic `dyad` binary untouched.

### From a release archive

Download the `dyad-preview` archive for your operating system and processor
from the [GitHub releases](https://github.com/albetnov/dyad/releases) page.
The preview archives use these names:

| Operating system | Processor | Archive |
| --- | --- | --- |
| Linux | amd64 | `dyad-preview_<version>_linux_amd64.tar.gz` |
| Linux | arm64 | `dyad-preview_<version>_linux_arm64.tar.gz` |
| macOS | amd64 | `dyad-preview_<version>_darwin_amd64.tar.gz` |
| macOS | arm64 | `dyad-preview_<version>_darwin_arm64.tar.gz` |
| Windows | amd64 | `dyad-preview_<version>_windows_amd64.zip` |
| Windows | arm64 | `dyad-preview_<version>_windows_arm64.zip` |

Replace `<version>` with `1.0.0-preview.1`. Verify the archive with the
release's `checksums.txt` before extracting it:

```sh
archive="dyad-preview_1.0.0-preview.1_linux_amd64.tar.gz"
grep -F "  $archive" checksums.txt | sha256sum -c -
```

On macOS, use `shasum -a 256 -c -` in place of `sha256sum -c -`. On Windows,
compare the archive's SHA-256 from `Get-FileHash -Algorithm SHA256` with its
entry in `checksums.txt`. Install only the `dyad-preview` executable into a
directory on `PATH`; do not rename it to `dyad`.

The public release also carries GitHub build provenance. After publication,
verify it with GitHub CLI:

```sh
gh release verify v1.0.0-preview.1 --repo albetnov/dyad
```

## First workspace

From a Git repository, create or validate its workspace:

```sh
dyad-preview init
dyad-preview validate
dyad-preview ready
```

`init` creates the `.dyad/` project profile and context files without replacing
existing content. Review and commit those files when they are appropriate to
share with the repository. The task and decision files in `.dyad/` are the
portable source of project knowledge. Search indexes and local coordination
state stay in the platform's user cache and state directories.

Bootstrap local coordination interactively with:

```sh
dyad-preview coord init
```

In non-interactive scripts, pass `--confirm-no-prior-workers` only after
confirming that no previous worker remains. A task's expired lease is not
released automatically; review and recover it explicitly.

For a fresh-agent handoff, read the repository's `AGENTS.md` and root
`.dyad/CONTEXT.md`, then resolve the assigned task:

```sh
dyad-preview context resolve TASK_UUID
```

The command returns file references and provenance. Read the referenced files
progressively; it does not concatenate task bodies or inject the whole project
history.

## Validate pull request merge candidates

Repositories that track `.dyad/` documents should require a candidate-tree
validation check. The reusable workflow checks out the pull request merge
candidate and runs the selected published preview validator without write
permissions:

```yaml
name: CI
on:
  pull_request:
  push:
    branches: [main]
permissions:
  contents: read
jobs:
  dyad-workspace:
    uses: albetnov/dyad/.github/workflows/validate-workspace.yml@v1.0.0-preview.1
    permissions:
      contents: read
```

Require the `Validate candidate workspace` check in repository branch
protection. Two independent pull requests that add different valid task files
can then merge; if the combined workspace has duplicate IDs, invalid schemas,
broken references, or dependency cycles, the candidate fails with diagnostics.
The check cannot detect duplicate work across independent clones; the configured
issue or pull request tracker remains the cross-clone assignment authority.

## Classic and preview state

| Data | Location and authority |
| --- | --- |
| New Dyad tasks, decisions, questions, and releases | Version-controlled `.dyad/` Markdown; authoritative |
| New Dyad search index | Platform user cache under `dyad/new/index/`; disposable and rebuildable |
| New Dyad leases and operation journal | Platform user state under `dyad/new/`; local to one clone and its linked worktrees |
| Classic records and attachments | Existing XDG `dyad` configuration directory; unchanged and separate |

Removing the `dyad-preview` executable does not remove `.dyad/` documents or
Classic state. Removing local preview cache or coordination state does not
remove repository documents, but loss of coordinator evidence requires
explicit recovery confirmation before new claims can be made.

## Update, rollback, and uninstall

To install or update with Go, use the exact tag you want to run. Replace the
example tag with the next published preview tag when updating:

```sh
go install github.com/albetnov/dyad/cmd/dyad-preview@v1.0.0-preview.1
dyad-preview version
```

To update from an archive, verify the new checksum, keep a copy of the current
binary, then replace only `dyad-preview`. To roll back, restore that copy or
install the earlier exact tag. `dyad-preview version` prints the installed
version and build identity.

To uninstall the preview, remove only the `dyad-preview` executable from the
Go bin directory or the directory where the archive binary was installed.
Classic remains available as `dyad`; its own `dyad --uninstall` command is a
separate Classic operation.

## Classic migration

Migration is opt-in and defaults to a write-free report. Read the
[Classic migration guide](migration-guide.md) before using `--apply`.
