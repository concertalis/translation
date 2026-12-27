# ADR 0001: The Translation public contract

- **Status:** Accepted on 2026-12-27
- **Date:** 2026-12-27
- **Deciders:** Phillarmonic Software (acceptance by the maintainer, Andy)
- **Scope:** the public API of `github.com/concertalis/translation` for v0.1.0:
  language tags, catalog format and loading, message syntax, plural rules,
  fallback chains, request language negotiation, diagnostics, test language,
  concurrency and the connection to `forms` v0.1.0
- **Sources:** the Translation component requirements; probes on Go 1.27.5 with
  published `forms` v0.1.0 and `validator` v0.2.0; `golang.org/x/text` v0.44.0;
  and the Unicode CLDR 49 plural, ordinal and likely-subtag JSON (`49.0.0`)
  compared with the current CLDR charts (checked 2026-12-27)

## Context

`translation` turns a message key and named arguments into text in the user's
language. An application embeds catalogs, chooses a language for a request,
and asks for text; `forms` and other components carry message keys and
canonical parameters rather than prose. The component must work in a worker or
a plain Go test without an HTTP server, must keep its root module dependency-free
unless a shared type earns a dependency, and must never let an untrusted header,
an argument, or a broken catalog crash a request or leave a user with silent
empty text.

Five facts from the probes shape the contract:

| Probe | Result |
|---|---|
| `forms.TranslateFunc` in v0.1.0 | `func(key string, params validator.Params) string`; no `context.Context` and no language. It is set once in `Config.Translate` when `forms.New` builds the form. |
| `golang.org/x/text/feature/plural` v0.44.0, `Cardinal.MatchPlural` | Whole numbers work for English, Polish and Arabic, but its data is CLDR **32** (`plural.CLDRVersion == "32"`, released 2017-11-01). French `1000000` returns `other`; current CLDR 49 returns `many`. |
| `MatchPlural` with decimals | The caller must split visible digits into five operands `(i, v, w, f, t)`, so `1` and `1.0` can differ (English: `one` and `other`). Its API has no `e` operand, which current CLDR rules for French, Portuguese, Spanish, Catalan, Italian and others now use. |
| `language.NewMatcher` | For `pt-BR` with `en`, `pt`, `pt-PT` it picks `pt`; for `pt-AO` it picks `pt-PT`. The returned tag carries an addition (`pt-u-rg-brzzzz`), so a caller must use the index rather than the tag to find a catalog. `ParseAcceptLanguage("garbage!!")` returns an error, and `Match` with no tags picks index 0. |
| A page with validation errors | `forms` v0.1.0 resolves messages while `Read` runs through a language-less `TranslateFunc`. One form per loaded language, built at startup, works without changing `forms`; a shared form would need a context-aware callback. |

The probes were run in a temporary module outside the repository; no code from
the probe is committed here. Section "Validation" records what was executed.

## Decision

### 1. Dependencies: standard library only, plural rules generated from CLDR 49

The root module has **no module dependencies**. It imports only the Go standard
library (`context`, `errors`, `fmt`, `io/fs`, `math/big`, `sort`, `strconv`,
`strings`, `unicode/utf8`). It does not depend on `contracts`: `contracts`
v0.1.0 defines capability, diagnostic and ID shapes, none of which a catalog
loader, message evaluator or plural selector needs. Adding it would make every
user of the library download a package nothing in the API accepts or returns.

Plural and ordinal rules are **generated from CLDR 49 and committed** as Go data
inside `translation`, together with the small likely-script table used for
language fallback. The generator is a development tool, not a runtime import;
the generated plural table in the probe is **32,999 bytes** and contains 225
cardinal languages and 109 ordinal languages (503 cardinal rules, 63 distinct
cardinal rule expressions). The generated likely-script table is **19,532
bytes**: the likely script of the 1030 languages whose script is not `Latn`,
plus the 121 language-region entries whose script differs from the language's
script. `Latn` is the default for every other language, and an explicit script
in the tag always wins, so the 6254 Latn language entries, 221 language-script
and 110 language-script-region entries, and 132 same-script region entries of
the 7868-entry `likelySubtags.json` are not stored. The small evaluator in
`plural.go` compiles those rule expressions once at package initialization; no
rule is parsed per lookup. The package exports `CLDRVersion = "49"`.

How this compares with the alternatives:

| Approach | Size | Data age | Who updates it |
|---|---|---|---|
| `golang.org/x/text` v0.44.0 | 7.0 MiB module zip, 29 MiB unpacked on disk; `feature/plural` 112 KiB and `language` 4.0 MiB of source; +484,000 bytes in a minimal arm64 binary in the probe | CLDR **32** (2017-11-01); `MatchPlural` also lacks the `e` operand current rules use | Go `x/text` maintainers release the module; the CLDR data moves only when their generator and module are updated |
| Generated from CLDR 49, committed | generated data 32,999 bytes for plurals and ordinals plus 19,532 bytes for likely scripts; evaluator is a few hundred lines; no third-party module | CLDR 49, released 2026-10-22 (the pinned JSON reports `_cldrVersion: "49"`; `latest` charts on 2026-12-27 show the same French `many` rule); checked again when the component updates | Concertalis maintainer reruns the generator against a new pinned CLDR JSON and reviews the diff and version constant; CI runs the rule and sample tests without network |
| Rules written by hand | tiny for two or three languages, incomplete for the rest | Whatever the author last remembered; French `many`, Arabic six forms, Polish four cardinal forms, decimals and ordinals are easy to get subtly wrong | Concertalis maintainer, manually, with no source of truth |

The generated table wins because it gives current data, a small self-contained
module and no runtime promise from a third-party API still marked "under
construction". Hand-written rules are rejected: they would be incomplete and
would turn a standards table into maintenance debt. `golang.org/x/text` is
rejected for the root module: its data is nearly nine years old at the date of
this ADR, its plural API cannot express the `e` operand cleanly, and the
`language` matcher returns augmented tags that invite catalog-lookup bugs. The
application may still use `golang.org/x/text` for number, date and currency
formatting (section 6); that is an application choice, not a dependency of
`translation`.

The plural and ordinal tables are produced deterministically from the pinned
`plurals.json` and `ordinals.json` (76,770 and 19,570 bytes); the likely-script
map is produced from `likelySubtags.json` (222,356 bytes) keeping only the
entries described above. The generator strips the CLDR sample annotations and
writes categories in CLDR order. The rule evaluator covers the operands `n`,
`i`, `v`, `w`, `f`, `t` and `e`, modulus, lists, inclusive ranges and
`and`/`or`. `e` is zero for ordinary decimal input because compact-decimal
notation is not accepted by `Decimal`. Tests cover representative rules from
every rule shape and the generator test checks that the pinned version
constant matches the source files.

**CLDR data licence and notice.** The generated table is derived from Unicode
data, so the repository keeps the Unicode licence notice with it. The source
checked on 2026-12-27 at `https://www.unicode.org/license.txt` is the
**UNICODE LICENSE V3**, beginning `Copyright © 1991-2026 Unicode, Inc.`; its
condition is that the copyright and permission notice appears with all copies
of the Data Files or Software or in associated Documentation. Two files are
committed alongside the generated Go file, following the convention
`third_party/<upstream>/`:

- `third_party/unicode/LICENSE` holds the Unicode License V3 text verbatim from
  `https://www.unicode.org/license.txt`, including its copyright line and
  warranty/liability disclaimer.
- `third_party/unicode/NOTICE` identifies the upstream files, versions and
  digests:
  - CLDR **49.0.0** (`_cldrVersion: "49"`, `_unicodeVersion: "16.0.0"`);
  - `https://raw.githubusercontent.com/unicode-org/cldr-json/49.0.0/cldr-json/cldr-core/supplemental/plurals.json`
    (76,770 bytes, SHA-256 `166cc4c4d7f45a3888c781e4e48974aab40f50bd42e592eacdcc79419f280353`);
  - `https://raw.githubusercontent.com/unicode-org/cldr-json/49.0.0/cldr-json/cldr-core/supplemental/ordinals.json`
    (19,570 bytes, SHA-256 `3d2b2e70009e0d655f459683d1a32a124b13e75438c7ddc084e6597d3b460e6a`);
  - `https://raw.githubusercontent.com/unicode-org/cldr-json/49.0.0/cldr-json/cldr-core/supplemental/likelySubtags.json`
    (222,356 bytes, SHA-256 `95447c75a7e54f7f9900f696ca96881aa2f6fab26d3c1f897f5f3c2a21e876fb`);
  - the download/pin date 2026-12-27; and a statement that `plural_tables.go`
    and `likely_script.go` are generated from those files and that Unicode is
    not the author or endorser of this package.

The generated `plural_tables.go` header names CLDR 49.0.0 and points to
`plurals.json` and `ordinals.json`; the generated `likely_script.go` header
points to `likelySubtags.json`. The test suite checks that both files exist and
that the notice still names the pinned version, all three source URLs and
their SHA-256 digests. No licence or specification text from another repository
is copied into `translation`.

### 2. Catalog format: a strict JSON envelope and a small message syntax

One catalog is one UTF-8 JSON file named `*.json` directly in the directory
handed to `Load`. The file has exactly these top-level fields:

```json
{
  "schema": "concertalis.translation/v1",
  "language": "pt-BR",
  "messages": {
    "app.greeting": "Olá, {name}!",
    "app.inbox": "{count, plural, =0 {Nenhuma mensagem} one {# mensagem} many {# mensagens} other {# mensagens}}"
  }
}
```

- `schema` is required and must equal `concertalis.translation/v1`.
- `language` is required and is normalized with `ParseLanguage`.
- `messages` is required; every member maps a key to a message string. A key
  is any non-empty valid UTF-8 string of at most 128 bytes with no Unicode
  control characters (category Cc). It does not need a segment shape or
  lower-case ASCII: `a.passwordMismatch`, `a.password-mismatch`,
  `SIGNUP_TAKEN` and `a.1st` are valid, matching every key `validator` accepts
  through `WithMessage` and `Metadata.Validate`.
- Keys are printed with `%q` in catalog errors and in the key portion of
  visible markers (`[[missing:"KEY"]]`, `[[empty:"KEY"]]`), so a runtime key
  cannot inject a line break or NUL; catalog keys also refuse control
  characters, and the 128-byte cap bounds diagnostics.
- An unknown top-level field is an error (`ErrUnknownField`); a missing field,
  wrong JSON type, bad key or bad schema is `ErrInvalidCatalog`.
- A duplicate key in `messages` (or a duplicate top-level field) is
  `ErrDuplicateKey`.
- Bytes are checked with `utf8.Valid` semantics before JSON parsing; invalid
  UTF-8 is `ErrInvalidUTF8` at the first invalid byte. The standard
  `encoding/json` decoder replaces invalid UTF-8 with U+FFFD, accepts duplicate
  keys with the last one winning, and reports byte offsets without line
  positions. Those behaviours are unacceptable for a catalog, so the loader
  has a small strict JSON scanner of its own.

