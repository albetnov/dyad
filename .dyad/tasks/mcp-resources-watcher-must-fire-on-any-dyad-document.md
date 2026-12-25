---
schema: dyad/task@1
id: 01a2ad07-6e46-721e-bdf4-8e01914af2ad
title: "MCP resources: watcher must fire on any .dyad document change, not just projection changes"
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - "internal/mcp/**"
acceptance_criteria:
  - text: "Live/in-memory subscribe to dyad://questions/open followed by a body-only append to a question file produces notifications/resources/updated within the poll interval (regression test mirrors the failing probe; previously zero notifications)"
    satisfied: true
  - text: "Status flips, frontmatter edits, and new-file creation under a subscribed source set still notify exactly once per settled change; unchanged files never notify (no spurious fires)"
    satisfied: true
  - text: "A failed/errored poll never overwrites the digest baseline: a transient read error followed by a real edit still notifies, and error-then-no-change does not spuriously notify"
    satisfied: true
  - text: "Polling performs no CLI subprocess per cycle (raw file-byte digests only) and does not hold the store lock across I/O; go test -race ./internal/mcp/ and dyad validate pass"
    satisfied: true
created_at: "2026-12-25T11:47:55Z"
updated_at: "2026-12-25T11:49:56.728429288Z"
---

# Objective

Fix the load-bearing gap found after audit delivery: resources/subscribe accepts but notifications/resources/updated never fires for .dyad/questions/open body edits (append left the open-questions projection byte-identical, so the content-hash baseline never moved). Status flips and field edits did notify, but the watcher must fire on ANY document change under its source set.

## Confirmed evidence (live stdio probe, 2026-12-25)

- Subscribe to dyad://questions/open succeeds; append to a question file body -> ZERO notifications in 8s (twice, both probes).
- Frontmatter question/context edits and status flips -> notifications fire; new file creation -> fires.
- Root cause 1 (semantic): resourceDigest hashes the SERVED content. For workspace/ready/questions that content is a CLI JSON projection (parsed fields only); body bytes never enter it, so body-only edits are invisible forever. Task resources hash raw file bytes and work (proven by TestResourcesAndSubscribe).
- Root cause 2 (baseline corruption): readResourceBytes errors return digest "" and changedURIs unconditionally stores digests[uri]=digest — a transient CLI failure overwrites the baseline with "", so the next good read either spuriously fires or (change lands during failed poll) silently absorbs the change. Also s.mu is held across subprocess I/O in changedURIs, stalling subscribeHandler.

## Scope

- Compute watcher digests from raw .dyad/** file bytes (sorted path + per-file SHA-256), restricted per URI to its source set: questions -> .dyad/questions/**; ready -> .dyad/tasks/** (+ questions for blocked-by context is out of scope: tasks only); workspace -> all .dyad/**/*.md + manifest.yaml; tasks/{id} -> that file (existing behaviour preserved).
- Notification fires iff the file-bytes digest of a subscribed URI's source set changed since the last successful poll. Errors never advance the baseline. Lock released during I/O; compare-and-store under lock.
- Regression tests: stdio/in-memory subscribe to dyad://questions/open, append body-only text, expect notification within timeout (the exact failing probe). Keep task-resource test.

## Progress / evidence (2026-12-25)

Root causes confirmed by live stdio probe before fix: (1) watcher digested the SERVED CLI projection — body bytes never enter `question list` JSON, so appends were permanently invisible (status/field edits and new files did fire); (2) error reads stored "" as baseline (changedURIs unconditional store), able to absorb real changes or fabricate spurious ones; (3) store lock held across subprocess I/O.

Fix in internal/mcp/resources.go: sourceDigest hashes raw file bytes (sorted root-relative path + per-file SHA-256) per URI source set (questions -> .dyad/questions/**, ready -> .dyad/tasks/**, workspace -> .dyad/**/*.md + manifest.yaml, tasks/{id} -> its file). No CLI subprocess in the poll loop; digests computed outside the lock; failed reads never advance the baseline.

Verified:
- New TestQuestionsResourceNotifiesOnBodyAppend mirrors the failing probe (subscribe dyad://questions/open, append body-only line, expect notification) — PASS.
- Live stdio probe on fresh workspace: append -> notification; status flip -> notification (2 total, previously append produced 0 in 8s).
- Existing TestResourcesAndSubscribe still PASS; go vet clean.
