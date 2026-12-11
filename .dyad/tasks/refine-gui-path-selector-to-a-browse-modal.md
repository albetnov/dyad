---
schema: dyad/task@1
id: 01a265c6-f609-71a3-83ab-8312adf174f8
title: "Refine GUI path selector to a browse modal"
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - "gui"
acceptance_criteria:
  - text: "Header path TextInput is replaced by a Browse button opening the native directory picker modal (mygo.Dialog, Directory mode); manual path typing is gone"
    satisfied: true
  - text: "Picker result routes through the existing openPath reload flow off the main thread; cancel leaves the current workspace untouched"
    satisfied: true
  - text: "Keyboard equivalent: Cmd/Ctrl+O opens the picker; error-view copy names the Browse action"
    satisfied: true
  - text: "Tests cover browse-accept (factory receives chosen path) and browse-cancel (no change); go test ./... and mygo vet pass; live capture shows the native modal"
    satisfied: true
created_at: "2026-12-11T15:44:27Z"
updated_at: "2026-12-11T15:50:26.633157467Z"
---

# Refine GUI path selector to a browse modal

Follow-up refinement of the shipped dyad-gui: replace the header repository-path text field with a Browse… button that opens the native directory-picker modal. The picker blocks on its own goroutine (mygo.Dialog.Open) and posts the result back to the main thread, then the existing openPath flow reloads the workspace.

## Outcome

Header TextInput replaced by the workspace path label + amber Browse… button (Cmd/Ctrl+O). Browse runs mygo.Dialog.Open in Directory mode on a goroutine and posts the result into openPath; cancel is a no-op. Verified by gui_test.go browse accept/cancel flows (race-clean) and live captures `.impeccable/review/browse-header.png` + `browse-modal.png` (native KDE picker, prefilled at the current workspace).