Every catalog failure is a `*CatalogError` carrying `File`, `Line`, `Column`,
`Key` (when one applies) and `Err`. `Line` and `Column` are 1-based; `Column`
counts Unicode code points. The reported position is exact:

| Failure | Position | Error |
|---|---|---|
| Duplicate key | the second key's opening quote | `ErrDuplicateKey` |
| Unknown field | the field name | `ErrUnknownField` |
| Invalid UTF-8 | the first invalid byte | `ErrInvalidUTF8` |
| Broken message, missing `other`, unknown category | the offending rune, expression or branch inside the decoded message, mapped back through JSON escapes to its source position | `ErrInvalidMessage` |

For example, a file `en.json` with `{count, plural, one {one}}` (no `other`)
reports
`en.json:5:11: key "a": translation: invalid message: plural needs an other branch`.
The probe asserts the exact file, line, column and key for each row above.
Missing and unused CLDR plural forms are not load errors; `Check` reports them
for `go test` (sections 5 and 14).

**Why this format.** It is readable by a translator as plain text, editable in
any editor, diffable, readable by tools with ordinary JSON support, and needs
no dependency. The message syntax is deliberately separate from the JSON
envelope: JSON carries the catalog metadata and the key map; the message
strings carry only the small selector language described next.

**Rejected alternatives.**

- *ICU MessageFormat 2 / a JSON resource format.* It already solves plural,
  select, number/date skeletons, markup, attributes and nesting, but its scope
  and parser are far larger than v0.1.0 needs, its specification was still
  moving, and most of its formatting features are explicitly out of scope here.
- *Mozilla Fluent (`.ftl`).* Very translator-friendly and expressive, but a
  full parser and runtime with terms, attributes, transforms and selector
  semantics; too much surface to freeze before the first consumer exists.
- *GNU gettext PO.* Mature tools and translator comments, but plural rules are
  embedded as a C-like expression in the catalog header, which is both another
  parser/executor and an awkward source for CLDR categories; it also needs a
  parser dependency or a large custom loader.
- *TOML or YAML.* A third-party parser would enter the root module, and neither
  gives duplicate-key/unknown-field/position diagnostics for free in the
  standard library. The strict JSON scanner is smaller than importing either.
- *Deriving plural forms by evaluating CLDR rule text at request time.* Rejected:
  generated data and a compiled evaluator keep request cost small and make the
  CLDR version explicit.

### 3. Loading: immutable snapshots from `fs.FS`

```go
//go:embed catalogs/*.json
var catalogs embed.FS

sub, err := fs.Sub(catalogs, "catalogs")
tr, err := translation.Load(sub, translation.Config{Default: "en"})
```

`Load(fsys fs.FS, cfg Config)` reads every regular `*.json` entry directly in
the root of `fsys` and ignores other entries. It parses every JSON file, every
message, every placeholder and every plural selector before returning. There is
no lazy parsing at the first request, no file I/O during `Translate`/
`TranslateContext`/`Parts`, and no `net/http` or context required to load. A
missing or unreadable file, an empty catalog directory, a duplicate language,
a missing default catalog, an invalid fallback graph and every catalog error
are returned by `Load`.

**Reloading.** `*Translator` is immutable. There is no in-place reload method in
v0.1.0. To change catalogs at runtime an application builds a new `*Translator`
and swaps an `*atomic.Pointer[translation.Translator]` (or equivalent safe
holder); requests that already took the old pointer finish against the old
complete snapshot, and new requests see the new one. This avoids partial
updates, lock contention in the hot path and a race between reload and
evaluation. A future `Reload` (returning a new `*Translator`) can be added
without changing this contract.

### 4. Message syntax: named arguments, literal braces, plural, ordinal, select

A message is a small language, kept deliberately smaller than Full ICU:

```text
message       = (text | escape | "{" ws ident ws "}" | selector)* ;
escape        = "\" ( "{" | "}" | "\" ) ;
selector      = "{" ws ident ws "," ws kind ws "," ws branch+ "}" ;
kind          = "plural" | "ordinal" | "select" ;
branch        = selectorToken ws "{" submessage "}" ;
selectorToken = exact | category | word ;
exact         = "=" digits ;                     (* non-negative integer, no leading zeros *)
category      = "zero" | "one" | "two" | "few" | "many" | "other" ;
word          = [a-z] [a-z0-9_-]* ;              (* select only; "other" required *)
submessage    = (text | escape | "{" ws ident ws "}" | "#"?) * ;
```

- `{name}` inserts the argument `name` as plain text. Arguments may be repeated
  and may appear in any order, so a translator can reorder every argument.
- Literal braces are written `\{` and `\}`; a literal backslash is `\\`. No
  other backslash escape exists, and an unescaped `}` or a dangling backslash
  is a startup error.
- `{count, plural, ...}` selects a cardinal form; `{place, ordinal, ...}`
  selects an ordinal form. `{gender, select, female {She} male {He} other {They}}`
  selects a word branch. The selector argument must be numeric for `plural` and
  `ordinal`; `select` compares the argument's display text with the branch word
  and uses `other` when no word matches.
- Every selector requires `other`: a `plural`, `ordinal` or `select` without
  `other` is a startup `ErrInvalidMessage`. A duplicate selector, an unknown
  category word such as `ohter`, an empty branch or a whitespace-only message
  is also a startup error. A valid CLDR category such as `many` that the
  catalog language needs but the message omits, or one the language never
  uses, is accepted at load: missing forms fall back to `other` at runtime and
  `Check` reports both kinds for `go test` (section 5).
- `#` is special only inside a `plural`/`ordinal` branch: it inserts the
  selector argument's original decimal digits, including its visible fraction
  and sign. It is plain text in `select` branches and outside branches.
- A branch body may contain text, escapes, `{name}` placeholders and (in
  plural/ordinal branches) `#`. **Nested selectors are rejected** with a clear
  load error.

**Left out of v0.1.0:** nested plural/select, plural offset (`offset:1`),
number/date/time/currency skeletons, list/ordinal formatting functions, tags or
rich text in catalogs, custom formatter functions, macros/terms, gender
agreement beyond a word `select`, exact fractional selectors, range selectors
and message inheritance. These are listed for later versions, not silently
approximated.

### 5. Plurals: CLDR 49 cardinal and ordinal, exact integers, visible decimals

A `plural` selector uses CLDR 49 cardinal rules and an `ordinal` selector uses
CLDR 49 ordinal rules for the **catalog's language**, resolved by exact tag,
then parent tag, then the `other`-only fallback. Thus a `pt-BR` request that
falls back to a `pt` catalog evaluates that message with Portuguese `pt` rules.
CLDR 49 gives Portuguese `one`/`many`/`other` (note the `many` form for
1,000,000) and English `one`/`other`, Polish `one`/`few`/`many`/`other`,
Arabic `zero`/`one`/`two`/`few`/`many`/`other`, and English ordinal
`one`/`two`/`few`/`other`.

Numeric arguments are `Int(int64)` or `Decimal(string)`. `Decimal` preserves
the **visible digits**: `1` and `1.0` are different operands; English selects
`one` for `1` and `other` for `1.0`, `1.5` and `1.00`. The evaluator computes
the CLDR operands `n`, `i`, `v`, `w`, `f`, `t` and `e` (with `e = 0` for ordinary
decimal input) from the decimal literal using exact integer arithmetic; it
never converts through `float64`. Negative numbers use their absolute value for
operand selection; their sign is preserved for `#` and `{name}` display.
Exact selectors `=N` match non-negative integer values numerically (so `=0`
also matches `0.0` and `-0`); fractional exact selectors are not in the syntax.
If an exact branch matches, it wins over the category; otherwise the first
matching CLDR rule's category is used.

`Decimal` accepts an optional leading `-`, then either `0` or a non-zero digit
followed by digits, and optionally `.` with at least one fractional digit.
Leading integer zeros such as `007`, `00` and `00.5` are rejected as
`ErrInvalidArgument` rather than displayed literally; fraction zeros after the
point stay visible (`1.0`, `1.00`). Input is limited to `MaxDecimalBytes = 64`
bytes; over-limit input is refused with a message stating its byte count and
the limit, and any other decimal error quotes at most a short prefix (24 bytes,
then `...(N bytes)`), so a 300,000-digit input never becomes a 300,000-character
error string.

**Missing and unused plural forms are reported by `Check`, not refused at
load.** An application must not stop starting when a language gains or loses a
CLDR category, and most Portuguese, French, Spanish and Italian catalogs carry
only `one` and `other`. Therefore:

- `Load` still rejects structural mistakes: broken syntax, a selector without
  `other`, a duplicate branch, an empty branch, or an unknown category word such
  as `ohter` (all `ErrInvalidMessage`).
- A valid CLDR category missing from a plural/ordinal is allowed. At runtime,
  when the selected category has no branch, evaluation uses the `other` branch;
  `other` is always present, so the text is complete and grammatical in the
  form the catalog actually supplies. A French or Portuguese
  `{n, plural, one {#} other {#}}` loads and renders `1,000,000` with its
  `other` text even though CLDR 49 selects `many` for that number.
- A valid category the catalog language never selects is also allowed; runtime
  never chooses it and it is harmless.
- Exact `=N` branches are always allowed and are not required to be exhaustive.
- A syntactically valid unknown language tag has no CLDR rule; its category set
  is only `other`, so runtime selects only `other`. Other valid category names
  are accepted but reported as unused by `Check`; the package never guesses a
  regional rule for an unknown tag.

`Check() []Finding` is the one static catalog check for `go test`. It reports,
sorted and as a copy:

- `MissingTranslation` for each key present in the default catalog and absent
  from another loaded catalog;
- `MissingPluralForm` for each CLDR category a catalog's message needs but omits
  (`Form` names the category, `Arg` names the selector argument);
- `UnusedPluralForm` for each branch category that language never selects.

A missing or unused form is a review warning for tests, not a startup refusal.
The probe confirms the French `1000000 -> many` rule current CLDR requires
while `x/text` v0.44.0's CLDR 32 data returns `other`, confirms that a one/other
French catalog loads under the new rule and renders its `other` branch at
1,000,000, and confirms the Polish, Arabic, Portuguese and English decimal and
ordinal cases above.

### 6. Numbers, dates and money are not formatted in v0.1.0

`translation` formats no number, date, time, currency, percentage, measurement
or list. `Int`, `Decimal` and `#` emit the argument's original decimal digits
(no grouping separators and no locale decimal mark). `Text` emits exactly the
string the application supplied.

Concretely, for German `de` with `Decimal("1234.5")`:

- A catalog containing `{amount}` or `#` renders exactly `1234.5`. The user sees
  the ASCII digits `1234.5`, **not** the German `1.234,5`.
- The application formats the number before display, for example with
  `golang.org/x/text/message` in the application layer (or its own formatter)
  and passes `Text("1.234,5")` as `{amount}`. If the same value chooses a plural
  form, the application passes the numeric value in a separate plural argument,
  e.g. `Args{"count": Decimal("1234.5"), "amount": Text("1.234,5")}` with a
  catalog branch that prints `{amount}` rather than `#`.

