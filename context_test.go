package translation

import (
	"context"
	"sync"
	"testing"
)

func TestContextLanguageTransport(t *testing.T) {
	tr := mustLoad(t, testFS(), Config{Default: "en"})
	args := Args{"name": Text("Ana")}

	ctx := WithLanguage(context.Background(), "pt")
	if lang, ok := LanguageFromContext(ctx); !ok || lang != "pt" {
		t.Fatalf("LanguageFromContext = %q, %v", lang, ok)
	}
	if got := tr.TranslateContext(ctx, "app.greeting", args); got != "Olá, Ana!" {
		t.Errorf("TranslateContext = %q", got)
	}
	if got := tr.Translate("pt", "app.greeting", args); got != "Olá, Ana!" {
		t.Errorf("Translate explicit = %q", got)
	}
	if got := tr.Translate("pl", "app.greeting", args); got != "Cześć, Ana!" {
		t.Errorf("explicit language = %q", got)
	}
	if got := tr.TranslateContext(context.Background(), "app.greeting", args); got != "Hello, Ana!" {
		t.Errorf("TranslateContext default = %q", got)
	}
	if lang, ok := LanguageFromContext(context.Background()); ok || lang != "" {
		t.Errorf("LanguageFromContext background = %q, %v", lang, ok)
	}
	if lang, ok := LanguageFromContext(nil); ok || lang != "" { //nolint:staticcheck // nil context is supported by design
		t.Errorf("LanguageFromContext nil = %q, %v", lang, ok)
	}
	if got := tr.TranslateContext(nil, "app.greeting", args); got != "Hello, Ana!" { //nolint:staticcheck // nil context is supported by design
		t.Errorf("TranslateContext nil = %q", got)
	}
	nilBase := WithLanguage(nil, "pl") //nolint:staticcheck // nil context is supported by design
	if got := tr.TranslateContext(nilBase, "app.greeting", args); got != "Cześć, Ana!" {
		t.Errorf("WithLanguage(nil) = %q", got)
	}
	// Contexts are independent and an override does not alter the parent.
	ctxPl := WithLanguage(context.Background(), "pl")
	ctxOverride := WithLanguage(ctx, "pl")
	if lang, _ := LanguageFromContext(ctx); lang != "pt" {
		t.Errorf("parent context mutated: %q", lang)
	}
	if got := tr.TranslateContext(ctx, "app.greeting", args); got != "Olá, Ana!" {
		t.Errorf("parent context translation = %q", got)
	}
	if got := tr.TranslateContext(ctxPl, "app.greeting", args); got != "Cześć, Ana!" {
		t.Errorf("pl context = %q", got)
	}
	if got := tr.TranslateContext(ctxOverride, "app.greeting", args); got != "Cześć, Ana!" {
		t.Errorf("override context = %q", got)
	}
	if got := tr.TranslateContext(WithLanguage(context.Background(), "pt-BR"), "app.greeting", args); got != "Olá, Ana!" {
		t.Errorf("pt-BR context = %q", got)
	}
}

func TestContextDoesNotLeakAcrossRequests(t *testing.T) {
	tr := mustLoad(t, testFS(), Config{Default: "en"})
	var wg sync.WaitGroup
	for i := range 100 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			lang := "pt"
			if i%2 == 0 {
				lang = "pl"
			}
			ctx := WithLanguage(context.Background(), Language(lang))
			want := "Olá, Ana!"
			if lang == "pl" {
				want = "Cześć, Ana!"
			}
			if got := tr.TranslateContext(ctx, "app.greeting", Args{"name": Text("Ana")}); got != want {
				t.Errorf("request %d context %s = %q, want %q", i, lang, got, want)
			}
		}(i)
	}
	wg.Wait()
}
