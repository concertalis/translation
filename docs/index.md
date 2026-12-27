# Translation

Message catalogs, locales, pluralization, fallback chains and interpolation.

Translation is a Go library for Concertalis applications. It turns a message key
and named arguments into text in the user's language, with strict JSON catalogs,
CLDR 49 plurals and ordinals, fallback from one language to another and a
choice of request language from explicit preferences and `Accept-Language`.

> **Status:** implemented. The public contract is accepted in
> [ADR 0001](adr/0001-public-contract.md). Start with the [guide](guide.md) for
> the smallest useful program and the API decisions.

Translation is a Go library, not a command-line application. It works without
the framework distribution, an LLM, MCP, a network connection or telemetry.

## Place in the ecosystem

| | |
|---|---|
| Layer | web |
| Umbrella milestone | M4 |
| Ecosystem dependencies | `contracts` (allowed; not used) |
| Optional adapters | none |
| Used by | none |

Requires Go 1.27 or later. The root module imports only the standard library.

## Development

Use Drun as the project entrypoint:

```bash
xdrun --list
xdrun ci
```

The CI task checks formatting, static analysis, linting, tests, builds, security,
vulnerabilities, and this documentation site. The CLDR tables are regenerated
with `go run ./internal/cldrgen`.