Formatting is left out because correct CLDR number/date/currency formatting
needs substantially more CLDR data and a larger public API; it is better as an
explicit application dependency or a future optional module. Dates and money
are plain application strings in v0.1.0.

### 7. Languages: a canonical `Language`, automatic and configured fallbacks

`Language` is a string type; `ParseLanguage` returns the canonical form. Input
underscores become hyphens, the primary language is lower case, a script is
title case and a region is upper case: `pt_BR`, `pt-br` and `PT_br` become
`pt-BR`; `zh_hant_tw` becomes `zh-Hant-TW`. `ParseLanguage` and catalog
`language` fields accept only the shape
`language[-Script][-Region][-x-private...]` or `x-private...`; the primary is
2–8 ASCII letters, a script is 4 letters, a region is 2 letters or 3 digits,
and private-use subtags are 1–8 ASCII alphanumerics. Input is bounded by
`MaxLanguageBytes = 64`. Variants and extensions (for example `de-CH-1996` or
`pt-BR-u-ca-gregory`) are rejected as invalid catalog/reference tags in
v0.1.0; only `Accept-Language` header ranges use their understood prefix
(section 9). The private-use and unknown-primary shapes (`x-team`, `und-x-test`,
`tlh`, `zz`) are accepted, with no IANA registry lookup. Unknown tags fall
back to default; private tags are never interpreted as a real locale unless
loaded as a catalog. `Language.String()` returns the canonical tag.

The fallback chain for a requested tag is **both automatic and configured**:

1. the requested canonical tag;
2. for each step: if `Config.Fallbacks[current]` exists, use it; otherwise use
   the automatic parent from CLDR 49 `likelySubtags` facts. A tag may fall back
   to a shorter tag only when both have the same **likely script**. The likely
   script is the explicit script in the tag if present, otherwise a
   language-region entry that differs from the language (`zh-TW -> Hant`,
   `sr-ME -> Latn`), otherwise the language's likely script (`zh -> Hans`,
   `sr -> Cyrl`), with `Latn` as the default for languages absent from the
   non-Latn table. Automatic parent steps strip a private-use suffix, then:
   - strip a region when the shorter tag keeps the same likely script
     (`pt-BR -> pt`, `pt-AO -> pt`, `en-GB -> en`, `zh-Hans-CN -> zh-Hans ->
     zh`, `zh-CN -> zh`, `en-US-x-team -> en-US -> en`);
   - map a region whose likely script differs from the language's script to
     the language-script form (`zh-TW`/`zh-HK`/`zh-MO -> zh-Hant`,
     `sr-ME -> sr-Latn`, `az-IR -> az-Arab`);
   - drop an explicit script only when it equals the language's likely script
     (`zh-Hans -> zh`, `sr-Cyrl -> sr`); a script that differs
     (`zh-Hant`, `sr-Latn`) has no automatic parent;
   - for a bare language, try the name with its likely script
     (`zh -> zh-Hans`, `sr -> sr-Cyrl`, `uz -> uz-Latn`). Both names mean the
     same, so a catalog may use either one, and `zh-CN` finds a catalog named
     `zh-Hans`. If both are loaded, the exact or shorter step comes first:
     `zh-CN` uses `zh`;
3. the default language is terminal and is always appended if not seen.

**Scripts are not silently dropped.** With catalogs `en`, `zh` and `pt`:
`Accept-Language: zh-Hant-TW,en;q=0.8` chooses `en`, not `zh`;
`zh-TW`, `zh-HK` and `zh-MO` also do not choose `zh` (their likely script is
`Hant`), and `zh-Hans-CN` chooses `zh` because both have likely script `Hans`.
When a `zh-Hant` catalog is loaded, `zh-TW`, `zh-HK`, `zh-MO` and
`zh-Hant-TW` find it without configuration (`zh-TW -> zh-Hant`). For Serbian,
`sr-Cyrl` finds `sr`, while `sr-Latn`, `sr-Latn-RS` and `sr-ME` do not fall
into a `sr` (Cyrillic) catalog; a `sr-Latn` catalog is found for them when
loaded. An application that wants `zh-Hant -> zh` or `sr-Latn -> sr` opts in
with `Fallbacks: {"zh-Hant": "zh"}` or `{"sr-Latn": "sr"}`. Configured
`Fallbacks` always win over every automatic likely-script edge, so
`Fallbacks: {"zh-TW": "zh"}` sends `zh-TW` straight to `zh`, and
`Fallbacks: {"zh-Hant": "zh"}` sends `zh-TW` through `zh-Hant` to `zh`.

- `zh-TW` contains no explicit script; its likely script comes from the
  `zh-TW -> zh-Hant-TW` CLDR fact. If no `zh-Hant` or `zh-TW` catalog is
  loaded it goes to the next `Accept-Language` choice or the default, never to
  `zh`.
- `nb` (Norwegian Bokmål) and `no` (Norwegian) are distinct tags with no
  automatic relation to each other; neither falls back to the other. If one
  catalog serves both, configure `Fallbacks: {"nb": "no"}` (or the reverse);
  otherwise they fall directly to the default catalog.

CLDR plural rules are a separate lookup: CLDR 49 stores the rules for Chinese
and Serbian under `zh` and `sr`, so rule selection may walk to the base language
even though catalog selection never drops a script. The found catalog's own
language still owns its plural rules.

A configured edge is tried before the automatic parent, so
`Fallbacks: {"pt-AO": "pt-PT"}` gives `pt-AO -> pt-PT -> pt -> default` when
those catalogs are configured. `Config.Fallbacks` keys and values are normalized
by `ParseLanguage`; invalid keys/targets, duplicate keys, a fallback from the
default language and any configured cycle are rejected by `Load`
(`ErrInvalidConfig`). A visited set in the chain also guarantees termination
even before configuration validation. The chain is finite because configured
entries are finite and acyclic and automatic parents shorten the tag or switch
to one fixed language-script form; the visited set ends the pair
`zh -> zh-Hans -> zh`.

Catalog lookup walks the chain and returns the first loaded catalog containing
the key. The found catalog's language, not the originally requested tag, owns
the plural rules for that message. If the default language has no loaded
catalog, `Load` fails; therefore every chain ends at a real catalog. The
explicit tag still wins: `Translate("pt-BR", ...)` uses `pt-BR` then `pt`,
`Translate("zh-Hans-CN", ...)` uses `zh-Hans-CN`, `zh-Hans` and then `zh`, and
`Translate("zh-Hant-TW", ...)` uses `zh-Hant-TW` then `zh-Hant` and then the
default; `Translate("zh-TW", ...)` uses `zh-TW` then `zh-Hant` and then the
default, never `zh` unless configured.

**Rejected:** automatic parent fallback alone cannot express `pt-AO -> pt-PT`
(the `x/text` matcher chose `pt-PT` for `pt-AO`); configured-only fallback makes
every application spell out `pt-BR -> pt -> default`; taking the `x/text`
matcher's augmented tag as a catalog key is exactly the bug the probe warned
about. Prefix-only parent fallback cannot keep `zh-TW` out of simplified `zh`
while still finding a loaded `zh-Hant`; the small CLDR likely-script table
resolves both.

### 8. Missing things: visible markers, developer problems, startup errors

The rules are: **user text is never empty without a visible notice; a request
never panics; catalog mistakes fail at `Load`; runtime mistakes are reported to
`Config.OnProblem` as a `Problem` and still produce visible text**. The markers
are plain text and are not HTML:

| Situation | What the user sees | What the developer gets |
|---|---|---|
| Key absent in the requested language, present in a fallback | the fallback language's text; no error marker | no runtime problem; `Check()` lists the gap as `MissingTranslation` for `go test` |
| Key absent in every catalog including default (`Translate`/`Parts`) | `[[missing:"KEY"]]` | `Problem{Kind: ProblemMissingKey, Language, Key}` |
| Key absent in every catalog (`Lookup`) | `""`, `false`; caller uses its own fallback | no problem; the caller asked whether a translation exists |
| Message exists but 'empty' output (`Text("")`) in `Lookup` | `""`, `false`; caller uses its own fallback | `Problem{Kind: ProblemEmptyOutput, Language, Key}` |
| Missing named argument | `[[missing-arg:NAME]]` in that placeholder | `Problem{Kind: ProblemMissingArg, Arg: NAME}` (deduplicated per call) |
| Missing selector argument (`plural`/`ordinal`/`select`) | the `other` branch; `#` and references to the selector render `[[missing-arg:NAME]]` | `Problem{Kind: ProblemMissingArg}` |
| Wrong argument type for `plural`/`ordinal` (a `Text` where a number is needed) | the `other` branch; `#` and selector references render `[[invalid-arg:NAME]]` | `Problem{Kind: ProblemWrongType, Arg: NAME}` |
| Extra argument | no change to the text | no problem; a shared `Args` map may legitimately carry a superset |
| Argument is plain text containing `{name}` or `<b>` | inserted literally once, never reparsed or treated as HTML | nothing; the template escapes it if it is HTML output |
| `Text("")` leaves a message with no output at all | `[[empty:"KEY"]]` | `Problem{Kind: ProblemEmptyOutput, Language, Key}` |
| Language tag invalid, or no catalog matches through its own fallbacks (`en-GB` with a default `en` matches) | the default catalog's text | `Problem{Kind: ProblemUnsupportedLanguage, Language, Key}` |
| `Decimal` malformed at construction | not applicable; constructor fails | `ErrInvalidArgument` from `Decimal` |
| Catalog broken (syntax, missing `other`, unknown category), unknown field, duplicate key, bad UTF-8, bad config, duplicate catalog | `Load` returns `nil` translator | `*CatalogError` or an `ErrInvalidConfig`/`ErrDuplicateCatalog` error at startup |

`Problem` is a value handed synchronously to `Config.OnProblem`; it is never a
panic and never returned to the user. `OnProblem` must be safe for concurrent
use if set. `Translate` and `Parts` never return an empty string/result; extra
arguments are ignored. `select` accepts any `Arg` and compares its display text
with the branch word; a numeric argument's display text is its original decimal
text. Only `plural`/`ordinal` require a numeric `Arg`.

The API has two deliberate shapes for a missing key:

- `Translate(lang, key, args) string` and `Parts(...)` always produce visible
text: a key missing everywhere renders `[[missing:"KEY"]]` (the key is
  `%q`-quoted, so a newline in a runtime key shows as `\n`, not a real line
  break) and reports `ProblemMissingKey`. Use them when the application has no
  fallback of its own.
