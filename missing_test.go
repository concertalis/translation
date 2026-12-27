package translation

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

func TestMissingKeyAndFallbackRows(t *testing.T) {
	var problems []Problem
	tr := mustLoad(t, testFS(), Config{Default: "en", OnProblem: func(p Problem) { problems = append(problems, p) }})

	// Absent in the requested catalog, present in the fallback: no runtime problem.
	gapped := testFS()
	gapped["pt.json"] = &fstest.MapFile{Data: []byte(`{"schema":"concertalis.translation/v1","language":"pt","messages":{"app.greeting":"Olá, {name}!"}}`)}
	trGap := mustLoad(t, gapped, Config{Default: "en"})
	if got := trGap.Translate("pt", "app.inbox", Args{"count": Int(2)}); got != "2 messages" {
		t.Errorf("fallback text = %q", got)
	}

	// Absent everywhere from Translate and Parts.
	problems = nil
	got := tr.Translate("pt", "app.nope", nil)
	if got != `[[missing:"app.nope"]]` {
		t.Errorf("missing key text = %q", got)
	}
	if len(problems) != 1 {
		t.Fatalf("missing key problems = %+v", problems)
	}
	wantProblem := Problem{Kind: ProblemMissingKey, Language: "pt", Key: "app.nope"}
	if problems[0] != wantProblem {
		t.Errorf("missing key problem = %+v, want %+v", problems[0], wantProblem)
	}
	parts := tr.Parts("pt", "app.nope", nil)
	if len(parts) != 1 || parts[0] != (Part{Text: `[[missing:"app.nope"]]`}) {
		t.Errorf("missing key parts = %+v", parts)
	}

	// Lookup on an absent key answers false with no problem.
	problems = nil
	if text, ok := tr.Lookup("pt", "forms.invalid_number", nil); ok || text != "" {
		t.Errorf("Lookup absent = %q, %v", text, ok)
	}
	if len(problems) != 0 {
		t.Errorf("Lookup absent problems = %+v", problems)
	}

	// Lookup found text.
	if text, ok := tr.Lookup("pt", "app.greeting", Args{"name": Text("Ana")}); !ok || text != "Olá, Ana!" {
		t.Errorf("Lookup found = %q, %v", text, ok)
	}

	// Missing named argument, deduplicated per call.
	problems = nil
	if got := tr.Translate("en", "app.multi", Args{"b": Text("B")}); got != "[[missing-arg:a]]-[[missing-arg:a]]-B" {
		t.Errorf("missing repeated arg = %q", got)
	}
	if len(problems) != 1 || problems[0] != (Problem{Kind: ProblemMissingArg, Language: "en", Key: "app.multi", Arg: "a"}) {
		t.Errorf("missing repeated arg problems = %+v", problems)
	}
	problems = nil
	if got := tr.Translate("en", "app.greeting", nil); got != "Hello, [[missing-arg:name]]!" {
		t.Errorf("missing arg = %q", got)
	}
	if len(problems) != 1 || problems[0].Kind != ProblemMissingArg || problems[0].Arg != "name" {
		t.Errorf("missing arg problems = %+v", problems)
	}

	// Missing selector argument: other branch, marker for # and selector references.
	problems = nil
	if got := tr.Translate("en", "app.neg", nil); got != "[[missing-arg:n]] items ([[missing-arg:n]])" {
		t.Errorf("missing plural selector = %q", got)
	}
	if len(problems) != 1 || problems[0] != (Problem{Kind: ProblemMissingArg, Language: "en", Key: "app.neg", Arg: "n"}) {
		t.Errorf("missing plural selector problems = %+v", problems)
	}
	problems = nil
	if got := tr.Translate("en", "app.place", nil); got != "[[missing-arg:place]]th" {
		t.Errorf("missing ordinal selector = %q", got)
	}
	if len(problems) != 1 || problems[0].Kind != ProblemMissingArg || problems[0].Arg != "place" {
		t.Errorf("missing ordinal problems = %+v", problems)
	}
	problems = nil
	if got := tr.Translate("en", "app.selectref", nil); got != "other [[missing-arg:g]] #" {
		t.Errorf("missing select selector = %q", got)
	}
	if len(problems) != 1 || problems[0] != (Problem{Kind: ProblemMissingArg, Language: "en", Key: "app.selectref", Arg: "g"}) {
		t.Errorf("missing select problems = %+v", problems)
	}

	// Wrong argument type for plural and ordinal.
	problems = nil
	if got := tr.Translate("en", "app.inbox", Args{"count": Text("many")}); got != "[[invalid-arg:count]] messages" {
		t.Errorf("wrong plural type = %q", got)
	}
	if len(problems) != 1 || problems[0] != (Problem{Kind: ProblemWrongType, Language: "en", Key: "app.inbox", Arg: "count", Detail: "plural and ordinal selectors need a numeric argument"}) {
		t.Errorf("wrong plural type problems = %+v", problems)
	}
	problems = nil
	if got := tr.Translate("en", "app.place", Args{"place": Text("many")}); got != "[[invalid-arg:place]]th" {
		t.Errorf("wrong ordinal type = %q", got)
	}
	if len(problems) != 1 || problems[0].Kind != ProblemWrongType || problems[0].Arg != "place" {
		t.Errorf("wrong ordinal type problems = %+v", problems)
	}

	// Extra argument is ignored.
	problems = nil
	if got := tr.Translate("en", "app.greeting", Args{"name": Text("Ana"), "extra": Int(1)}); got != "Hello, Ana!" {
		t.Errorf("extra arg = %q", got)
	}
	if len(problems) != 0 {
		t.Errorf("extra arg problems = %+v", problems)
	}

	// Text with braces and markup is literal.
	if got := tr.Translate("en", "app.greeting", Args{"name": Text("{count} <b>")}); got != "Hello, {count} <b>!" {
		t.Errorf("literal argument = %q", got)
	}

	// Empty output becomes a visible marker or Lookup false.
	problems = nil
	if got := tr.Translate("en", "app.only", Args{"name": Text("")}); got != `[[empty:"app.only"]]` {
		t.Errorf("empty output = %q", got)
	}
	if len(problems) != 1 || problems[0] != (Problem{Kind: ProblemEmptyOutput, Language: "en", Key: "app.only"}) {
		t.Errorf("empty output problems = %+v", problems)
	}
	problems = nil
	if text, ok := tr.Lookup("en", "app.only", Args{"name": Text("")}); ok || text != "" {
		t.Errorf("Lookup empty output = %q, %v", text, ok)
	}
	if len(problems) != 1 || problems[0].Kind != ProblemEmptyOutput || problems[0].Key != "app.only" {
		t.Errorf("Lookup empty output problems = %+v", problems)
	}
	if got := tr.Translate("en", "app.greeting", Args{"name": Text("")}); got != "Hello, !" {
		t.Errorf("non-empty message with empty argument = %q", got)
	}

	// Lookup with inside-message problems still returns true.
	problems = nil
	if text, ok := tr.Lookup("pt", "app.greeting", nil); !ok || text != "Olá, [[missing-arg:name]]!" {
		t.Errorf("Lookup missing arg = %q, %v", text, ok)
	}
	if len(problems) != 1 || problems[0].Kind != ProblemMissingArg || problems[0].Arg != "name" {
		t.Errorf("Lookup missing arg problems = %+v", problems)
	}
	problems = nil
	if text, ok := tr.Lookup("en", "app.inbox", Args{"count": Text("many")}); !ok || text != "[[invalid-arg:count]] messages" {
		t.Errorf("Lookup wrong type = %q, %v", text, ok)
	}
	if len(problems) != 1 || problems[0].Kind != ProblemWrongType {
		t.Errorf("Lookup wrong type problems = %+v", problems)
	}

	// Lookup TestLanguage follows TestLanguage rules.
	problems = nil
	if text, ok := tr.Lookup(TestLanguage, "app.greeting", Args{"name": Text("Ana")}); !ok || text != "⟦app.greeting⟧ Hello, Ana!" {
		t.Errorf("Lookup TestLanguage = %q, %v", text, ok)
	}
	if text, ok := tr.Lookup(TestLanguage, "app.missing", nil); ok || text != "" {
		t.Errorf("Lookup TestLanguage missing = %q, %v", text, ok)
	}
	if len(problems) != 0 {
		t.Errorf("Lookup TestLanguage missing problems = %+v", problems)
	}
}

