# Dyad Web UI

Solid 2 front-end scaffold for Dyad's future opt-in web interface. It uses TypeScript, Vite, Solid Router, and the Solid development toolbar. The records shown in the UI are illustrative; this app is not connected to a Dyad ledger yet.

## Development

```sh
bun install
bun dev
```

Build the static client with `bun run build`. Preview loading, empty, and error states with `?preview=loading`, `?preview=empty`, and `?preview=error`.

The web server and API integration are separate work. The regular Dyad binary stays lean; a later web-enabled build will include these assets behind the `dyad_web` build tag.
