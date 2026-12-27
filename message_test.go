package translation

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

func loadOneMessage(t *testing.T, lang, msg string) *Translator {
	t.Helper()
	data := `{"schema":"concertalis.translation/v1","language":"` + lang + `","messages":{"m":` + strconv.Quote(msg) + `}}`
	tr, err := Load(fstest.MapFS{"c.json": &fstest.MapFile{Data: []byte(data)}}, Config{Default: Language(lang)})
	if err != nil {
		t.Fatalf("Load message %q: %v", msg, err)
	}
	return tr
}

func TestMessageArgumentsReorderAndRepeat(t *testing.T) {
	tr := mustLoad(t, testFS(), Config{Default: "en"})
	args := Args{"first": Text("A"), "second": Text("B")}
	if got := tr.Translate("en", "app.reorder", args); got != "B then A" {
		t.Fatalf("reorder = %q", got)
	}
	if got := tr.Translate("en", "app.multi", Args{"a": Text("x"), "b": Text("y")}); got != "x-x-y" {
		t.Fatalf("repeat = %q", got)
	}
	if got := tr.Translate("en", "app.braces", Args{"name": Text("Ana")}); got != "Literal {braces} and Ana." {
		t.Fatalf("literal braces = %q", got)
	}
	trLit := loadOneMessage(t, "en", `a \{b\} \\ {x}`)
	if got := trLit.Translate("en", "m", Args{"x": Text("X")}); got != `a {b} \ X` {
		t.Fatalf("escapes = %q", got)
	}
	trWS := loadOneMessage(t, "en", `{ name } says {count,plural,one{# item}other{# items}}`)
	if got := trWS.Translate("en", "m", Args{"name": Text("Ana"), "count": Int(2)}); got != "Ana says 2 items" {
		t.Fatalf("whitespace expression = %q", got)
	}
}

func TestMessageSelectAndHash(t *testing.T) {
	tr := mustLoad(t, testFS(), Config{Default: "en"})
	if got := tr.Translate("en", "app.gender", Args{"gender": Text("female")}); got != "She replied" {
		t.Fatalf("female = %q", got)
	}
	if got := tr.Translate("en", "app.gender", Args{"gender": Text("unknown")}); got != "They replied" {
		t.Fatalf("select other = %q", got)
	}
	if got := tr.Translate("en", "app.gender", Args{"gender": Int(1)}); got != "They replied" {
		t.Fatalf("select numeric display = %q", got)
	}
	if got := tr.Translate("en", "app.hash", nil); got != "# outside" {
		t.Fatalf("plain hash = %q", got)
	}
	trSelect := loadOneMessage(t, "en", `{g, select, other {#}}`)
	if got := trSelect.Translate("en", "m", Args{"g": Text("x")}); got != "#" {
		t.Fatalf("hash inside select = %q", got)
	}
	trPlural := loadOneMessage(t, "en", `{n, plural, one {{a} then {b}} other {{b} then {a}}}`)
	if got := trPlural.Translate("en", "m", Args{"n": Int(1), "a": Text("A"), "b": Text("B")}); got != "A then B" {
		t.Fatalf("branch reorder one = %q", got)
	}
	if got := trPlural.Translate("en", "m", Args{"n": Int(2), "a": Text("A"), "b": Text("B")}); got != "B then A" {
		t.Fatalf("branch reorder other = %q", got)
	}
	trHash := loadOneMessage(t, "en", `{n, plural, one {#} other {#}}`)
	if got := trHash.Translate("en", "m", Args{"n": Int(-3)}); got != "-3" {
		t.Fatalf("negative hash = %q", got)
	}
}

