---
schema: dyad/task@1
id: 01a26e56-edc3-7470-a34a-77a87241a9d4
title: "Batch git ignore checks in workspace validation (one check-ignore per read)"
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - "internal/app/**"
  - "internal/workspace/**"
acceptance_criteria:
  - text: "Document tracking and artifact validation resolve Git ignore verdicts through one batched git check-ignore invocation per workspace read (memoized per path), with per-path fallback for adapters without batch support and unchanged diagnostics/exit codes on batch failure."
    satisfied: true
  - text: "Repeated artifact regular-file and sha256 verifications within one validation pass are computed once per unique artifact path."
    satisfied: true
  - text: "Measured on the 414-document haven_hub workspace: dyad validate wall time drops from ~380ms to ~50ms (sys ~158ms to ~15ms) with identical valid output."
    satisfied: true
  - text: "Real-git batch test covers ignored/non-ignored/space-containing paths and empty batches; gofmt, go vet ./..., and go test ./... pass."
    satisfied: true
created_at: "2026-12-13T07:38:40Z"
updated_at: "2026-12-13T07:38:50.050912399Z"
---

# Batch git ignore checks in workspace validation

Provenance: maintainer timing report for a 414-document workspace
(`dyad validate`: 380ms wall, 267ms user, 158ms sys), reproduced locally
at 387ms before the fix.

## Diagnosis

`validateDocumentTracking` spawned one `git check-ignore` subprocess per
document, and artifact validation/indexing spawned one per artifact
reference. At a few hundred documents those spawns dominated validation
wall time and inflated sys time — independent of the full-scan design
itself (read/hash/parse of easy files is roughly 0.1ms/file).

## Change

- `app.GitCLI.Ignored`: one `git check-ignore --no-index -z --stdin`
  invocation for a whole path batch (NUL-terminated stdin; this git
  version rejects `-z` without `--stdin`, which silently fell back to
  per-path calls until caught by measurement).
- `workspace.ignoreChecker`: per-read memoization plus batch prefetch,
  shared by document tracking and artifact validation/indexing, with
  per-path fallback for adapters without batch support.
- Memoized repeated artifact regular-file and sha256 verifications
  within a validation pass.

## Evidence (2026-12-13)

- haven_hub (414 documents, warm cache): validate 387ms -> ~50ms wall;
  sys 158ms -> ~15ms; output unchanged (`valid (414 documents)`).
- This repository: ~28ms -> ~15ms.
- Real-git batch test in `internal/app/git_test.go`; `go vet ./...` and
  `go test ./...` pass.

No behavior change: same diagnostics, same exit codes. A persistent
parse/validation cache was deliberately not introduced; the remaining
cost is the inherent full read/hash/parse scan.
