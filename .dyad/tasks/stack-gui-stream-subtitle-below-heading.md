---
schema: dyad/task@1
id: 01a265d4-21af-72c1-a838-a14fa219b271
title: "Stack GUI stream subtitle below heading"
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - "gui"
acceptance_criteria:
  - text: "Stream heading renders title with subtitle directly below it (gapped), title never wraps at minimum window width"
    satisfied: true
  - text: "Questions toggle remains top-right of the heading block"
    satisfied: true
  - text: "Tester asserts subtitle sits below-left of heading on one line at 760px; live capture confirms"
    satisfied: true
created_at: "2026-12-11T15:58:50Z"
updated_at: "2026-12-11T16:04:58.157917212Z"
---

# Stack GUI stream subtitle below heading

## Objective

Describe the intended outcome.

## Outcome

Stream header is now a column: heading on its own line, subtitle directly below with a 6px gap, Questions toggle top-right. Multi-word headings cannot wrap beside the subtitle at any width. Guarded by TestStreamHeadingStackedSubtitle at 760px; verified in `.impeccable/review/heading-stacked.png`.
