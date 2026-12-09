# Install and use new Dyad

The new Dyad command is `dyad`. The `classic` branch preserves the Classic
implementation and history; Classic's XDG database and attachments remain
outside the repository and are not changed by installing or using new Dyad.

The first public build is `v1.0.0-preview.1`. It is an experimental prerelease;
breaking changes may occur before stable `v1.0.0`. Install the exact preview
tag rather than relying on a moving `latest` selector.

## Install

### With Go

Use Go 1.27.3 or newer. Once the repository is public, install the exact
prerelease version. `go install` replaces an existing executable named
`dyad`; preserve a Classic copy first or use the source installer below.

```sh
go install github.com/albetnov/dyad/cmd/dyad@v1.0.0-preview.1
```

For a source checkout, use the guarded installer:

```sh
scripts/install_local.sh --replace-existing
```

The installer refuses to replace an existing `dyad` by default. With
`--replace-existing`, it saves the previous executable as
`~/.local/bin/dyad.classic-backup`. To keep both available, rename or copy the
Classic executable to a distinct name before replacing it.

Alternatively, run `go install ./cmd/dyad` from the source checkout. Go writes
to `GOBIN`, or to `GOPATH/bin` when `GOBIN` is unset, and does not preserve an
existing executable. Check which `dyad` your `PATH` resolves after installation.

### From a release archive

Download the `dyad` archive for your operating system and processor
from the [GitHub releases](https://github.com/albetnov/dyad/releases) page.
The preview archives use these names:

| Operating system | Processor | Archive |
| --- | --- | --- |
| Linux | amd64 | `dyad_<version>_linux_amd64.tar.gz` |
| Linux | arm64 | `dyad_<version>_linux_arm64.tar.gz` |
| macOS | amd64 | `dyad_<version>_darwin_amd64.tar.gz` |
| macOS | arm64 | `dyad_<version>_darwin_arm64.tar.gz` |
| Windows | amd64 | `dyad_<version>_windows_amd64.zip` |
| Windows | arm64 | `dyad_<version>_windows_arm64.zip` |

Replace `<version>` with `1.0.0-preview.1`. Verify the archive with the
release's `checksums.txt` before extracting it:

```sh
archive="dyad_1.0.0-preview.1_linux_amd64.tar.gz"
grep -F "  $archive" checksums.txt | sha256sum -c -
```

On macOS, use `shasum -a 256 -c -` in place of `sha256sum -c -`. On Windows,
compare the archive's SHA-256 from `Get-FileHash -Algorithm SHA256` with its
entry in `checksums.txt`. Before replacing a Classic executable named `dyad`,
save it separately; the archive does not manage backups.

The public release also carries GitHub build provenance. After publication,
verify it with GitHub CLI:

```sh
gh release verify v1.0.0-preview.1 --repo albetnov/dyad
```

## First workspace

From a Git repository, create or validate its workspace:

```sh
dyad init
dyad validate
dyad ready
```

`init` creates the `.dyad/` project profile and context files without replacing
existing content. Review and commit those files when they are appropriate to
share with the repository. The task and decision files in `.dyad/` are the
portable source of project knowledge. Search indexes and local coordination
state stay in the platform's user cache and state directories.

Bootstrap local coordination interactively with:

```sh
dyad coord init
```

In non-interactive scripts, pass `--confirm-no-prior-workers` only after
confirming that no previous worker remains. A task's expired lease is not
released automatically; review and recover it explicitly.

For a fresh-agent handoff, read the repository's `AGENTS.md` and root
`.dyad/CONTEXT.md`, then resolve the assigned task:

```sh
dyad context resolve TASK_UUID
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

## New Dyad and Classic state

| Data | Location and authority |
| --- | --- |
| New Dyad tasks, decisions, questions, and releases | Version-controlled `.dyad/` Markdown; authoritative |
| New Dyad search index | Platform user cache; disposable and rebuildable |
| New Dyad leases and operation journal | Platform user state; local to one clone and its linked worktrees |
| Classic records and attachments | Existing XDG `dyad` configuration directory; unchanged |

Removing the `dyad` executable does not remove `.dyad/` documents or
Classic state. Removing local cache or coordination state does not
remove repository documents, but loss of coordinator evidence requires
explicit recovery confirmation before new claims can be made.

## Update, rollback, and uninstall

To update with Go, use the exact tag you want to run. Replace the example tag
with the next published prerelease tag when updating:

```sh
go install github.com/albetnov/dyad/cmd/dyad@v1.0.0-preview.1
dyad version
```

To update from an archive, verify its checksum and keep a copy of the current
binary before replacing `dyad`. To roll back to Classic, restore
`dyad.classic-backup`; to roll back to an earlier new-Dyad build, restore that
version's saved executable or install its exact tag. `dyad version` prints the
installed version and build identity.

To uninstall new Dyad, remove only the `dyad` executable from its install
directory. Restore `dyad.classic-backup` separately if you want to use the
Classic executable again. Neither operation removes `.dyad/` documents or
Classic XDG data.

## Classic migration

Migration is opt-in and defaults to a write-free report. Read the
[Classic migration guide](migration-guide.md) before using `--apply`.