- `Lookup(lang, key, args) (string, bool)` answers whether a catalog has the key.
  A key absent from the whole fallback chain and default returns `""`, `false`
  and **does not report `ProblemMissingKey`**: absence is the expected answer to
  an optional lookup, and a caller such as `forms` supplies its own fallback
  sentence. If the key exists and evaluation has a missing/wrong-type argument,
  `Lookup` still returns the visible marker text with `true` and reports that
  problem; if evaluation produces empty output it reports `ProblemEmptyOutput`
  and returns `""`, `false`. `Lookup` otherwise follows the same language,
  fallback and `TestLanguage` rules as `Translate`.

`Load` checks every structural and syntactic rule, so a valid loaded catalog
has `other` and every branch is parseable. It does not require every CLDR
category at startup; when runtime selects a category with no branch, evaluation
uses `other`. Defensively, an evaluator that cannot find a selected branch uses
`other` too.

### 9. Request language: `Negotiate` without `net/http`

The package does **not** import `net/http`. It accepts the header as a string,
so handlers, tests, workers and middleware adapters call the same function:

```go
lang := tr.Negotiate(r.Header.Get("Accept-Language"),
    translation.Language(r.URL.Query().Get("lang")), // URL, highest priority
    cookieLanguage(r),                                // then cookie
    profileLanguage(r),                               // then profile
)
```

`Negotiate(acceptLanguage string, preferred ...Language) Language`:

1. Tries `preferred` in order. Each is normalized with `ParseLanguage` (strict,
   no variant/extension truncation), then resolved to a loaded catalog via
   exact/configured/likely-script parent lookup **without an implicit default**;
   the first loaded match wins. This is how URL, cookie and profile order is
   applied.
2. If none matched, parses the `Accept-Language` header. Comma-separated ranges
   are considered in descending `q` order (stable on ties), `q` has at most
   three fractional digits and must be `0..1`; malformed ranges are skipped.
   Each range tag uses the part v0.1.0 understands,
   `language[-Script][-Region][-x-private...]`; variant and extension subtags
   after that prefix are ignored: `de-CH-1996 -> de-CH`, `de-1996 -> de`, and
   `pt-BR-u-ca-gregory -> pt-BR`. The understood prefix is resolved to a loaded
   catalog without an implicit default.
3. `q=0` excludes a language range: it covers the tag itself and longer tags
   (`en` covers `en-GB`), unless the header also names the longer tag itself
   with a positive range (`en;q=0, en-GB` chooses `en-GB`). A positive `*`
   range means "any loaded catalog language not excluded": it chooses the
   default when the default is not excluded, otherwise the first loaded
   language in sorted order that is not excluded. Thus `en;q=0, *` with `en`,
   `en-GB` and `pt` loaded chooses `pt`; `en;q=0, *` with `en` and `pt` loaded
   also chooses `pt`, and `pt;q=0, *` chooses the default `en`. `*;q=0`
   excludes every unrestricted choice. If every loaded language is excluded,
   `Negotiate` still returns the default as its documented terminal fallback
   (a response cannot be empty); with only `en` and `en-GB` loaded,
   `en;q=0, *` returns the default `en` for that reason. An explicit
   `preferred` argument still wins over the header.
4. If nothing matches, returns the default language. `Negotiate` never fails,
   allocates bounded input, or panics on malformed input.

Hostile-header limits are constants: a header longer than
`MaxAcceptLanguageBytes = 2048` is ignored as a whole (preferred arguments
still apply); only the first `MaxAcceptLanguageRanges = 16` comma-separated
items are considered; every tag is bounded by `MaxLanguageBytes = 64`. The
probe covers garbage tokens, `q` outside range, too many decimals, an oversized
header, over 16 ranges, wildcard and tie ordering.

Because the answer depends on the header, an HTTP response must set
`Vary: Accept-Language` (the example does); if a cookie or another header
selects the language, include `Vary: Cookie` or the equivalent cache key. A
response that varies by URL query/path needs no extra `Vary` for that part.
Never share a cached localized response across languages without the matching
`Vary` or cache key. The package never reads cookies, URL parameters or
profiles itself; the application passes its ordered choices in `preferred`.

### 10. How the language travels: explicit value and `context.Context`, no globals

The primary API is explicit:
`Translate(lang Language, key string, args Args) string`,
`Lookup(lang Language, key string, args Args) (string, bool)` and
`Parts(lang Language, key string, args Args) []Part`. For convenience and for
callers that propagate a request context, the package also provides:

```go
ctx := translation.WithLanguage(r.Context(), lang)
text := tr.TranslateContext(ctx, "app.greeting", args)
```

`WithLanguage(ctx, lang)` stores the value under an unexported key;
`LanguageFromContext(ctx)` returns it and a boolean;
`TranslateContext` uses it or the default when absent (a nil context is treated
as background). The explicit `lang` argument always wins when both are present.
There is no package-level current language, no mutable registry and no hidden
I/O. `TranslateContext` is useful to workers and eventually to a context-aware
`forms` adapter; the core functions remain pure values.

### 11. Safety: plain text, template escaping, dynamic links and bidi

Output is **plain text**, never HTML, never a template and never trusted
markup. A catalog string is data; escaping is explicit at the output boundary,
performed by `html/template` or Libretto in its normal context-aware mode. A
template must never mark translated text as `template.HTML` or write it raw.
Arguments are substituted in a single pass: if an argument contains `{name}`,
`<b>`, quotes or a URL, those characters are appended literally and are not
parsed as message syntax or HTML. The probe confirms that
`name = "{count} <b>"` renders `Hello, {count} <b>!` in the plain string and
`&lt;b&gt;{count}&lt;/b&gt;` in `html/template`.

`Parts(lang, key, args) []Part` exposes the same plain text split at argument
placeholders, with `Part.Arg` naming the argument for a substituted piece.
A template can then wrap a named argument in its own safe element without the
catalog ever containing HTML. For `docs.read = "Read the {guide} for details."`
and `guide = Text("Concertalis")`:

```html
<!-- html/template: . is []translation.Part -->
<p>{{range .}}{{if eq .Arg "guide"}}<a href="/guide">{{.Text}}</a>{{else}}{{.Text}}{{end}}{{end}}</p>
```

The URL is a template constant or an `html/template` URL value; the label comes
from `.Text` and is contextual-escaped, as is all literal parts. In Libretto
v0.2.0 (which has no translation extension yet), a line-oriented loop over
parts puts the newline after each element into the HTML, so
`Szczegóły znajdziesz w: {guide}.` renders with whitespace before the full stop.
The compiled, correct form uses a small structured view model with the text
before the link, the link label and the text after it on one template line:

```go
type Page struct {
    Before    string // "Szczegóły znajdziesz w: "
    LinkLabel string // "Concertalis"
    After     string // "."
}
```

```html
@import viewmodels.Page
@template Home(page: Page)
<p>{{ page.Before }}<a href="/guide">{{ page.LinkLabel }}</a>{{ page.After }}</p>
```

Compiled with Libretto v0.2.0 and rendered with those values, the generated
`RenderHome` outputs exactly
`<p>Szczegóły znajdziesz w: <a href="/guide">Concertalis</a>.</p>` — no space
before the full stop, and the label is still escaped in HTML context. The
fields come from the `translation.Part` sequence in the application's view
model (`Before`, link `Text`, `After`), not from HTML in the catalog.

**Limit of Libretto v0.2.0 for free-form parts.** The same probe compiled a
`@for part in page.LinkParts` / `@if part.Arg == "guide"` template over an
arbitrary slice. Its rendered output was
`"<p>Szczegóły znajdziesz w: \n<a href=\"/guide\">Concertalis</a>\n.\n</p>\n"`:
Libretto's line-based directives keep the newline after each element line as
text, and a one-line inline directive form did not parse. For a link shaped
like `before {guide} after`, the structured one-line view model above is the
right Libretto form; for a genuinely arbitrary number of independently wrapped
arguments in one sentence, Libretto v0.2.0 has no clean whitespace-free loop,
so the application should use `html/template` (which has the loop above) or
split the sentence into fixed-shape fields. This is a limit of Libretto
v0.2.0, not of `translation`; the template still owns all escaping.

**Right-to-left text and direction-changing characters.** `translation`
preserves all Unicode code points in logical order. It does not run the Unicode
Bidirectional Algorithm, does not insert isolate controls around arguments and
does not silently strip bidi controls (they can be meaningful in user text).
Templates and applications set `lang`/`dir` (the example sets `dir="auto"` and
the negotiated `lang`) or `dir="rtl"` on RTL pages. For mixed-direction
untrusted arguments an application should wrap each argument with Unicode
isolate controls U+2068 (FSI) / U+2069 (PDI), or reject/strip direction
override controls (U+202A–U+202E, U+2066–U+2069) according to its policy; a
future optional helper may provide isolation, but it is not hidden automatic
behaviour in v0.1.0.

### 12. Typed keys: plain strings, optional constants, honest static checks

Keys in the runtime API are `string`s. Catalogs validate key syntax, duplicates
and structure at load. `validator` already exposes `validator.MessageKey`
constants (which are strings), `forms.Error.Key` is a `string`, and
`forms.TranslateFunc` takes a `string`; keeping `translation` on `string` makes
every adapter a direct call with no conversion wrapper. Applications may, and
should, define constants (`const keyGreeting = "app.greeting"`) or generate
constants from the default catalog; generated functions/types are not part of
v0.1.0.

Key acceptance matches component keys: any non-empty UTF-8 string up to 128
bytes without control characters is valid, so `validator.MessageKey` values
such as `a.passwordMismatch`, `a.password-mismatch`, `SIGNUP_TAKEN` and `a.1st`
can be catalog keys directly.

What can be checked before running:

- `Load` checks every catalog key, duplicate, UTF-8 byte, JSON field, message
  syntax, placeholder name syntax, selector branch, `other` presence and
  category spelling. A valid CLDR category that is missing or unused is not a
  load error.
- `Check()` in `go test` is the one static catalog check: it reports
  `MissingTranslation` (every default key absent from another catalog),
  `MissingPluralForm` and `UnusedPluralForm` in one sorted slice. It reports
  missing keys, not extra keys; extra keys are allowed for forward
  compatibility. The probe's example test fails when a deliberate key gap or
  plural-form gap exists.
- The Go compiler cannot check a string key passed to `Translate` today; a
  future generator/analyzer can check literal or constant keys and, for
  catalogs, placeholder names against explicit argument maps, but keys built at
  runtime and values from requests cannot be checked statically.
- Libretto could later check translation keys and placeholder names in
  templates when the key is a literal or a resolvable constant and when the
  template's argument names are known; dynamic keys, fallback-selected plural
  branches and runtime-built argument maps remain runtime-only. This is stated
  as a future capability, not a claim about Libretto v0.2.0.

### 13. Messages of other components

Ownership is split by kind:

- `validator` owns the machine-readable keys and parameter names:
  `validator.required`, `validator.presence`, `validator.length` with params
  `min` and `max` (canonical decimal strings), `validator.range` with `min` and
  `max`, `validator.pattern` with `pattern`, `validator.enum` with repeated
  `value`, `validator.custom` and `validator.cross_field`. It ships no prose.
