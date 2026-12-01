---
version: 1
slug: "src-routes-index-tsx"
primary_target: "src/routes/index.tsx"
related_targets: []
---

# Dyad web workspace

Mode: Operate. A developer on a phone or desktop uses the local network browser to triage and update ledger work across registered projects. This scaffold is a front-end only slice; records shown before API wiring are illustrative and must be labeled.

## Direction contract

THESIS: One cross-project active queue gives the human a clear next action without hiding the task's accepted decisions, open questions, or claim metadata.

OWN-WORLD: Extend the Docket Desk into a familiar web app: charcoal navigation, a light paper-like work surface, amber focus, teal active state, coral blockers, DM Sans interface text, Sora headings, and IBM Plex Mono IDs. Load the font roles from the Google Fonts CSS API with `display=swap`. Standard browser controls carry navigation and editing; visual style never substitutes for state labels.

STORY: The developer scans actionable work, filters by status or project, opens a task's case file, and reaches its criteria, decisions, questions, and claim metadata. On a phone the record fills the work area with clear back navigation; on desktop the queue and case file stay side by side.

FIRST VIEWPORT: A compact project switcher and task heading sit above status filters and a readable, scrollable active queue. Each row names project, task ID, title, status, and next context. Selecting a row opens the case file; desktop retains the queue beside it. Signature interaction: filters and selection update the queue and case file immediately. Motion is a brief 180 ms ease-out on panel changes and action feedback, with reduced-motion support.

FORM: Active queue first, the structure that best serves the requested mobile task triage; seed: 491d480f43a4e20c.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance

## Scope and constraints

The web server will expose all registered projects over the local network, gate browser access with a per-run code, and allow full read/write through existing feature services. This scaffold does not implement the server, API, authentication, or persistence. Keep the UI and its Vite output in `internal/web/ui` so a later `dyad_web` Go build tag can embed the assets; ordinary builds remain lean. Use Solid 2, TypeScript, Vite, Solid Router, and the requested Solid devtools. Include loading, empty, error, and illustrative states; claims remain self-reported.
