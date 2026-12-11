---
schema: dyad/task@1
id: 01a265cd-e6b7-781c-830d-bbe020a4c3c6
title: "Fix GUI stream heading wrapping multi-word titles"
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - "gui"
acceptance_criteria:
  - text: "Stream view heading (e.g. In flight, All tasks) renders on one line at 1220px and at minimum window width; subtitle no longer squeezes it"
    satisfied: true
  - text: "Heading row layout: fixed-width title, subtitle grows, no spacer squeeze"
    satisfied: true
  - text: "Tester asserts the In flight heading rect is single-line height; live capture confirms"
    satisfied: true
created_at: "2026-12-11T15:52:02Z"
updated_at: "2026-12-11T15:57:52.61685711Z"
---

# Fix GUI stream heading wrapping multi-word titles

## Objective

Describe the intended outcome.

## Outcome

Stream heading row now gives the title a fixed 200px column and lets the subtitle grow into the remaining space (spacer squeeze removed), so multi-word headings ("In flight", "All tasks") stay on one line at any window width. Guarded by TestStreamHeadingStaysOneLine (subtitle rect at 760px minimum width) and verified live in `.impeccable/review/heading-inflight.png`.