- `forms` v0.1.0 ships its English `defaultText` fallback for `validator.*` and
  `forms.*` when no translator/resolution supplies text. It passes
  `validator.Params` unchanged to `TranslateFunc`. The adapter therefore calls
  `tr.Lookup`, not `tr.Translate`: when an application catalog has no `forms.*`
  key, `Lookup` returns `""`, `false` and `forms` shows its proper English
  sentence (for example `Enter a valid number.` for `forms.invalid_number`)
  instead of letting `[[missing:"forms.invalid_number"]]` reach the user. If the
  application does add a `forms.invalid_number` entry, `Lookup` returns it and
  the text is localized.
- `translation` v0.1.0 ships **no built-in catalog content**. It owns the
  catalog schema, loader, message evaluator, plural data, negotiation, test
  language and static `Check`, not sentences. The application (or a product
  localization project) owns the translated text and includes the component
  keys it displays. An optional catalog-content module can be added later
  without changing this API; shipping only an English catalog inside the
  library would duplicate `forms`' fallback and imply unreviewed translations
  for every other language.

The complete catalog entry for `validator.length`, using the real parameter
names `min` and `max`, is an ordinary message in the application catalogs:

```json
"validator.length": "Use between {min} and {max} characters."
```

The Portuguese and Polish entries in the example use the same real parameter
names, e.g. `"Use entre {min} e {max} caracteres."` and
`"Użyj od {min} do {max} znaków."`. The forms adapter converts each numeric
`validator.Param` value to `translation.Int` (falling back to `Text` for a
non-numeric parameter) so `{min}` and `{max}` render canonically. If an
application wants different wording when `min` is zero it can use a plural
selector on `min` or branch in its own handler; the key and parameter names
remain those defined by `validator`.

`validator.enum` is different because it sends the same parameter name
`value` once per allowed choice, in constructor order. The adapter must not
put `validator.Params` straight into a map, which would keep only the last
`value`. Instead it collects every parameter named `value` in order and joins
them with `", "` into one `translation.Text` argument named `value`. The
application catalog entry `"validator.enum": "Choose one of: {value}."` then
renders `Choose one of: A, B, C.` for `validator.Enum(path, "A", "B", "C")`;
the example catalogs carry that entry in English, Portuguese and Polish and the
probe asserts `A, B, C` survives in order. `translation` v0.1.0 has no locale
list-formatting function, so the comma-space join is deliberately plain; an
application that wants different punctuation or a localized conjunction can
build the text itself and pass it as a `Text` argument.

### 14. Testing: `TestLanguage` and `Check`

`TestLanguage = Language("und-x-test")` is a built-in pseudo-language that
renders the **default catalog** message prefixed by `⟦key⟧ `:

```go
got := tr.Translate(translation.TestLanguage, "app.greeting", translation.Args{"name": translation.Text("Ana")})
// ⟦app.greeting⟧ Hello, Ana!
```

Any page text not surrounded by `⟦…⟧` did not pass through translation, which
makes hard-coded or untranslated strings visible in tests and on a staging
page. A missing key in the test language still returns the visible
`[[missing:"KEY"]]` marker after the prefix. The test language never needs its
own catalog file.

`Check() []Finding` is the single static catalog check for a normal Go test.
It returns a sorted copy covering all catalog review issues in one slice:
`MissingTranslation` (a default-catalog key absent from another loaded
catalog), `MissingPluralForm` (a CLDR category the catalog's language needs but
a message omits; `Form` and `Arg` identify it) and `UnusedPluralForm` (a branch
that language never selects):

```go
func TestCatalogsComplete(t *testing.T) {
    tr := loadCatalogsForTest(t)
    for _, finding := range tr.Check() {
        t.Errorf("catalog finding: %+v", finding)
    }
}
```

`Finding` has `Language`, `Key`, `Kind`, `Form` and `Arg` fields; findings sort
by language, key, kind, form and argument. It is a static catalog check, not a
runtime request check; missing translations still fall back and finally
produce `[[missing:"KEY"]]` plus `ProblemMissingKey` from `Translate`, or
`""`, `false` from `Lookup`. Missing plural forms are also only findings:
runtime falls back to `other`. Extra keys present only in a non-default catalog
are allowed for forward compatibility; `Check` does not report them.

### 15. Speed and concurrency

Prepared at startup (`Load`): every file is read and UTF-8 checked, JSON is
scanned once, every message is parsed into an immutable AST, every selector's
structure and category spelling are checked, fallback configuration is
normalized and cycle-checked, languages are sorted, and the static `Check`
findings (missing translations, missing/unused plural forms) are computed once
and sorted. The CLDR rule table is generated data and its expressions compile
once at package initialization. Nothing is parsed, regexp-matched or read from
disk during a request.

A lookup does a short fallback-chain walk (each step a map lookup plus a tiny
parent/fallback edge), a message map lookup, one pass over the parsed message
AST and a small string builder; plural selection computes exact CLDR operands
with `math/big` and checks at most the few compiled conditions for that
language. No reflection, regexp or global lock is used. In the probe on Go
1.27.5 arm64 Apple M4, `BenchmarkTranslateSimple` (one placeholder, `pt-BR`
fallback to `pt`) measured about 580 ns/op with 17 allocations,
`BenchmarkTranslatePlural` (Polish `5` in a plural) about 640 ns/op with 23
allocations, and `BenchmarkNegotiate` about 45 ns/op with 1 allocation, on a
busy machine. The probe rebuilds the fallback chain for each call; the
implementation should compute the chains of the loaded languages in `Load`. These
are indicative on that machine, not a portability promise; the implementation
must keep lookup I/O-free and lock-free.

`*Translator` is immutable after `Load`, so any number of goroutines may call
`Translate`, `TranslateContext`, `Lookup`, `Parts`, `Negotiate`, `Languages`
and `Check` concurrently. The caller must not mutate an `Args` map while a
call is reading it (ordinary Go map rules), and `Config.OnProblem`, if set,
must itself be safe for concurrent calls. `Load` may be called concurrently to
build independent translators; `Languages` and `Check` return copies. Reload
is a pointer swap in the application (section 3). The probe runs 100
goroutines with the race detector over translation, lookup, plural,
negotiation, Parts and metadata calls.

### Connecting `translation` to `forms` v0.1.0 today

`forms.TranslateFunc` has no context and no language and is fixed when
`forms.New` builds a form. A form is built once and may serve requests in many
languages, so a closure reading a mutable/global language would race or show
another request's language. The honest v0.1.0 connection is **one immutable
form per loaded language, built at startup**:

```go
formsByLang := make(map[translation.Language]*forms.Form[Signup], len(tr.Languages()))
for _, lang := range tr.Languages() {
    lang := lang
    formsByLang[lang] = mustForm(tr, lang) // Config.Translate wraps tr.Lookup(lang, key, args)
}
// In the handler, after negotiation:
lang := tr.Negotiate(r.Header.Get("Accept-Language"), ...)
state, err := formsByLang[lang].Read(r)
```

The adapter converts each `validator.Param` into `Args` (numeric values through
`translation.Int`, others through `translation.Text`, and repeated `value`
parameters collected in order and joined for `validator.enum`) and calls
`tr.Lookup(lang, key, args)`. A missing key returns `""`, so `forms` shows its
own sentence; a present key returns the localized text. `forms.Form` is
immutable and safe for concurrent requests, so this costs one small form per
language and no locks per request. The form labels (`form.email`,
`form.age`, `form.submit`) are translated from the catalogs, and the handler
uses `forms.State.Valid` (which includes field errors) to choose HTTP 422,
rather than looping over fields or relying on `State.HasErrors`, whose v0.1.0
value covers only form-level errors. It checks the error returned by both
`form.Read` and `form.Blank` before using the state. The complete example below
compiles and tests this exact pattern with published `forms` v0.1.0.

A second today-only option is to leave `Config.Translate` nil and translate
`forms.Error.Key`/`Params` in the request's view model using the negotiated
language (the `forms` guide exposes `Error.Key` and `Error.Params` for
template-side translation); that shares one form but does not translate
`RequestError` messages unless the handler resolves `RequestError.Key` itself.
The per-language map is shown because it exercises the intended callback.

**Smallest future change to `forms`:** add an optional
`TranslateContext func(context.Context, string, validator.Params) string` to
`forms.Config[T]` (or a `Translator` interface with a context-aware method),
have `Form.Read` call it with `req.Context()` before `Translate`, and add a
context-aware state entry point for `Blank`/`AddError` (or pass
`context.Background()` there). Keep `TranslateFunc` unchanged for
compatibility. This is described here only; `forms` is not modified by this
change.

### What the intelligence graph can read without running the application

`translation` exports **no descriptors and no intelligence graph node kinds in
v0.1.0**. The `intelligence` schema has `translation key` and `message` node
kinds, but no consumer asks `translation` for descriptors yet, and v0.1.0 does
not ship an unused `Descriptor` API. A future descriptor can project key and
message facts into those kinds once a consumer exists.

Without running an application, a static reader can read the facts that are
literally present in source and catalog files:

- catalog JSON files (or embedded catalog files) as data: schema version,
  language tag, message keys, message strings, placeholder names, selector
  kinds, exact values and branch categories;
- literal `Language` constants, `Config.Default`, literal `Config.Fallbacks`
  keys/targets, literal keys passed to `Translate`/`Lookup`/`Parts`, and literal
  `Text`/`Int`/`Decimal` arguments when written inline;
- catalog-to-catalog key gaps and missing/unused plural forms if it parses the
  same files; a static checker that reuses the parser and `Check` logic can
  report the same load errors and findings without executing the application.

It cannot know, without running: the negotiated language (it depends on
headers, URL, cookie, profile and loaded catalogs), request arguments, values
from a database or user input, dynamically constructed keys/languages, which
plural branch a runtime count selects, application-formatted number/date
strings, or whether an `OnProblem` callback logs a runtime warning. The graph
must never present those runtime facts as statically proven, and a static
reader must not claim a catalog was accepted by `Load` unless it ran the same
validation.

## Public API

Package `translation`, module `github.com/concertalis/translation`. Every
exported identifier in v0.1.0 is listed here.

