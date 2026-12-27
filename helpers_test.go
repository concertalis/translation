package translation

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

const enMessages = `{
  "schema": "concertalis.translation/v1",
  "language": "en",
  "messages": {
    "app.greeting": "Hello, {name}!",
    "app.inbox": "{count, plural, =0 {No messages} one {# message} other {# messages}}",
    "app.place": "{place, ordinal, one {#st} two {#nd} few {#rd} other {#th}}",
    "app.gender": "{gender, select, female {She replied} male {He replied} other {They replied}}",
    "app.selectref": "{g, select, other {other {g} #}}",
    "app.categories": "{count, plural, one {one} other {other}}",
    "app.braces": "Literal \\{braces\\} and {name}.",
    "app.reorder": "{second} then {first}",
    "app.only": "{name}",
    "app.multi": "{a}-{a}-{b}",
    "app.neg": "{n, plural, one {# item} other {# items}} ({n})",
    "app.hash": "# outside",
    "docs.read": "Read the {guide} for details.",
    "validator.length": "Use between {min} and {max} characters."
  }
}`

const ptMessages = `{
  "schema": "concertalis.translation/v1",
  "language": "pt",
  "messages": {
    "app.greeting": "Olá, {name}!",
    "app.inbox": "{count, plural, =0 {Nenhuma mensagem} one {# mensagem} many {# mensagens} other {# mensagens}}",
    "app.place": "{place, ordinal, other {#.º}}",
    "app.gender": "{gender, select, female {Ela respondeu} male {Ele respondeu} other {Respondeu}}",
    "app.selectref": "{g, select, other {other {g} #}}",
    "app.categories": "{count, plural, one {one} many {many} other {other}}",
    "app.braces": "Chaves \\{chaves\\} e {name}.",
    "app.reorder": "{second} depois {first}",
    "app.only": "{name}",
    "app.multi": "{a}-{a}-{b}",
    "app.neg": "{n, plural, one {# item} many {# itens} other {# itens}} ({n})",
    "app.hash": "# fora",
    "docs.read": "Leia o {guide} para mais detalhes.",
    "validator.length": "Use entre {min} e {max} caracteres."
  }
}`

//nolint:misspell // elementy is the Polish plural form of element
const plMessages = `{
  "schema": "concertalis.translation/v1",
  "language": "pl",
  "messages": {
    "app.greeting": "Cześć, {name}!",
    "app.inbox": "{count, plural, =0 {Brak wiadomości} one {# wiadomość} few {# wiadomości} many {# wiadomości} other {# wiadomości}}",
    "app.place": "{place, ordinal, other {#.}}",
    "app.gender": "{gender, select, female {Odpowiedziała} male {Odpowiedział} other {Odpowiedzieli}}",
    "app.selectref": "{g, select, other {other {g} #}}",
    "app.categories": "{count, plural, one {one} few {few} many {many} other {other}}",
    "app.braces": "Nawiasy \\{nawiasy\\} i {name}.",
    "app.reorder": "{second} potem {first}",
    "app.only": "{name}",
    "app.multi": "{a}-{a}-{b}",
    "app.neg": "{n, plural, one {# element} few {# elementy} many {# elementów} other {# elementu}} ({n})",
    "app.hash": "# poza",
    "docs.read": "Szczegóły znajdziesz w: {guide}.",
    "validator.length": "Użyj od {min} do {max} znaków."
  }
}`

func testFS() fstest.MapFS {
	return fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(enMessages)},
		"pt.json": &fstest.MapFile{Data: []byte(ptMessages)},
		"pl.json": &fstest.MapFile{Data: []byte(plMessages)},
	}
}

func catalogFS(entries map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, text := range entries {
		fsys[name+".json"] = &fstest.MapFile{Data: []byte(text)}
	}
	return fsys
}

func simpleCatalog(lang, hi string) string {
	return `{"schema":"concertalis.translation/v1","language":"` + lang + `","messages":{"hi":"` + hi + `"}}`
}

func mustLoad(t *testing.T, fsys fs.FS, cfg Config) *Translator {
	t.Helper()
	if cfg.Default == "" {
		cfg.Default = "en"
	}
	tr, err := Load(fsys, cfg)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return tr
}