func TestMessageSyntaxErrors(t *testing.T) {
	bad := []string{
		``,
		`   `,
		`hello }`,
		`hello \`,
		`hello \q`,
		`{`,
		`{}`,
		`{ name`,
		`{name,}`,
		`{name, foo, other {x}}`,
		`{name, plural, one {x}}`,
		`{name, ordinal, one {x}}`,
		`{name, select, male {x}}`,
		`{name, plural, ohter {x} other {y}}`,
		`{name, plural, one {} other {y}}`,
		`{name, plural, one { } other {y}}`,
		`{name, plural, one {x} one {y} other {z}}`,
		`{name, plural, =01 {x} other {y}}`,
		`{name, plural, = {x} other {y}}`,
		`{name, plural, =0 {x} =0 {y} other {z}}`,
		`{name, plural, one {x} other {y}} trailing }`,
		`{name, plural, other {{n, plural, other {x}}}}`,
		`{name, plural, other {x}`,
		`{name, plural, other {x}} }`,
		`{name!}`,
		`{name, select, Other {x} other {y}}`,
		`{name, select, =0 {x} other {y}}`,
	}
	for _, src := range bad {
		data := `{"schema":"concertalis.translation/v1","language":"en","messages":{"m":` + strconv.Quote(src) + `}}`
		_, err := Load(fstest.MapFS{"c.json": &fstest.MapFile{Data: []byte(data)}}, Config{Default: "en"})
		if err == nil {
			t.Errorf("Load accepted invalid message %q", src)
			continue
		}
		if !errors.Is(err, ErrInvalidMessage) && !errors.Is(err, ErrInvalidCatalog) {
			t.Errorf("Load(%q) error = %v, want invalid message/catalog", src, err)
		}
		var ce *CatalogError
		if !errors.As(err, &ce) {
			t.Errorf("Load(%q) error is %T, want *CatalogError", src, err)
			continue
		}
		if ce.Line < 1 || ce.Column < 1 || ce.Key != "m" {
			t.Errorf("Load(%q) position = %d:%d key %q", src, ce.Line, ce.Column, ce.Key)
		}
	}
}

func TestMessageParsingValidConstructs(t *testing.T) {
	valid := []struct {
		msg  string
		args Args
		want string
	}{
		{`{name}`, Args{"name": Text("Ana")}, "Ana"},
		{`{ name }`, Args{"name": Text("Ana")}, "Ana"},
		{`a \{b\} c`, nil, "a {b} c"},
		{`a \\ b`, nil, `a \ b`},
		{`# outside`, nil, "# outside"},
		{`{n, plural, =0 {none} =1 {one exact} one {one} other {#}}`, Args{"n": Int(0)}, "none"},
		{`{n, plural, =0 {none} =1 {one exact} one {one} other {#}}`, Args{"n": Int(1)}, "one exact"},
		{`{n, plural, =0 {none} one {one} other {#}}`, Args{"n": Int(2)}, "2"},
		{`{n, ordinal, one {#st} two {#nd} few {#rd} other {#th}}`, Args{"n": Int(22)}, "22nd"},
		{`{g, select, female {she} other {they}}`, Args{"g": Text("female")}, "she"},
		{`{g, select, female {she} other {they}}`, Args{"g": Text("other")}, "they"},
	}
	for _, tc := range valid {
		tr := loadOneMessage(t, "en", tc.msg)
		if got := tr.Translate("en", "m", tc.args); got != tc.want {
			t.Errorf("Translate(%q) = %q, want %q", tc.msg, got, tc.want)
		}
	}
	// Exact selectors are case-sensitive words in select, lowercase in plural.
	if tr := loadOneMessage(t, "en", `{g, select, female {she} other {other}}`); tr.Translate("en", "m", Args{"g": Text("Female")}) != "other" {
		t.Error("select should be case-sensitive")
	}
}

func TestPartsJoinEqualsTranslate(t *testing.T) {
	tr := mustLoad(t, testFS(), Config{Default: "en"})
	type call struct {
		args Args
		lang Language
		key  string
	}
	calls := []call{
		{lang: "en", key: "app.greeting", args: Args{"name": Text("Ana")}},
		{lang: "en", key: "app.greeting"},
		{lang: "pt", key: "app.inbox", args: Args{"count": Int(0)}},
		{lang: "pt", key: "app.inbox", args: Args{"count": Int(1)}},
		{lang: "pt", key: "app.inbox", args: Args{"count": Int(2)}},
		{lang: "pl", key: "app.neg", args: Args{"n": Int(5)}},
		{lang: "pl", key: "app.neg", args: Args{"n": Text("bad")}},
		{lang: "en", key: "app.gender", args: Args{"gender": Text("female")}},
		{lang: "en", key: "docs.read", args: Args{"guide": Text("Concertalis")}},
		{lang: "en", key: "app.only", args: Args{"name": Text("")}},
		{lang: "en", key: "app.missing"},
		{lang: TestLanguage, key: "app.greeting", args: Args{"name": Text("Ana")}},
		{lang: TestLanguage, key: "app.missing"},
	}
	for _, c := range calls {
		parts := tr.Parts(c.lang, c.key, c.args)
		var b strings.Builder
		for _, p := range parts {
			b.WriteString(p.Text)
		}
		if got, want := b.String(), tr.Translate(c.lang, c.key, c.args); got != want {
			t.Errorf("Parts(%s,%s) joined = %q, Translate = %q", c.lang, c.key, got, want)
		}
	}
	parts := tr.Parts("en", "docs.read", Args{"guide": Text("Concertalis")})
	marked := false
	for _, p := range parts {
		if p.Arg == "guide" && p.Text == "Concertalis" {
			marked = true
		}
	}
	if !marked {
		t.Errorf("Parts did not mark guide argument: %+v", parts)
	}
}
