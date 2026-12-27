package translation

import (
	"testing"
	"testing/fstest"
)

func FuzzParseMessage(f *testing.F) {
	seeds := []string{
		"Hello, {name}!",
		"{count, plural, =0 {none} one {# item} other {# items}}",
		"{place, ordinal, one {#st} other {#th}}",
		"{gender, select, female {She} other {They}}",
		`escaped \{braces\} and \\`,
		"bad \x00 bytes",
		"{",
		"{}",
		"{count, plural, one {x}}",
		"{name, plural, other {{inner, plural, other {x}}}}",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, src string) {
		msg, err := parseMessage(src)
		if err != nil {
			return
		}
		if msg == nil || len(msg.parts) == 0 {
			t.Fatalf("valid message has no parts: %q", src)
		}
	})
}

func FuzzCatalogReader(f *testing.F) {
	seeds := [][]byte{
		[]byte(simpleCatalog("en", "Hello")),
		[]byte(enMessages),
		[]byte(`{"schema":"concertalis.translation/v1","language":"en","messages":{"m":"{n, plural, one {#} other {#}}"}}`),
		[]byte(`{"schema":"concertalis.translation/v1","language":"en","messages":{"m":"x"},"extra":1}`),
		[]byte("{\"schema\":\"concertalis.translation/v1\",\"language\":\"en\",\"messages\":{\"a\":\"1\",\"a\":\"2\"}}"),
		[]byte(`{"schema":"concertalis.translation/v1","language":"en","messages":{"a":"bad \q"}}`),
		{0xEF, 0xBB, 0xBF, '{', '}'},
		{0xff, 0xfe, 0x00},
		[]byte("[" + "[" + "]" + "]"),
		[]byte(""),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		fsys := fstest.MapFS{"en.json": &fstest.MapFile{Data: data}}
		tr, err := Load(fsys, Config{Default: "en"})
		if err != nil {
			if tr != nil {
				t.Fatal("Load returned a translator with an error")
			}
			return
		}
		if tr == nil {
			t.Fatal("Load returned nil translator and nil error")
		}
		_ = tr.Languages()
		_ = tr.Check()
		_ = tr.Translate("en", "m", Args{"x": Text("v"), "n": Int(1)})
		_ = tr.Negotiate(string(data))
		_ = tr.Translate("en", "a", nil)
		_ = tr.Translate("en", "app.greeting", Args{"name": Text("Ana")})
	})
}

func FuzzNegotiate(f *testing.F) {
	seeds := []string{
		"en-US,en;q=0.9",
		"pt-BR,pt;q=0.9,en;q=0.5",
		"pl;q=0.9,pt;q=0.9",
		"en;q=0, *",
		"*;q=0",
		"zh-TW,en;q=0.5",
		"de-CH-1996,fr;q=0.5",
		"garbage!!, pl;q=0.7",
		"",
		";;;",
	}
	for _, seed := range seeds {
		f.Add(seed, "")
	}
	tr, err := Load(testFS(), Config{Default: "en"})
	if err != nil {
		f.Fatal(err)
	}
	loaded := map[Language]bool{}
	for _, lang := range tr.Languages() {
		loaded[lang] = true
	}
	f.Fuzz(func(t *testing.T, header, preferred string) {
		got := tr.Negotiate(header, Language(preferred))
		if !loaded[got] {
			t.Fatalf("Negotiate(%q, %q) = %q, not a loaded language", header, preferred, got)
		}
	})
}