func TestUnsupportedLanguageRows(t *testing.T) {
	for _, tc := range []struct {
		lang     Language
		wantLang Language
	}{
		{"ja", "ja"},
		{"bad tag", "bad tag"},
		{"", ""},
	} {
		var problems []Problem
		tr := mustLoad(t, testFS(), Config{Default: "en", OnProblem: func(p Problem) { problems = append(problems, p) }})
		got := tr.Translate(tc.lang, "app.greeting", Args{"name": Text("Ana")})
		if got != "Hello, Ana!" {
			t.Errorf("Translate(%q) = %q, want default text", tc.lang, got)
		}
		if len(problems) != 1 || problems[0].Kind != ProblemUnsupportedLanguage || problems[0].Language != tc.wantLang || problems[0].Key != "app.greeting" {
			t.Errorf("Translate(%q) problems = %+v", tc.lang, problems)
		}
		problems = nil
		if text, ok := tr.Lookup(tc.lang, "app.greeting", Args{"name": Text("Ana")}); !ok || text != "Hello, Ana!" {
			t.Errorf("Lookup(%q) = %q, %v", tc.lang, text, ok)
		}
		if len(problems) != 1 || problems[0].Kind != ProblemUnsupportedLanguage {
			t.Errorf("Lookup(%q) problems = %+v", tc.lang, problems)
		}
	}
}

