# New Dyad release readiness

This checklist maps the release scenarios in [new-dyad.md](new-dyad.md#17-release-acceptance-criteria) to implementation evidence. The runtime cutover changes the executable and package paths, so the required verification must be rerun against this cutover before publishing `v1.0.0-preview.1`.

| Acceptance scenario | Evidence | Status / remaining work |
| --- | --- | --- |
| Repository portability | `internal/cli/root_test.go:TestCleanCloneValidatesWithoutOriginalLocalState`; `internal/workspace/workspace_test.go:TestDocumentIdentitySurvivesRename` | Automated clean-clone and stable-identity coverage; post-cutover gofmt, vet, unit, and race suites pass. |
| Database reconstruction | `internal/cli/root_test.go:TestSearchRebuildsMissingAndCorruptIndex`; `internal/index/sqlite/index_test.go:TestOpenRecreatesCorruptDerivedIndex` | Automated disposable-index recovery and coordinator loss/recovery coverage; the full race suite passes. |
| Native agent interaction | `docs/preview-guide.md`; `internal/cli/root.go`; `internal/cli/coordination.go` | dyad --help and dyad version work; the temporary-home installer passed no-clobber, backup, backup-collision, and restore checks. Exact tagged module install awaits publication. |
| Fresh-agent walk | `docs/AGENTS.md`; `dyad context resolve`; `internal/cli/root_test.go:TestContextResolveCommandReturnsAProgressiveReadingPlan` | A clean temporary Git clone was initialized, validated, coordinated, and listed as ready; two fresh CLI processes resolved the same task to the same progressive reading plan. An independent model-based agent walkthrough remains a pre-stable check. |
| Planner/executor handover | Root `.dyad/CONTEXT.md` contract in `docs/preview-guide.md`; task documents preserve handoff state | The task and context plan survived separate CLI processes in the clean-clone walkthrough. A planner/executor walkthrough with independent agents remains a pre-stable check. |
| Concurrent coordination | `internal/coordination/sqlite/store_test.go:TestSeparateProcessesReserveOnePendingOperationPerTask`; `internal/cli/coordination_test.go:TestLinkedWorktreeProcessesShareOneTaskClaim` | Separate-process reservation and linked-worktree sharing pass in the race suite. |
| Multi-clone PR collaboration | `internal/cli/coordination_test.go:TestFiveClonesHaveIndependentDomainsAndLinkedWorktreesShareClaims`; `internal/coordination/sqlite/local_test.go:TestCopiedGitIdentityGetsIndependentCoordinator` | The five-clone fixture verifies independent coordinator IDs and shared linked-worktree claims. Actual tracker integration is outside Dyad; confirm the configured tracker records canonical task IDs in the adopting organization. |
| Candidate-merge validation | `.github/workflows/validate-workspace.yml`; `.github/workflows/ci.yml`; `internal/cli/root_test.go:TestPullRequestCandidateMergeValidatesCombinedWorkspace` | The independent-PR merge and duplicate-ID test passes. actionlint is not installed in this environment; check the workflow with actionlint before release. |
| External editing | `internal/index/sqlite/index_test.go:TestSearchSynchronizesExternalEditsRenamesAndDeletes`; `internal/cli/root_test.go:TestSearchDropsStaleHitsForInvalidExternalEdits` | External file changes, rename/delete reconciliation, and invalid edits have automated coverage and pass. |
| Human usability | `internal/tui/model_test.go:TestTerminalSizeGoldensAndNoColor`; `internal/cli/tui_test.go:TestTUISingleAgentWorkflow` | Terminal goldens and a single-agent flow pass; docs build and formatting pass. Exercise interactive use on macOS and Windows before stable v1.0.0. |
| Migration safety | `internal/classicmigration/plan_test.go`; [`migration-guide.md`](migration-guide.md); TSK-208 | Dry run, source preservation, interrupted apply, and matching retry are covered. The live dogfood apply remains intentionally unrun. |
| Release integrity | `.github/workflows/release.yml`, `.github/workflows/verify.yml`, `.goreleaser.yaml`, `scripts/release.sh`, [`preview-guide.md`](preview-guide.md) | The post-cutover GoReleaser snapshot must contain six dyad archives with verified checksums. GoReleaser is not installed in this environment; run goreleaser check and a local snapshot before release. Pinned actions, least privilege, tag ancestry, and provenance are configured. |
| Install and rollback | [`preview-guide.md`](preview-guide.md), `scripts/install_local.sh` | The installer refuses to replace an existing dyad by default. With --replace-existing it preserves the previous executable as dyad.classic-backup; temporary-home no-clobber, backup, backup collision, and restore checks pass. |

The initial public distribution is authorized for GitHub releases and the Go
module, with no Homebrew tap (DEC-121). The prepared first build is the
prerelease `v1.0.0-preview.1`; stable `v1.0.0` remains reserved (DEC-123). Protocol v1
schema evolution is independent of CLI semver (DEC-124). Repository
visibility and external publication are still release actions, not CI checks.

## Preparing a new-Dyad release

Before running `scripts/release.sh`, add a `planned` release document under
`.dyad/releases/` using the [release schema](protocol/v1.md#release--dyadreleasesmd).
Set `version_tag` to the intended tag and leave `git_commit` empty; `git_tag`
may be empty or match the version. Validate the workspace and commit the plan
so the release tag includes it. The script requires a clean working tree, a
valid workspace, exactly one matching planned release, and a tracked release
document before it creates and pushes a tag.

After the publishing workflow succeeds, review the release and its open
questions, then update the document to `status: cut`, set `cut_at` and record
the tag and commit. Validate and commit that follow-up change. New Dyad does
not yet provide a guarded release-cut command, so this update is manual.

## Classic release CI

The existing v0.2.0–v0.5.0 tags retain their historical CI results. In this checkout, the `classic` branch is local-only. Its tagged release workflow and `scripts/release.sh` require tag commits to be on `main`; a future Classic-only commit will not publish through that guard. A new Classic release from the `classic` line needs a separate ancestry check and release flow on that line before pushing a version tag. This cutover created or pushed no tags and changed no remote state.
