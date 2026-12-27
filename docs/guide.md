# Guide

Translation turns a message key and named arguments into plain text in a chosen
language. The full contract and rationale are in
[ADR 0001](adr/0001-public-contract.md). This page starts with the smallest
useful program and walks through the parts an application touches.

## Smallest useful program

Write two catalogs in a `catalogs/` directory:

```json
{
  "schema": "concertalis.translation/v1",
  "language": "en",
  "messages": {
    "app.greeting": "Hello, {name}!",
    "app.inbox": "{count, plural, =0 {No messages} one {# message} other {# messages}}"
  }
}
```

```json
{
  "schema": "concertalis.translation/v1",
  "language": "pt",
  "messages": {
    "app.greeting": "Olá, {name}!",
    "app.inbox": "{count, plural, =0 {Nenhuma mensagem} one {# mensagem} many {# mensagens} other {# mensagens}}"
  }
}
```

Embed them and translate:

```go
package main

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/concertalis/translation"
)

//go:embed catalogs/*.json
var embedded embed.FS

func main() {
	sub, err := fs.Sub(embedded, "catalogs")
	if err != nil {
		panic(err)
	}
	tr, err := translation.Load(sub, translation.Config{Default: "en"})
	if err != nil {
		panic(err)
	}

	lang := tr.Negotiate("pt-BR,pt;q=0.9,en;q=0.5")
	fmt.Println(tr.Translate(lang, "app.greeting", translation.Args{
		"name": translation.Text("Ana"),
	}))
	fmt.Println(tr.Translate(lang, "app.inbox", translation.Args{
		"count": translation.Int(2),
	}))
}
```

The first call prints `Olá, Ana!`, and the second prints `2 mensagens`. The
`pt-BR` request falls back to the loaded `pt` catalog automatically because both
have the same likely script.

## Catalogs and loading

`Load(fsys, cfg)` reads every regular `*.json` file in the root of `fsys` and
ignores other entries. Each catalog has exactly three top-level fields:

- `schema` must be `concertalis.translation/v1`;
- `language` is normalized with `ParseLanguage`;
- `messages` maps each key to a message string.

Unknown fields, duplicate keys, invalid UTF-8, wrong JSON types, invalid keys
and broken messages fail at `Load` with a `*CatalogError` carrying the file,
line, column and key. Nothing is parsed lazily, and a request performs no file
I/O. A `Translator` is immutable: build a new one and swap an
`atomic.Pointer[translation.Translator]` to reload catalogs without racing
in-flight requests. `Languages()` and `Check()` return copies.

Keys are plain UTF-8 strings of up to 128 bytes with no control characters, so
every key `validator` accepts through `WithMessage` works directly, including
`a.passwordMismatch`, `a.password-mismatch`, `SIGNUP_TAKEN` and `a.1st`.
Catalog errors print keys with `%q`.

## Messages

A message contains literal text, named arguments `{name}`, and selectors:

```text
{count, plural, =0 {No messages} one {# message} other {# messages}}
{place, ordinal, one {#st} two {#nd} few {#rd} other {#th}} place
{gender, select, female {She replied} male {He replied} other {They replied}}
```

Arguments may be reordered or repeated. Literal braces and backslashes are
written `\{`, `\}` and `\\`. Every selector requires `other`; nested selectors,
plural offsets and number/date skeletons are intentionally left out. `#` is
special only inside a `plural` or `ordinal` branch and prints the selector
argument's original digits, including its visible fraction and sign. Plain `#`
outside a plural branch and inside `select` branches is literal text.

`Text` inserts text literally in one pass: `{count}`, `}`, `<b>` or a URL in an
argument never becomes syntax or markup. `Int` and `Decimal` preserve the
original digits. Translation performs no number, date or currency formatting:
German `Decimal("1234.5")` prints `1234.5`, and an application formats numbers
before display if it wants `1.234,5`. `Decimal` accepts at most 64 bytes, rejects
leading integer zeros, and abbreviates long input in errors.

## Plurals and ordinals

`plural` selects CLDR 49 cardinal rules and `ordinal` selects CLDR 49 ordinal
rules for the **found catalog's language**. A `pt-BR` request that falls back to
`pt` uses Portuguese rules. Operands `n`, `i`, `v`, `w`, `f`, `t` and `e` are
computed exactly, never through `float64`; `1` and `1.0` differ, and `3.5` does
not match the integer range `3..10`. Exact `=N` branches match numeric value, so
`=0` also matches `0.0` and `-0`.

