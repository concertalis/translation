package translation

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

const keyGreeting = "app.greeting"

func TestTestLanguagePseudoCatalog(t *testing.T) {
	tr := mustLoad(t, testFS(), Config{Default: "en"})
	if got := tr.Translate(TestLanguage, keyGreeting, Args{"name": Text("Ana")}); got != "⟦app.greeting⟧ Hello, Ana!" {
		t.Errorf("TestLanguage greeting = %q", got)
	}
	if got := tr.Translate(TestLanguage, "app.inbox", Args{"count": Int(2)}); got != "⟦app.inbox⟧ 2 messages" {
		t.Errorf("TestLanguage plural = %q", got)
	}
	if got := tr.Translate(TestLanguage, "app.missing", nil); got != `⟦app.missing⟧ [[missing:"app.missing"]]` {
		t.Errorf("TestLanguage missing = %q", got)
	}
	if got := tr.Translate(TestLanguage, "app.only", Args{"name": Text("")}); got != `⟦app.only⟧ [[empty:"app.only"]]` {
		t.Errorf("TestLanguage empty = %q", got)
	}
	for _, lang := range tr.Languages() {
		if lang == TestLanguage {
			t.Errorf("Languages unexpectedly contains TestLanguage: %v", tr.Languages())
		}
	}
	// A catalog with no file for TestLanguage is not required; the default catalog is used.
	if got, ok := tr.Lookup(TestLanguage, keyGreeting, Args{"name": Text("Ana")}); !ok || got != "⟦app.greeting⟧ Hello, Ana!" {
		t.Errorf("Lookup TestLanguage = %q, %v", got, ok)
	}
}

func TestCheckReportsEveryFindingSortedAndCopied(t *testing.T) {
	fsys := fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(`{"schema":"concertalis.translation/v1","language":"en","messages":{
			"a": "A",
			"items": "{count, plural, one {# item} many {MANY} other {# items}}"}}`)},
		"pt.json": &fstest.MapFile{Data: []byte(`{"schema":"concertalis.translation/v1","language":"pt","messages":{
			"items": "{count, plural, one {# item} other {# items}}"}}`)},
	}
	tr, err := Load(fsys, Config{Default: "en"})
	if err != nil {
		t.Fatal(err)
	}
	want := []Finding{
		{Language: "en", Key: "items", Kind: UnusedPluralForm, Form: "many", Arg: "count"},
		{Language: "pt", Key: "a", Kind: MissingTranslation},
		{Language: "pt", Key: "items", Kind: MissingPluralForm, Form: "many", Arg: "count"},
	}
	got := tr.Check()
	if len(got) != len(want) {
		t.Fatalf("Check = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("finding %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	got[0] = Finding{Language: "xx"}
	if again := tr.Check(); again[0] != want[0] {
		t.Errorf("Check did not return a copy: %+v", again)
	}
	langs := tr.Languages()
	langs[0] = "xx"
	if again := tr.Languages(); again[0] != "en" {
		t.Errorf("Languages did not return a copy: %+v", again)
	}
}

func TestKeyRulesAndStaticChecks(t *testing.T) {
	maxKey := strings.Repeat("k", 128)
	utf8Key := strings.Repeat("é", 64)
	tooLong := strings.Repeat("k", 129)
	tooLongUTF8 := strings.Repeat("é", 65)
	en := `{"schema":"concertalis.translation/v1","language":"en","messages":{
		"` + maxKey + `": "max",
		"` + utf8Key + `": "utf8",
		"` + keyGreeting + `": "Hello"}}`
	tr := mustLoad(t, fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte(en)}}, Config{Default: "en"})
	if got := tr.Translate("en", maxKey, nil); got != "max" {
		t.Errorf("128-byte key = %q", got)
	}
	if got := tr.Translate("en", utf8Key, nil); got != "utf8" {
		t.Errorf("128-byte UTF-8 key = %q", got)
	}
	if got := tr.Translate("en", keyGreeting, nil); got != "Hello" {
		t.Errorf("constant key = %q", got)
	}
	for _, key := range []string{"", tooLong, tooLongUTF8, "bad\nkey", "bad\x00key", "bad\tkey"} {
		data := `{"schema":"concertalis.translation/v1","language":"en","messages":{` + jsonKey(key) + `:"x"}}`
		_, err := Load(fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte(data)}}, Config{Default: "en"})
		if err == nil {
			t.Errorf("key %q accepted", key)
			continue
		}
		if !errors.Is(err, ErrInvalidCatalog) && !errors.Is(err, ErrInvalidUTF8) {
			t.Errorf("key %q error = %v", key, err)
		}
	}
	// A deliberate key gap and plural form problems are findings for go test.
	gapped := fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(`{"schema":"concertalis.translation/v1","language":"en","messages":{"a":"A"}}`)},
		"pt.json": &fstest.MapFile{Data: []byte(`{"schema":"concertalis.translation/v1","language":"pt","messages":{}}`)},
	}
	gt := mustLoad(t, gapped, Config{Default: "en"})
	if findings := gt.Check(); len(findings) != 1 || findings[0].Key != "a" || findings[0].Kind != MissingTranslation {
		t.Errorf("gap findings = %+v", findings)
	}
}

func jsonKey(key string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range key {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case 0:
			b.WriteString(`\u0000`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func TestComponentMessageShape(t *testing.T) {
	tr := mustLoad(t, testFS(), Config{Default: "en"})
	if got := tr.Translate("en", "validator.length", Args{
		"min": Int(3),
		"max": Int(12),
	}); got != "Use between 3 and 12 characters." {
		t.Errorf("validator.length = %q", got)
	}
	if got := tr.Translate("pt-BR", "validator.length", Args{
		"min": Int(3),
		"max": Int(12),
	}); got != "Use entre 3 e 12 caracteres." {
		t.Errorf("pt validator.length = %q", got)
	}
	enum := loadOneMessage(t, "en", "Choose one of: {value}.")
	if got := enum.Translate("en", "m", Args{"value": Text("A, B, C")}); got != "Choose one of: A, B, C." {
		t.Errorf("enum = %q", got)
	}
}
