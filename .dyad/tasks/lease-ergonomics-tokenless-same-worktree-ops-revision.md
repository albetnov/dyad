---
schema: dyad/task@1
id: 01a265dc-7ba4-7d2c-94fc-b2131110c008
title: "Lease ergonomics: tokenless same-worktree ops, revision rebind, self-reclaim"
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - "internal/coordination"
  - "internal/cli"
  - "internal/app"
  - "internal/tui"
  - "internal/mcp"
  - "gui"
  - "skills"
acceptance_criteria:
  - text: "P0: Transition/Heartbeat accept an explicit accept-revision option that rebinds a digest-mismatched lease (journaled); flipping acceptance criteria no longer dead-ends completion"
    satisfied: true
  - text: "P1: CLI heartbeat/release/complete/transition/accept-revision work without --lease when the stored lease belongs to the caller's worktree; explicit --lease still works"
    satisfied: true
  - text: "P1: per-worktree session ID persists in state and is the default for claim/transfer/TUI/GUI sessions"
    satisfied: true
  - text: "P1: recover succeeds immediately for the lease's own worktree (self-reclaim), still requiring acknowledgement; foreign takeover still needs expiry or transfer+token"
    satisfied: true
  - text: "P2: DefaultLeaseTTL raised from 5m; GUI and TUI sessions auto-heartbeat their own-session leases"
    satisfied: true
  - text: "P2/P3: digest-conflict failures name both digests and the remedy (accept-revision / --accept-revision); skills and docs describe the new workflow"
    satisfied: true
  - text: "go vet ./..., go test ./..., race tests for coordination/cli/gui pass"
    satisfied: true
created_at: "2026-12-11T16:07:58Z"
updated_at: "2026-12-11T16:11:42.189978763Z"
---

# Lease ergonomics: tokenless same-worktree ops, revision rebind, self-reclaim

Agent lease ergonomics pass, from the GUI workarounds experienced while shipping dyad-gui. Keep the safety core (digest pinning vs foreign edits, expiry+acknowledgement for takeover, journal atomicity); fix identity plumbing around it.

## Outcome

P0: Heartbeat/Release/Transition accept WithAcceptRevision (CLI --accept-revision), journal-rebinding digest-mismatched leases; criteria-flip completion works in one step (TestTransitionAcceptRevisionRebindsAfterCriteriaFlip, TestHeartbeatAcceptRevisionRebinds). P1: CLI lifecycle commands resolve the stored lease in the owning worktree when --lease is omitted (TestTokenlessSameWorktreeLeaseFlow), per-worktree session persists (WorktreeSessionID, asserted against claim output), Recover gains same-worktree self-reclaim (TestRecoverSameWorktreeReclaimsLiveLease). P2: DefaultLeaseTTL 5m -> 30m; app.Backend.HeartbeatSessionLeases drives GUI (minute ticker) and TUI (tick cmd) auto-heartbeat; MCP complete_task lease_id optional + accept_revision. P3: digest-conflict errors name digests+remedy, skill/AGENTS/docs updated. This completion itself dogfoods the flow: criteria flipped after claim, completed tokenless with --accept-revision.