Missing and unused plural categories do not stop `Load`: a French or Portuguese
catalog with only `one` and `other` still loads and renders `other` for
1,000,000. `Check()` reports those gaps for `go test` as `MissingPluralForm` and
`UnusedPluralForm`, together with `MissingTranslation` for default keys absent
from another catalog, sorted by language, key, kind, form and argument.

The root module ships no built-in catalog sentences. It owns the loader, plural
data and diagnostics; applications own their prose, including component keys
such as `validator.length` and `validator.enum`.

## Languages and fallbacks

`ParseLanguage` canonicalizes `pt_BR`, `pt-br` and `PT_br` to `pt-BR`, and
`zh_hant_tw` to `zh-Hant-TW`. It accepts
`language[-Script][-Region][-x-private...]` or `x-private...`, bounded by 64
bytes. Variants and extension subtags such as `de-CH-1996` and
`pt-BR-u-ca-gregory` are rejected in catalog names and explicit preferences;
only `Accept-Language` ranges use their understood prefix.

The automatic fallback follows CLDR 49 likely-script facts and never silently
drops a script:

- `zh-Hans-CN -> zh-Hans -> zh`; `zh-TW`, `zh-HK` and `zh-MO` map to `zh-Hant`
  and never fall into simplified `zh`;
- a loaded `zh-Hant` catalog is found for `zh-TW`, `zh-HK`, `zh-MO` and
  `zh-Hant-TW` without configuration;
- `sr-Cyrl -> sr`, while `sr-Latn`, `sr-Latn-RS` and `sr-ME` do not fall into
  Cyrillic `sr`; a loaded `sr-Latn` is found for `sr-ME`;
- a bare language also tries the name with its likely script, so a catalog
  named `zh-Hans`, `sr-Cyrl` or `uz-Latn` serves `zh`/`zh-CN`, `sr`/`sr-RS` and
  `uz`; if both `zh` and `zh-Hans` are loaded, `zh-CN` uses `zh` first;
- `pt-BR` and `pt-AO` fall to `pt`, `en-GB` falls to `en`, and `nb` and `no`
  remain independent.

`Config.Fallbacks` overrides every automatic edge and is normalized and checked
at `Load`. A configured edge is tried before the automatic parent, keys and
targets must be valid, duplicate normalized keys, default-language fallbacks
and cycles are rejected with `ErrInvalidConfig`, and a visited set also makes
chain building terminate.

## Missing things and problems

A request never panics and `Translate`/`Parts` never return empty text:

| Situation | User sees | Developer gets |
|---|---|---|
| Key absent in requested language, present in a fallback | fallback text | no runtime problem; `Check` lists the gap |
| Key absent everywhere (`Translate`/`Parts`) | `[[missing:"KEY"]]` | `ProblemMissingKey` |
| Key absent everywhere (`Lookup`) | `""`, `false` | no problem |
| Missing named argument | `[[missing-arg:NAME]]` | `ProblemMissingArg`, deduplicated per call |
| Missing selector argument | `other` branch; `#` and references show the marker | `ProblemMissingArg` |
| Wrong selector type | `other` branch; `#` and references show `[[invalid-arg:NAME]]` | `ProblemWrongType` |
| `Text("")` leaves no output | `[[empty:"KEY"]]` | `ProblemEmptyOutput` |
| Invalid language, or one that leads to no catalog | default catalog text | `ProblemUnsupportedLanguage` |

`Problem` values are passed synchronously to `Config.OnProblem`. The callback is
not called under a lock and may call the translator again; it must be safe for
concurrent use. Keys in `[[missing:"KEY"]]` and `[[empty:"KEY"]]` are quoted with
`%q`, so a newline in a runtime key cannot inject a line break.

`Lookup` answers whether a catalog has a key and returns `""`, `false` for an
absent key without reporting `ProblemMissingKey`. That is what the `forms`
adapter uses: a key only `forms` knows makes `Lookup` return `""`, so `forms`
shows its own English sentence instead of a missing marker; an application
catalog entry overrides it.

## Request language

