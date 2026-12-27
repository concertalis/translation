package translation_test

import (
	"fmt"
	"testing/fstest"

	"github.com/concertalis/translation"
)

func ExampleLoad() {
	catalogs := fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(`{
  "schema": "concertalis.translation/v1",
  "language": "en",
  "messages": {"app.greeting": "Hello, {name}!"}
}`)},
		"pt.json": &fstest.MapFile{Data: []byte(`{
  "schema": "concertalis.translation/v1",
  "language": "pt",
  "messages": {"app.greeting": "Olá, {name}!"}
}`)},
	}
	tr, err := translation.Load(catalogs, translation.Config{Default: "en"})
	if err != nil {
		panic(err)
	}
	fmt.Println(tr.Translate("pt-BR", "app.greeting", translation.Args{
		"name": translation.Text("Ana"),
	}))
	// Output: Olá, Ana!
}

func ExampleTranslator_Translate() {
	catalogs := fstest.MapFS{
		"pl.json": &fstest.MapFile{Data: []byte(`{
  "schema": "concertalis.translation/v1",
  "language": "pl",
  "messages": {
    "app.items": "{count, plural, one {# plik} few {# pliki} many {# plików} other {# pliku}}"
  }
}`)},
	}
	tr, err := translation.Load(catalogs, translation.Config{Default: "pl"})
	if err != nil {
		panic(err)
	}
	for _, n := range []int64{1, 2, 5} {
		fmt.Println(tr.Translate("pl", "app.items", translation.Args{
			"count": translation.Int(n),
		}))
	}
	// Output:
	// 1 plik
	// 2 pliki
	// 5 plików
}

func ExampleTranslator_Negotiate() {
	catalogs := fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(`{
  "schema": "concertalis.translation/v1",
  "language": "en",
  "messages": {"app.greeting": "Hello"}
}`)},
		"pt.json": &fstest.MapFile{Data: []byte(`{
  "schema": "concertalis.translation/v1",
  "language": "pt",
  "messages": {"app.greeting": "Olá"}
}`)},
	}
	tr, err := translation.Load(catalogs, translation.Config{Default: "en"})
	if err != nil {
		panic(err)
	}
	fmt.Println(tr.Negotiate("pt-BR,pt;q=0.9,en;q=0.5"))
	fmt.Println(tr.Negotiate("en-US,en;q=0.9", "pt"))
	fmt.Println(tr.Negotiate("garbage!!"))
	// Output:
	// pt
	// pt
	// en
}

func ExampleTranslator_Lookup() {
	catalogs := fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(`{
  "schema": "concertalis.translation/v1",
  "language": "en",
  "messages": {"app.greeting": "Hello, {name}!"}
}`)},
		"pt.json": &fstest.MapFile{Data: []byte(`{
  "schema": "concertalis.translation/v1",
  "language": "pt",
  "messages": {"app.greeting": "Olá, {name}!"}
}`)},
	}
	tr, err := translation.Load(catalogs, translation.Config{Default: "en"})
	if err != nil {
		panic(err)
	}
	text, ok := tr.Lookup("pt-BR", "app.greeting", translation.Args{
		"name": translation.Text("Ana"),
	})
	fmt.Println(text, ok)
	text, ok = tr.Lookup("pt", "forms.invalid_number", nil)
	fmt.Printf("%q %v\n", text, ok)
	// Output:
	// Olá, Ana! true
	// "" false
}

func ExampleTranslator_Check() {
	catalogs := fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(`{
  "schema": "concertalis.translation/v1",
  "language": "en",
  "messages": {"app.greeting": "Hello", "app.extra": "Extra"}
}`)},
		"pt.json": &fstest.MapFile{Data: []byte(`{
  "schema": "concertalis.translation/v1",
  "language": "pt",
  "messages": {"app.greeting": "Olá"}
}`)},
	}
	tr, err := translation.Load(catalogs, translation.Config{Default: "en"})
	if err != nil {
		panic(err)
	}
	for _, finding := range tr.Check() {
		fmt.Printf("%s %s %s\n", finding.Kind, finding.Language, finding.Key)
	}
	// Output: missing_translation pt app.extra
}