func TestMarkersQuoteKeysAndNeverEmpty(t *testing.T) {
	tr := mustLoad(t, testFS(), Config{Default: "en"})
	got := tr.Translate("en", "nope\nX", nil)
	if strings.Contains(got, "\n") || got != `[[missing:"nope\nX"]]` {
		t.Errorf("quoted missing marker = %q", got)
	}
	if got := tr.Translate("en", "a\"b", nil); got != `[[missing:"a\"b"]]` {
		t.Errorf("quoted quote marker = %q", got)
	}
	if got := tr.Translate(TestLanguage, "app.missing", nil); !strings.Contains(got, `[[missing:"app.missing"]]`) || !strings.HasPrefix(got, "⟦app.missing⟧ ") {
		t.Errorf("TestLanguage missing = %q", got)
	}
	if got := tr.Translate(TestLanguage, "app.only", Args{"name": Text("")}); got != `⟦app.only⟧ [[empty:"app.only"]]` {
		t.Errorf("TestLanguage empty = %q", got)
	}
	if got := tr.Translate(TestLanguage, "app.greeting", Args{"name": Text("Ana")}); got != "⟦app.greeting⟧ Hello, Ana!" {
		t.Errorf("TestLanguage greeting = %q", got)
	}

	// Exhaustive missing-input calls never panic and never return empty text.
	keys := []string{"", "app.missing", "nope\nX", strings.Repeat("k", 129), "a\"b"}
	argsList := []Args{nil, {}, {"name": Text("")}, {"count": Text("x")}, {"n": Text("bad")}, {"a": Text(""), "b": Text("")}}
	langs := []Language{"en", "pt", "pl", TestLanguage, "", "bad tag", "ja"}
	for _, lang := range langs {
		for _, key := range keys {
			for _, args := range argsList {
				text := tr.Translate(lang, key, args)
				if text == "" {
					t.Errorf("Translate(%q,%q,%v) returned empty text", lang, key, args)
				}
				parts := tr.Parts(lang, key, args)
				var joined strings.Builder
				for _, p := range parts {
					joined.WriteString(p.Text)
				}
				if joined.String() == "" {
					t.Errorf("Parts(%q,%q,%v) joined empty", lang, key, args)
				}
				_, _ = tr.Lookup(lang, key, args)
			}
		}
	}
	// Decimal malformed returns ErrInvalidArgument.
	if _, err := Decimal("bad"); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("Decimal(bad) = %v", err)
	}
}