`Negotiate(acceptLanguage, preferred...)` tries explicit preferences first,
each parsed strictly with `ParseLanguage` and resolved without an implicit
default, then the `Accept-Language` header. Ranges are ordered by descending
`q` with stable ties; malformed ranges are skipped. A range uses only the
understood prefix, so `de-CH-1996` becomes `de-CH` and `pt-BR-u-ca-gregory`
becomes `pt-BR`. `q=0` excludes a range and its longer tags (`en` covers
`en-GB`) unless the header names a longer tag positively
(`en;q=0, en-GB`). A wildcard picks the default when not excluded, otherwise the
first loaded non-excluded language in sorted order. If every language is
excluded, `Negotiate` still returns the default as its terminal fallback.

Hostile input is bounded: a header longer than 2048 bytes is ignored as a whole
(preferred arguments still apply), only the first 16 comma-separated items are
considered, and each tag is limited to 64 bytes. Translation never fails or
panics on malformed input. Because the answer depends on the header, an HTTP
response must set `Vary: Accept-Language`; add `Vary: Cookie` or the equivalent
when a cookie selects the language. The package does not read HTTP requests,
cookies, URL parameters or profiles.

## Context, templates and direction

`WithLanguage(ctx, lang)` and `LanguageFromContext(ctx)` carry a language in a
`context.Context` under an unexported key, and `TranslateContext` uses it or the
default. The explicit `Translate(lang, ...)` argument is always available and
there is no package-level current language or mutable registry.

`Parts(lang, key, args) []Part` splits text at arguments; each `Part` names its
`Arg` so an `html/template` can wrap a link label in a safe element without
putting HTML in catalogs. Output is plain text and arguments are never marked
`template.HTML`; templates own all HTML escaping. With Libretto v0.2.0, put the
pieces into one-line structured view-model fields (`Before`, `LinkLabel`,
`After`) so no whitespace appears before a full stop; Libretto's line-oriented
free-part loop keeps a newline after each element line, so for an arbitrary
number of wrapped arguments use `html/template` or split the sentence into
fixed-shape fields.

For right-to-left text and direction-changing controls, translation preserves
every code point in logical order and does not run the bidi algorithm or insert
isolate controls around arguments. Templates and applications set `lang` and
`dir` (for example `dir="auto"` or `dir="rtl"`), and an application handling
mixed-direction untrusted arguments can wrap them with U+2068 (FSI) and U+2069
(PDI) or strip overrides according to its own policy. See the template
discussion in [ADR 0001](adr/0001-public-contract.md).

## Testing aids and static checks

`TestLanguage = Language("und-x-test")` renders the default catalog message
prefixed by `⟦key⟧ `, making hard-coded or untranslated strings visible in tests
and staging pages. A missing key still shows `[[missing:"KEY"]]` after the
prefix, and the pseudo-language needs no catalog file.

`Check()` is the one static catalog check for a normal Go test:

```go
func TestCatalogsComplete(t *testing.T) {
	tr := loadCatalogsForTest(t)
	for _, finding := range tr.Check() {
		t.Errorf("catalog finding: %+v", finding)
	}
}
```

It reports missing translations, missing plural/ordinal forms and unused forms
in one sorted slice. It is a static check, not a runtime check: missing
translations fall back and finally produce a marker, and plural gaps fall back
to `other`. A static source reader can find literal keys, catalog contents and
missing forms, but it cannot prove the negotiated language, runtime arguments,
database values, dynamically constructed keys or which plural branch runs; it
must not present those runtime facts as statically proven.

## CLDR data and generator

Plural/ordinal tables and the likely-script table are generated from pinned
CLDR 49 JSON files. Run the generator from the repository root:

```sh
go run ./internal/cldrgen
```

It needs no network when the pinned files in `internal/cldrgen/testdata/` are
present, checks their sizes and SHA-256 digests, and produces deterministic
formatted output compared by tests with `plural_tables.go` and
`likely_script.go`. The generated files and the Unicode License V3 and notice
live with the repository; see `third_party/unicode/LICENSE` and
`third_party/unicode/NOTICE`.

## Example application

The `example/` module is a complete sign-up application built with published
`forms` and `validator` modules. It builds one immutable form per loaded
language, translates labels and `validator.length` messages, keeps
`validator.enum` values in order, lets `forms` show its own English fallback for
`forms.invalid_number`, uses `forms.State.Valid` for HTTP 422, checks the errors
from both `form.Read` and `form.Blank`, and sets `Vary` and `Content-Language`.
Its tests send real requests in English, Portuguese and Polish. The
`example/views` package compiles a Libretto v0.2.0 structured view model for
the one-line `docs.read` sentence and records the free-part loop's newline
limit.