```go
package translation

const (
    MaxLanguageBytes        = 64
    MaxAcceptLanguageBytes  = 2048
    MaxAcceptLanguageRanges = 16
    MaxDecimalBytes         = 64
    CLDRVersion             = "49"
    TestLanguage Language   = "und-x-test"
)

var (
    ErrInvalidLanguage    = errors.New("translation: invalid language tag")
    ErrInvalidConfig      = errors.New("translation: invalid configuration")
    ErrInvalidCatalog     = errors.New("translation: invalid catalog")
    ErrInvalidUTF8        = fmt.Errorf("%w: invalid UTF-8", ErrInvalidCatalog)
    ErrDuplicateKey       = fmt.Errorf("%w: duplicate key", ErrInvalidCatalog)
    ErrUnknownField       = fmt.Errorf("%w: unknown field", ErrInvalidCatalog)
    ErrDuplicateCatalog   = errors.New("translation: duplicate catalog language")
    ErrInvalidArgument    = errors.New("translation: invalid argument")
    ErrInvalidMessage     = errors.New("translation: invalid message")
)

type Language string
func ParseLanguage(raw string) (Language, error)
func (l Language) String() string

func WithLanguage(ctx context.Context, lang Language) context.Context
func LanguageFromContext(ctx context.Context) (Language, bool)

type Arg struct{ /* unexported fields */ }
type Args map[string]Arg
func Text(value string) Arg
func Int(value int64) Arg
func Decimal(value string) (Arg, error)

type ProblemKind string
const (
    ProblemMissingKey          ProblemKind = "missing_key"
    ProblemMissingArg          ProblemKind = "missing_arg"
    ProblemWrongType           ProblemKind = "wrong_type"
    ProblemUnsupportedLanguage ProblemKind = "unsupported_language"
    ProblemEmptyOutput         ProblemKind = "empty_output"
)
type Problem struct {
    Kind     ProblemKind
    Language Language
    Key      string
    Arg      string
    Detail   string
}

type Config struct {
    Default   Language
    Fallbacks map[Language]Language
    OnProblem func(Problem)
}

type Part struct {
    Text string
    Arg  string
}

type FindingKind string
const (
    MissingTranslation FindingKind = "missing_translation"
    MissingPluralForm  FindingKind = "missing_plural_form"
    UnusedPluralForm   FindingKind = "unused_plural_form"
)
type Finding struct {
    Language Language
    Key      string
    Kind     FindingKind
    Form     string
    Arg      string
}

type Translator struct{ /* unexported fields */ }
func Load(fsys fs.FS, cfg Config) (*Translator, error)
func (t *Translator) Translate(lang Language, key string, args Args) string
func (t *Translator) TranslateContext(ctx context.Context, key string, args Args) string
func (t *Translator) Lookup(lang Language, key string, args Args) (string, bool)
func (t *Translator) Parts(lang Language, key string, args Args) []Part
func (t *Translator) Negotiate(acceptLanguage string, preferred ...Language) Language
func (t *Translator) Languages() []Language
func (t *Translator) Check() []Finding

type CatalogError struct {
    File   string
    Line   int
    Column int
    Key    string
    Err    error
}
func (e *CatalogError) Error() string
func (e *CatalogError) Unwrap() error
```

`Load` returns errors that wrap `ErrInvalidConfig`, `ErrDuplicateCatalog` or a
`*CatalogError` whose `Err` wraps one of `ErrInvalidCatalog`, `ErrInvalidUTF8`,
`ErrDuplicateKey`, `ErrUnknownField` or `ErrInvalidMessage`. `Decimal` returns
an error wrapping `ErrInvalidArgument`. `ParseLanguage` returns an error
wrapping `ErrInvalidLanguage`. Runtime problems are `Problem` values, not
returned errors. `Lookup` returns `("", false)` for an absent key without a
`ProblemMissingKey`; `Check` returns catalog review `Finding` values, not
errors.

## Complete example

The probe module (`github.com/concertalis/translation`, with a separate
`example` module using published `forms` v0.1.0 and `validator` v0.2.0)
implements the example below and tests it with `httptest`.

### `example/catalogs/en.json`

```json
{
  "schema": "concertalis.translation/v1",
  "language": "en",
  "messages": {
    "app.greeting": "Hello, {name}!",
    "app.inbox": "{count, plural, =0 {No messages} one {# message} other {# messages}}",
    "app.place": "{place, ordinal, one {#st} two {#nd} few {#rd} other {#th}} place",
    "app.you": "You finished in {place}.",
    "docs.read": "Read the {guide} for details.",
    "form.email": "Email address",
    "form.age": "Age",
    "form.submit": "Submit",
    "validator.required": "This field is required.",
    "validator.presence": "This field is required.",
    "validator.length": "Use between {min} and {max} characters.",
    "validator.enum": "Choose one of: {value}."
  }
}
```

### `example/catalogs/pt.json`

```json
{
  "schema": "concertalis.translation/v1",
  "language": "pt",
  "messages": {
    "app.greeting": "Olá, {name}!",
    "app.inbox": "{count, plural, =0 {Nenhuma mensagem} one {# mensagem} many {# mensagens} other {# mensagens}}",
    "app.place": "{place, ordinal, other {#.º}} lugar",
    "app.you": "Você terminou em {place}.",
    "docs.read": "Leia o {guide} para mais detalhes.",
    "form.email": "Endereço de e-mail",
    "form.age": "Idade",
    "form.submit": "Enviar",
    "validator.required": "Este campo é obrigatório.",
    "validator.presence": "Este campo é obrigatório.",
    "validator.length": "Use entre {min} e {max} caracteres.",
    "validator.enum": "Escolha uma opção: {value}."
  }
}
```

### `example/catalogs/pl.json`

```json
{
  "schema": "concertalis.translation/v1",
  "language": "pl",
  "messages": {
    "app.greeting": "Cześć, {name}!",
    "app.inbox": "{count, plural, =0 {Brak wiadomości} one {# wiadomość} few {# wiadomości} many {# wiadomości} other {# wiadomości}}",
    "app.place": "{place, ordinal, other {#.}} miejsce",
    "app.you": "Zająłeś {place}.",
    "docs.read": "Szczegóły znajdziesz w: {guide}.",
    "form.email": "Adres e-mail",
    "form.age": "Wiek",
    "form.submit": "Wyślij",
    "validator.required": "To pole jest wymagane.",
    "validator.presence": "To pole jest wymagane.",
    "validator.length": "Użyj od {min} do {max} znaków.",
    "validator.enum": "Wybierz jedną z opcji: {value}."
  }
}
```

### `example/main.go`

```go
package main

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/concertalis/forms"
	"github.com/concertalis/translation"
	"github.com/concertalis/validator"
)

//go:embed catalogs/*.json
var embeddedCatalogs embed.FS

type Signup struct {
	Email string
	Age   int
}

func signupSchema() *validator.Schema[Signup] {
	schema := validator.NewSchema[Signup]("signup")
	_ = schema.Add(
		validator.Bind(validator.Required[string]("email"), func(u Signup) validator.Field[string] {
			return forms.Value(u.Email)
		}),
		validator.Bind(validator.Length[string]("email", 3, 12), func(u Signup) validator.Field[string] {
			return forms.Value(u.Email)
		}),
	)
	return schema
}

// paramsToArgs keeps validator.enum's repeated value parameters in order and
// joins them into one display argument: "A, B, C".
func paramsToArgs(params validator.Params) translation.Args {
	args := make(translation.Args, len(params))
	var values []string
	for _, p := range params {
		if p.Name == "value" {
			values = append(values, p.Value)
			continue
		}
		if n, err := strconv.ParseInt(p.Value, 10, 64); err == nil {
			args[p.Name] = translation.Int(n)
		} else {
			args[p.Name] = translation.Text(p.Value)
		}
	}
	if len(values) > 0 {
		args["value"] = translation.Text(strings.Join(values, ", "))
	}
	return args
}

// formsTranslator adapts a language-bound translator to forms.TranslateFunc.
// forms v0.1.0 supplies no context, so one form is built per language. Lookup
// returns "" for a key no catalog has, letting forms show its own English text
// instead of a missing marker.
func formsTranslator(tr *translation.Translator, lang translation.Language) forms.TranslateFunc {
	return func(key string, params validator.Params) string {
		text, _ := tr.Lookup(lang, key, paramsToArgs(params))
		return text
	}
}

type App struct {
	tr       *translation.Translator
	forms    map[translation.Language]*forms.Form[Signup]
	template *template.Template
}

type pageData struct {
	Lang         translation.Language
	Greeting     string
	Inbox        string
	Place        string
	LinkParts    []translation.Part
	LabelEmail   string
	LabelAge     string
	LabelSubmit  string
	FormValue    string
	FieldInvalid bool
	FieldError   string
	AgeValue     string
	AgeInvalid   bool
	AgeError     string
	Submitted    bool
	Valid        bool
}

func newApp(tr *translation.Translator) (*App, error) {
	app := &App{
		tr:    tr,
		forms: make(map[translation.Language]*forms.Form[Signup]),
	}
	for _, lang := range tr.Languages() {
		form, err := forms.New(forms.Config[Signup]{
			ID:        "signup",
			Action:    "/?lang=" + string(lang),
			CSRF:      forms.CSRFNone,
			Schema:    signupSchema(),
			Translate: formsTranslator(tr, lang),
		},
			forms.Email("email", tr.Translate(lang, "form.email", nil), func(u *Signup) *string { return &u.Email }),
			forms.Number("age", tr.Translate(lang, "form.age", nil), func(u *Signup) *int { return &u.Age }),
		)
		if err != nil {
			return nil, err
		}
		app.forms[lang] = form
	}
	app.template = template.Must(template.New("page").Parse(pageTemplate))
	return app, nil
}

func (a *App) pageData(r *http.Request, lang translation.Language, state *forms.State[Signup], submitted bool) pageData {
	name := r.URL.Query().Get("name")
	if name == "" {
		name = "Ana"
	}
	count := 3
	if raw := r.URL.Query().Get("n"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			count = parsed
		}
	}
	place := 2
	if raw := r.URL.Query().Get("p"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			place = parsed
		}
	}
	data := pageData{
		Lang:        lang,
		Greeting:    a.tr.Translate(lang, "app.greeting", translation.Args{"name": translation.Text(name)}),
		Inbox:       a.tr.Translate(lang, "app.inbox", translation.Args{"count": translation.Int(int64(count))}),
		Place:       a.tr.Translate(lang, "app.place", translation.Args{"place": translation.Int(int64(place))}),
		LinkParts:   a.tr.Parts(lang, "docs.read", translation.Args{"guide": translation.Text("Concertalis")}),
		LabelEmail:  a.tr.Translate(lang, "form.email", nil),
		LabelAge:    a.tr.Translate(lang, "form.age", nil),
		LabelSubmit: a.tr.Translate(lang, "form.submit", nil),
		Submitted:   submitted,
		Valid:       state.Valid,
	}
	for _, field := range state.Fields {
		switch field.Name {
		case "email":
			data.FormValue = field.Value
			data.FieldInvalid = field.Invalid
			if len(field.Errors) > 0 {
				data.FieldError = field.Errors[0].Message
			}
		case "age":
			data.AgeValue = field.Value
			data.AgeInvalid = field.Invalid
			if len(field.Errors) > 0 {
				data.AgeError = field.Errors[0].Message
			}
		}
	}
	return data
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	lang := a.tr.Negotiate(r.Header.Get("Accept-Language"), translation.Language(r.URL.Query().Get("lang")))
	w.Header().Set("Vary", "Accept-Language")
	w.Header().Set("Content-Language", string(lang))
	form := a.forms[lang]
	if form == nil {
		form = a.forms[a.tr.Languages()[0]]
	}
	var state *forms.State[Signup]
	submitted := false
	status := http.StatusOK
	if r.Method == http.MethodPost {
		submitted = true
		var err error
		state, err = form.Read(r)
		if err != nil {
			http.Error(w, translationError(a.tr, lang, err), forms.StatusOf(err))
			return
		}
		if !state.Valid {
			status = http.StatusUnprocessableEntity
		}
	} else {
		var err error
		state, err = form.Blank()
		if err != nil {
			http.Error(w, translationError(a.tr, lang, err), forms.StatusOf(err))
			return
		}
	}
	defer func() {
		if state != nil {
			_ = state.Close()
		}
	}()
	data := a.pageData(r, lang, state, submitted)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = a.template.Execute(w, data)
}

func translationError(tr *translation.Translator, lang translation.Language, err error) string {
	if reqErr, ok := err.(*forms.RequestError); ok && reqErr.Key != "" {
		if text, ok := tr.Lookup(lang, reqErr.Key, nil); ok {
			return text
		}
	}
	return "The form could not be read."
}

const pageTemplate = `<!doctype html>
<html lang="{{.Lang}}" dir="auto">
<head><meta charset="utf-8"><title>{{.Greeting}}</title></head>
<body>
<p>{{.Greeting}}</p>
<p>{{.Inbox}}</p>
<p>{{.Place}}</p>
<p>{{range .LinkParts}}{{if eq .Arg "guide"}}<a href="/guide">{{.Text}}</a>{{else}}{{.Text}}{{end}}{{end}}</p>
<form method="post" action="/?lang={{.Lang}}">
<label for="email">{{.LabelEmail}}</label>
<input id="email" name="email" value="{{.FormValue}}" aria-invalid="{{.FieldInvalid}}">
{{if .FieldError}}<p class="error">{{.FieldError}}</p>{{end}}
<label for="age">{{.LabelAge}}</label>
<input id="age" name="age" value="{{.AgeValue}}" aria-invalid="{{.AgeInvalid}}">
{{if .AgeError}}<p class="error">{{.AgeError}}</p>{{end}}
<button type="submit">{{.LabelSubmit}}</button>
</form>
</body>
</html>
`

func main() {
	sub, err := fs.Sub(embeddedCatalogs, "catalogs")
	if err != nil {
		panic(err)
	}
	tr, err := translation.Load(sub, translation.Config{
		Default:   "en",
		OnProblem: func(p translation.Problem) { fmt.Printf("translation problem: %+v\n", p) },
	})
	if err != nil {
		panic(err)
	}
	app, err := newApp(tr)
	if err != nil {
		panic(err)
	}
	server := &http.Server{Addr: "127.0.0.1:8080", Handler: app, ReadHeaderTimeout: 5 * time.Second}
	fmt.Println("open http://127.0.0.1:8080/?lang=pl")
	if err := server.ListenAndServe(); err != nil {
		panic(err)
	}
}
```
The probe's complete-catalog test uses `Check` for the real example catalogs and
a deliberate gap:

```go
func TestCompleteCatalogsHaveNoFindings(t *testing.T) {
    tr := loadExampleCatalogs(t)
    if findings := tr.Check(); len(findings) != 0 {
        t.Fatalf("catalog findings: %+v", findings)
    }
}

func TestGapIsReported(t *testing.T) {
    tr := loadGappedCatalogs(t) // pt lacks one default key
    findings := tr.Check()
    if len(findings) != 1 || findings[0].Language != "pt" ||
        findings[0].Key != "app.extra" || findings[0].Kind != MissingTranslation {
        t.Fatalf("Check = %+v", findings)
    }
}
```

The probe intentionally injects the gap (`pt` lacks one default key) and asserts
that `Check` returns exactly that finding; the example's real English,
Portuguese and Polish catalogs are complete with no findings. It also sends:

- English `Accept-Language: en-US,en;q=0.9` -> `Hello, Ana!`, `2 messages`,
  `21st place`, label `Email address`;
- `Accept-Language: pt-BR,pt;q=0.9,en;q=0.5` -> `Olá, Ana!`, `2 mensagens`,
  `1.º lugar`, label `Endereço de e-mail` (the `pt-BR` automatic fallback);
- `Accept-Language: pl` -> `Cześć, Ana!`, `5 wiadomości`, `3. miejsce`, label
  `Adres e-mail`;
- `?lang=pt` with English header -> Portuguese, and a 3,000-byte hostile header
  -> default English;
- a POST with `email=ab` -> HTTP 422 (decided by `forms.State.Valid`) and the
  translated `validator.length` message (`Use between 3 and 12 characters.`,
  `Use entre 3 e 12 caracteres.`, `Użyj od 3 do 12 znaków.`) with
  `aria-invalid="true"`;
- a POST with a valid email and `age=abc` in each of `en`, `pt`, `pl` -> HTTP
  422, forms' own `Enter a valid number.` fallback (because `forms.invalid_number`
  is a key only `forms` knows and the adapter's `Lookup` returns `""`), no
  `[[missing:` marker anywhere (missing-key markers quote the key with `%q`),
  and the translated `Age`/`Idade`/`Wiek` label;
- a valid POST with `email=ana@x.co` and `age=30` -> HTTP 200 with no error and
  translated labels;
- `validator.enum` parameters `value=A`, `value=B`, `value=C` -> `Choose one
  of: A, B, C.` / `Escolha uma opção: A, B, C.` / `Wybierz jedną z opcji: A, B,
  C.` in order;
- `name=<b>{count}</b>` -> escaped literal `&lt;b&gt;{count}&lt;/b&gt;` and no
  markup execution;
- `TestLanguage` -> `⟦app.greeting⟧ Hello, Ana!`;
- 100 goroutines with `-race` over translation, lookup, plurals, negotiation,
  `Parts` and `Check` calls.

## What `translation` does not do

- No number, date, time, currency, percentage, measurement or list formatting,
  and no compact-decimal notation (`1c6`) input.
- No HTML, templates, escaping or sanitizing; templates do that at output.
  No trusted markup or rich text in catalogs.
- No nested selectors, plural offsets, range selectors, exact fractional
  selectors or custom formatter functions in v0.1.0.
- No loading from HTTP, databases, remote services, watches or files that change
  underneath a running translator; no in-place reload API; no hidden I/O.
- No global current language, global catalog, locale detection or cookie/URL/
  profile reading; the application passes choices to `Negotiate`.
- No built-in sentences or translations for `validator`, `forms` or the
  application; it ships the catalog contract and test checks, not prose.
- No IANA tag registry validation, grandfathered tags, BCP 47 variants or
  extension subtags beyond private use, and no `x/text` number formatting.
- No runtime translation service, machine translation, plural rule authoring
  UI, translator workflow tooling, or telemetry.
- No intelligence descriptors or graph node projection in v0.1.0.

## Tests the implementation must have

1. **Dependencies and licence:** `go list -m all` shows only the root module;
   root package imports only the standard library; generated plural and
   likely-script tables are checked against the pinned CLDR inputs (225
   cardinal/109 ordinal languages; 1030 non-Latn language-script and 121
   differing region-script entries; generated sizes match) and generator output
   is deterministic; no CLDR rule expression fails compilation; sample rules
   from every operand and relation shape pass; `third_party/unicode/LICENSE`
   contains the Unicode License V3 text and `third_party/unicode/NOTICE` names
   CLDR 49.0.0, all three source URLs, their SHA-256 digests and the pin date;
   generated headers name CLDR 49.0.0 and the source files.
2. **Catalog format:** valid catalogs for each language load; exact tests for
   duplicate key, unknown field, missing/wrong fields, invalid UTF-8, bad JSON,
   control characters, bad escapes, bad keys, trailing data, a duplicate
   catalog language, missing default and no catalogs; exact file/line/column/key
   assertions for each failure; `errors.Is`/`errors.As` checks for every
   sentinel and `*CatalogError`; keys `a.passwordMismatch`,
   `a.password-mismatch`, `SIGNUP_TAKEN` and `a.1st` load and translate;
   control-character and over-128-byte keys are rejected.
3. **Loading:** `embed` via `//go:embed` + `fs.Sub` loads; `Load` returns all
   structural errors at startup; `Translate`/`Lookup`/`Parts` perform no I/O; a
   new `Translator` built from changed catalogs can be swapped by the
   application while old snapshots stay usable; no lazy parse; `Check` findings
   are computed once.
4. **Message syntax:** named arguments reorder and repeat; literal `\{`, `\}`,
   `\\`; unescaped braces, bad escapes, empty branches/messages, nested
   selectors, duplicate selectors, unknown category such as `ohter`, missing
   `other` for `plural`, `ordinal` or `select`, and malformed expressions fail
   at load with positions; plain `#` outside a plural branch is literal;
   translator reordering works in branch bodies.
5. **Plurals:** CLDR 49 categories for English, Polish, Arabic, French (including
   `1000000 -> many`), Portuguese, German and ordinals; `1` vs `1.0`, `1.00`,
   `1.5`, `3.5` around `n` ranges; exact `=0`/`=1` including trailing zero
   decimals; negative values; a French/Portuguese catalog with only `one` and
   `other` loads and renders `other` at 1,000,000; an unused category loads and
   is never selected; `Check` reports missing and unused forms with language,
   key, kind, form and argument; unknown language only selects `other`; catalog
   language, not requested tag, chooses plural rules on fallback; missing
   `other` still fails load.
6. **Formatting boundary:** `Int` and `Decimal` display raw digits; German
   `Decimal("1234.5")` renders `1234.5`; a `Text("1.234,5")` display argument
   renders as supplied; `#` preserves visible fraction and sign; `Decimal`
   rejects leading integer zeros (`007`, `00`, `00.5`) and inputs over
   `MaxDecimalBytes`, and an invalid 300,000-digit input produces a bounded,
   abbreviated error rather than repeating the input.
7. **Languages:** normalization of `pt_BR`, `pt-br`, `PT_br`, script/region
   case, private/unknown tags; invalid tags bounded/refused; strict
   `ParseLanguage`/catalog names reject variants/extensions; automatic parent
   fallback follows the CLDR 49 likely-script rule (never drops Hant to Hans or
   Latn to Cyrl): `zh-Hans-CN -> zh`, `zh-Hans -> zh`, `zh-Hant-TW -> zh-Hant`,
   `zh-TW`/`zh-HK`/`zh-MO` do not become `zh` and find a loaded `zh-Hant`
   without configuration, `sr-Cyrl -> sr`, `sr-Latn` and `sr-Latn-RS` do not
   become `sr`, `sr-ME -> sr-Latn`; a catalog named `zh-Hans`, `sr-Cyrl` or `uz-Latn` serves
   `zh-CN` and `zh`, `sr-RS` and `sr`, and `uz`; `pt-BR`/`pt-AO -> pt`, `en-GB -> en` and
   unknown languages behave as before; configured fallback wins over every
   likely-script edge; independent `nb`/`no`; configured edge before parent;
   cycle/self/duplicate/default-key configuration errors; chain termination;
   duplicate catalog rejection; missing default catalog rejection.
