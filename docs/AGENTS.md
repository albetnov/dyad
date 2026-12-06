## Development

When starting the dev server, use background mode:

```
astro dev --background
```

Manage the background server with `astro dev stop`, `astro dev status`, and `astro dev logs`.

## Documentation

For the product rewrite on `main`, use [../AGENTS.md](../AGENTS.md) as the
engineering contract, [new-dyad.md](new-dyad.md) as the target product
specification, and [architecture-new-dyad.md](architecture-new-dyad.md) as its
architecture. `specification.md` and `architecture.md` retain the Classic
reference contract preserved on the `classic` branch. Keep the Phase 1 boundary
and the explicit filesystem authority model visible in documentation changes.

Full documentation: https://docs.astro.build

Consult these guides before working on related tasks:

- [Adding pages, dynamic routes, or middleware](https://docs.astro.build/en/guides/routing/)
- [Working with Astro components](https://docs.astro.build/en/basics/astro-components/)
- [Using React, Vue, Svelte, or other framework components](https://docs.astro.build/en/guides/framework-components/)
- [Adding or managing content](https://docs.astro.build/en/guides/content-collections/)
- [Adding styles or using Tailwind](https://docs.astro.build/en/guides/styling/)
- [Supporting multiple languages](https://docs.astro.build/en/guides/internationalization/)
