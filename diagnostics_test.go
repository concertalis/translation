package translation

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

// A regional variant served by the default catalog is supported: en-GB with
// only en is an ordinary fallback, not something to report for every text.
func TestVariantOfDefaultLanguageIsSupported(t *testing.T) {
	var problems []Problem
	tr := mustLoad(t, testFS(), Config{
		Default:   "en",
		Fallbacks: map[Language]Language{"cy": "en"},
		OnProblem: func(p Problem) { problems = append(problems, p) },
	})
	for _, lang := range []Language{"en", "en-GB", "en-US-x-team", "cy"} {
		if got := tr.Translate(lang, "app.greeting", Args{"name": Text("Ana")}); got != "Hello, Ana!" {
			t.Errorf("Translate(%q) = %q", lang, got)
		}
	}
	if len(problems) != 0 {
		t.Errorf("problems = %+v, want none", problems)
	}
	tr.Translate("ja", "app.greeting", Args{"name": Text("Ana")})
	if len(problems) != 1 || problems[0].Kind != ProblemUnsupportedLanguage {
		t.Errorf("problems for ja = %+v, want one unsupported_language", problems)
	}
}

func TestDeeplyNestedJSONIsRefused(t *testing.T) {
	const depth = 200000
	data := `{"schema":` + strings.Repeat("[", depth) + strings.Repeat("]", depth) + `}`
	_, err := Load(fstest.MapFS{"en.json": {Data: []byte(data)}}, Config{Default: "en"})
	if !errors.Is(err, ErrInvalidCatalog) || !strings.Contains(err.Error(), "nesting too deep") {
		t.Fatalf("error = %v, want the nesting limit", err)
	}
}

func TestCatalogErrorsStayShort(t *testing.T) {
	long := strings.Repeat("p", 100000)
	head := `{"schema":"concertalis.translation/v1","language":"en",`
	for name, data := range map[string]string{
		"key":      head + `"messages":{"` + long + `":"x"}}`,
		"field":    head + `"` + long + `":1}`,
		"selector": head + `"messages":{"a":"{n, ` + long + `, other {#}}"}}`,
		"category": head + `"messages":{"a":"{n, plural, ` + long + ` {#}}"}}`,
		"branch":   head + `"messages":{"a":"{n, select, ` + long + ` {x} ` + long + ` {x}}"}}`,
	} {
		_, err := Load(fstest.MapFS{"en.json": {Data: []byte(data)}}, Config{Default: "en"})
		if !errors.Is(err, ErrInvalidCatalog) && !errors.Is(err, ErrInvalidMessage) {
			t.Errorf("%s: error = %v", name, err)
			continue
		}
		if n := len(err.Error()); n > 600 {
			t.Errorf("%s: error is %d bytes long", name, n)
		}
	}
}