8. **Missing things:** every row of the section 8 table, including visible
   markers, exact `Problem` fields/kind, deduplication of repeated missing-arg
   problems, extra args ignored, `Text("")` empty-output marker, unsupported
   language falling back to default, `Decimal` returning `ErrInvalidArgument`,
   and no panic or empty result for any missing input; key portions of
   `[[missing:"KEY"]]` and `[[empty:"KEY"]]` use `%q`, so a runtime key with
   a newline renders the escaped quoted form with no real line break; `Lookup`
   returns `"", false` for an absent key without `ProblemMissingKey`, returns
   found text with `true`, and reports inside-message problems and empty output.
9. **Request language:** preferred order (URL, cookie, profile) before header;
   q ordering/tie stability; malformed tags/tokens/q; header ranges truncate
   variants/extensions after the understood prefix (`de-CH-1996 -> de-CH` or
   `de` with only `de` loaded, `pt-BR-u-ca-gregory -> pt-BR`), while strict
   `ParseLanguage` and catalog names reject them; `q=0` excludes a range and
   its longer tags (`en` covers `en-GB`) unless the header names a longer tag
   positively (`en;q=0, en-GB` chooses `en-GB`); wildcard picks the default
   when allowed and otherwise the first loaded non-excluded language;
   `en;q=0, *` with `en` and `pt` chooses `pt`; with `en`, `en-GB` and `pt`
   chooses `pt`; all excluded returns the default; oversized header ignored;
   range cap; tag length cap; always returns a loaded language and never
   panics; `Vary`/`Content-Language` behavior is documented in the example and
   tests assert the example sets them.
10. **Transport:** explicit language and context language agree; explicit wins;
    absent context language uses default; nil context is safe; unexported key
    has no global mutable state; context helper does not leak across requests.
11. **Safety:** argument containing `{name}`, `}`, `<b>`, quotes or URL text is
    literal and not reparsed; `Parts` marks argument names; html/template and
    Libretto examples escape text; the Libretto v0.2.0 compiled view-model
    output is exactly
    `<p>Szczegóły znajdziesz w: <a href="/guide">Concertalis</a>.</p>` with no
    space before the full stop, and its free-part loop whitespace limit is
    documented; no argument or catalog is marked `template.HTML`; RTL text and
    bidi controls pass through unchanged; no automatic bidi mutation; direction
    documentation is accurate.
12. **Typed keys:** key rule accepts all validator-accepted examples and rejects
    control characters and over-long keys; constants can be used directly;
    `Check` covers missing keys and missing/unused plural forms; implementation
    documentation states what static checking cannot prove.
13. **Component messages:** `validator.length` entry uses real `min`/`max`
    params; adapter converts numeric params and collects repeated
    `validator.enum` `value` params in order into `"A, B, C"`; example catalogs
    include `validator.required`/`validator.presence`/`validator.length`/
    `validator.enum` and translated form labels; a key only `forms` knows
    (`forms.invalid_number`) returns `""` from the adapter and shows forms'
    own English sentence in all three languages without a missing marker;
    package ships no built-in catalog content; `Translate` missing key produces
    the documented marker while `Lookup` returns `false`.
14. **Testing aid:** `TestLanguage` prefixes every message with `⟦key⟧ ` and
    preserves `[[missing:"KEY"]]`; `Check` detects a deliberate key gap, a
    missing plural form and an unused plural form, sorted and copied; example
    tests for complete catalogs fail when a gap exists.
15. **Speed and concurrency:** benchmarks keep lookup allocation counts sane and
    no I/O/lock; 100 goroutines under `-race` with read-only translator,
    concurrent problem reporting behind a safe callback, `Negotiate`, `Lookup`,
    `Parts`, `Languages`, `Check`; no mutation of translator by any method.
    Reload-by-swap test under `-race`.
16. **`forms` integration:** published `forms` v0.1.0 example builds one form
    per loaded language, negotiates language, resolves `validator.length`
    errors in English/Portuguese/Polish, shows `Enter a valid number.` for an
    invalid number in all three languages, translates field labels, uses
    `State.Valid` for HTTP 422, checks the errors from both `form.Read` and
    `form.Blank` before using state, joins enum params in order and returns 422
    with escaped field errors; confirm no change was made in `forms` or
    `validator`.

## Validation

The API above and the complete example were implemented in a temporary probe
module outside the repository with Go 1.27.5, `GOWORK=off`, and a separate
example module using published `forms` v0.1.0 and `validator` v0.2.0. Both
modules pass `go test -race ./...`, `go vet ./...` and the example server answers on
`127.0.0.1:8080` with `go run .`.
The example tests exercise three languages, labels, number parsing fallback,
valid/invalid submissions, enum ordering, fallback, decimals, broken catalogs,
missing keys, missing arguments, hostile headers and 100 goroutines under
`-race`. The probe was not committed.

For the behavioural changes in this design, the tests were run before the code
change and failed for the earlier behaviour: `TestLikelyScriptNegotiation`
(`zh-Hans-CN` chose `en`, `zh-TW` chose `zh`, `sr-Cyrl` chose `en`, `sr-ME`
chose `sr`), `TestHeaderVariantAndExtension` (`de-CH-1996`, `de-1996` and
`pt-BR-u-ca-gregory` chose `en`), `TestNegotiateExclusionCoversLongerTags`
(`en;q=0, *` with `en`, `en-GB` and `pt` chose `en-GB`) and
`TestMissingKeyMarkerQuotesKey` (the marker contained a real line break). After
the changes those tests pass, along with the existing tests for `Lookup`,
`Check`, plural gaps, component keys, scripts and decimal limits.

The probe corrected details from the earlier sketch:

- CLDR 49 rules for French, Portuguese, Spanish, Catalan and Italian use the `e`
  operand and a `many` category at 1,000,000; the evaluator carries `e`
  (zero for ordinary decimals). Missing `many` no longer stops an application:
  the one/other catalog renders its `other` branch at 1,000,000 and `Check`
  reports the gap.
- In `n % m = a..b`, a non-integer `n` such as `3.5` must not match the integer
  range `3..10`; the corrected rule requires zero fractional digits for
  membership in an `n` range, then applies `!=` negation correctly.
- The Libretto v0.2.0 example module compiled the one-line view-model template
  and rendered the exact expected HTML; the free-part loop rendered extra
  newlines as described in section 11.
- The CLDR 49 source files were fetched from the raw.githubusercontent.com
  `unicode-org/cldr-json` `49.0.0` tag on 2026-12-27; each URL returned HTTP
  200, and SHA-256 digests are recorded in section 1 and the planned `NOTICE`.
- The likely-script generator reduced 7868 `likelySubtags.json` entries
  (222,356 bytes) to 1030 non-Latn languages and 121 differing regions
  (19,532 bytes of Go); `zh-TW` reaches a loaded `zh-Hant`, while `pt-BR`,
  `pt-AO`, `en-GB`, `sr-Latn-RS` and unknown tags keep their earlier results.
- The example handler checks the error returned by `form.Blank()` (as well as
  `form.Read`) and closes only a non-nil state.

An earlier `golang.org/x/text` v0.44.0 probe recorded `CLDRVersion 32`; French
`1000000` -> `other`; English `1` vs `1.0` different; `pt-BR` match index 1 tag
`pt-u-rg-brzzzz`; `pt-AO` index 2 tag `pt-PT-u-rg-aozzzz`;
`ParseAcceptLanguage("garbage!!")` error; and the module sizes/binary delta in
section 1. That temporary folder was removed after its results were recorded.
The Unicode License V3 text was checked at
`https://www.unicode.org/license.txt` on 2026-12-27.

## Consequences

- Applications embed catalogs and call `Load` once; translation is immutable,
  allocation-bounded and safe for concurrent requests. Reload is an explicit
  pointer swap, not a hidden lock inside the library.
- Catalogs are strict about structure at build/startup: duplicate keys, unknown
  fields, invalid UTF-8, broken messages, missing `other` and unknown category
  words carry file and exact source position and stop `Load`. Missing and unused
  CLDR plural forms do not stop the application; runtime falls back to `other`
  and `Check()` reports them for `go test`, including missing translations. A
  CLDR data update adding or removing a form therefore cannot prevent startup.
- `Lookup` gives fallback-aware callers a clean absence answer; the `forms`
  adapter returns `""` for keys only forms owns, so forms' own English sentence
  appears instead of a missing marker, while `Translate` still guarantees
  visible markers for callers with no fallback.
- Keys accept every `validator` message key (including mixed case, hyphens,
  leading-digit segments and underscores), bounded and without control
  characters for safe diagnostics; visible missing/empty markers print the key
  portion with `%q` so runtime keys cannot inject line breaks.
- Language fallback follows the CLDR 49 likely-script facts: `zh-Hans-CN`
  still reaches `zh`, `zh-CN` finds a catalog named `zh-Hans`, a loaded `zh-Hant` is found for `zh-TW`, `zh-HK` and
  `zh-MO`, and `zh-TW` never falls into simplified `zh`; `sr-Cyrl` reaches
  `sr`, while `sr-Latn`, `sr-Latn-RS` and `sr-ME` do not. `nb` and `no` remain
  independent. `Accept-Language` ranges ignore variant/extension subtags after
  the understood prefix, and a `q=0` range excludes longer tags unless the
  header names one positively. Applications opt into a script drop with
  `Config.Fallbacks`.
- The root module stays dependency-free and small; current CLDR data costs
  about 51 KiB of generated Go (32,999 bytes of plural/ordinal tables plus
  19,532 bytes of likely-script data) plus `third_party/unicode/LICENSE` and
  `NOTICE` carrying the Unicode License V3 notice and source digests, while
  the CLDR version and update procedure are visible in the repository.
- Numbers, dates and money remain an application/optional-module concern;
  German `1234.5` is not reformatted unless the application formats it. Decimal
  input rejects leading zeros, is bounded to 64 bytes, and abbreviates invalid
  input in errors. This keeps v0.1.0 honest and small at the cost of more work
  for applications that display localized quantities.
- `forms` v0.1.0 works today with one immutable form per loaded language; the
  adapter uses `Lookup`, keeps repeated enum values in order, uses translated
  labels and `State.Valid`, and the example handles errors from both `Read` and
  `Blank`. A future additive context-aware callback would allow one shared
  form. Nothing in `forms` or `validator` is changed by this ADR.
- No built-in catalog content ships; component key/parameter ownership stays
  clear, while applications provide and test their own localized text.
- `Parts` gives templates a safe way to place links around named arguments
  without HTML in catalogs; the compiled Libretto view-model example puts the
  pieces on one line so no space appears before punctuation, while Libretto
  v0.2.0's line-oriented free-part loop remains a documented limit. Templates
  still own all escaping. Unicode bidi handling remains an explicit rendering
  responsibility.
- No descriptors or intelligence node projection ship until a consumer exists;
  the static reader is limited to literal catalog/configuration facts and
  cannot claim runtime negotiation, arguments, plural outcomes or validation.
