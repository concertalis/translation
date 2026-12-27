# Translation

Message catalogs, locales, pluralization, fallback chains and interpolation.

> **Status:** implemented. The public contract is recorded in
> [ADR 0001](docs/adr/0001-public-contract.md). Read the
> [guide](docs/guide.md) for the smallest useful program and the decisions
> behind the API.

Translation turns a message key and named arguments into text in the user's
language. Catalogs are strict JSON, messages are a small selector language,
plural and ordinal rules come from Unicode CLDR 49, and a request can choose its
language from explicit preferences, cookies, profiles or `Accept-Language`
without importing `net/http`.

Translation is a Go library, not a command-line application. It works without
the framework distribution, an LLM, MCP, a network connection or telemetry.

## Install

```text
go get github.com/concertalis/translation
```

Go 1.27 or later is required. The root module imports only the standard
library and has no module dependencies.

## Quick start

Put `catalogs/en.json` and `catalogs/pt.json` next to the program, then load them
once and translate:

```go
package main

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/concertalis/translation"
)

//go:embed catalogs/*.json
var catalogs embed.FS

func main() {
	sub, err := fs.Sub(catalogs, "catalogs")
	if err != nil {
		panic(err)
	}
	tr, err := translation.Load(sub, translation.Config{Default: "en"})
	if err != nil {
		panic(err)
	}
	fmt.Println(tr.Translate("pt-BR", "app.greeting", translation.Args{
		"name": translation.Text("Ana"),
	}))
}
```

```json
{
  "schema": "concertalis.translation/v1",
  "language": "en",
  "messages": {
    "app.greeting": "Hello, {name}!"
  }
}
```

The smallest complete program with both catalogs is at the top of the
[guide](docs/guide.md). The library loads catalogs from any `fs.FS`, parses
every message at startup, and serves immutable snapshots safely from any number
of goroutines.

## Examples

The package has runnable examples for loading and translating, plurals,
choosing the language, `Lookup` and `Check` in a test. The `example/` directory
is a separate module with the complete sign-up application from
[ADR 0001](docs/adr/0001-public-contract.md): published `forms` and `validator`
modules, per-language forms, translated labels and validation messages, tests
that send real HTTP requests, and a Libretto v0.2.0 structured view-model sample
that renders the punctuation without extra whitespace.

## Generated CLDR data

Plural and ordinal rules and the likely-script language table are generated from
pinned CLDR 49 files by a command in the repository:

```sh
go run ./internal/cldrgen
```

The source files and their SHA-256 digests are recorded in
[`third_party/unicode/NOTICE`](third_party/unicode/NOTICE); the Unicode License
V3 is in [`third_party/unicode/LICENSE`](third_party/unicode/LICENSE).

## Place in the ecosystem

| | |
|---|---|
| Layer | web |
| Umbrella milestone | M4 |
| Ecosystem dependencies | `contracts` (allowed; not used) |
| Optional adapters | none |
| Used by | none |

Every Concertalis component works without the framework distribution, an LLM,
MCP, a network connection or telemetry.

## Verify

Run the local gate:

```bash
xdrun ci
```

## License

BSD-3-Clause. See [LICENSE](LICENSE).

---

Part of the Concertalis ecosystem. A Phillarmonic Software project.
