package translation

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
)

func TestConcurrent100GoroutinesWithProblemReporting(t *testing.T) {
	var mu sync.Mutex
	problems := 0
	tr := mustLoad(t, testFS(), Config{Default: "en", OnProblem: func(Problem) {
		mu.Lock()
		problems++
		mu.Unlock()
	}})
	var wg sync.WaitGroup
	for i := range 100 {
		wg.Go(func() {
			for range 50 {
				if got := tr.Translate("pt-BR", keyGreeting, Args{"name": Text("Ana")}); got != "Olá, Ana!" {
					t.Errorf("concurrent pt-BR = %q", got)
					return
				}
				if got := tr.TranslateContext(WithLanguage(context.Background(), "pl"), "app.inbox", Args{"count": Int(int64(i % 6))}); !strings.Contains(got, "wiadomo") {
					t.Errorf("concurrent pl = %q", got)
					return
				}
				if got := tr.Translate("en", "app.missing", nil); got != `[[missing:"app.missing"]]` {
					t.Errorf("concurrent missing = %q", got)
					return
				}
				if text, ok := tr.Lookup("pt", keyGreeting, Args{"name": Text("Ana")}); !ok || text != "Olá, Ana!" {
					t.Errorf("concurrent Lookup = %q, %v", text, ok)
					return
				}
				if got := tr.Negotiate("pt-BR,pl;q=0.9"); got != "pt" {
					t.Errorf("concurrent Negotiate = %q", got)
					return
				}
				_ = tr.Parts("en", "docs.read", Args{"guide": Text("x")})
				_ = tr.Languages()
				_ = tr.Check()
			}
		})
	}
	wg.Wait()
	if problems == 0 {
		t.Fatal("concurrent problem reporting did not run")
	}
}

func TestOnProblemCanCallTranslator(t *testing.T) {
	var count atomic.Int64
	var tr *Translator
	var inner atomic.Value
	tr = mustLoad(t, testFS(), Config{Default: "en", OnProblem: func(p Problem) {
		count.Add(1)
		got := tr.Translate("pl", keyGreeting, Args{"name": Text("Ana")})
		inner.Store(got)
		if _, ok := tr.Lookup("pt", keyGreeting, Args{"name": Text("Ana")}); !ok {
			t.Errorf("reentrant Lookup failed for %+v", p)
		}
	}})
	if got := tr.Translate("en", "app.missing", nil); got != `[[missing:"app.missing"]]` {
		t.Fatalf("missing = %q", got)
	}
	if count.Load() != 1 {
		t.Fatalf("callback count = %d, want 1", count.Load())
	}
	if got := inner.Load(); got != "Cześć, Ana!" {
		t.Fatalf("reentrant Translate = %v", got)
	}
}

func TestReloadByPointerSwap(t *testing.T) {
	tr1 := mustLoad(t, catalogFS(map[string]string{"en": simpleCatalog("en", "One")}), Config{Default: "en"})
	tr2 := mustLoad(t, catalogFS(map[string]string{"en": simpleCatalog("en", "Two")}), Config{Default: "en"})
	var current atomic.Pointer[Translator]
	current.Store(tr1)
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			for range 100 {
				got := current.Load().Translate("en", "hi", nil)
				if got != "One" && got != "Two" {
					t.Errorf("unexpected translation during swap: %q", got)
					return
				}
			}
		})
	}
	current.Store(tr2)
	wg.Wait()
	if got := tr1.Translate("en", "hi", nil); got != "One" {
		t.Errorf("old snapshot = %q, want One", got)
	}
	if got := current.Load().Translate("en", "hi", nil); got != "Two" {
		t.Errorf("new snapshot = %q, want Two", got)
	}
}

func TestLoadPrecomputesChainsAndRequestsDoNotGrowCache(t *testing.T) {
	tr := mustLoad(t, testFS(), Config{Default: "en"})
	for _, lang := range tr.Languages() {
		if _, ok := tr.chains[lang]; !ok {
			t.Errorf("loaded language %q has no precomputed chain", lang)
		}
	}
	before := len(tr.chains)
	for range 100 {
		_ = tr.Translate("pt-BR", keyGreeting, Args{"name": Text("Ana")})
		_ = tr.Negotiate("fr-FR,de-AT;q=0.8")
		_, _ = tr.Lookup("ja", keyGreeting, Args{"name": Text("Ana")})
	}
	if after := len(tr.chains); after != before {
		t.Errorf("request tags grew the chain cache from %d to %d entries", before, after)
	}
}

func TestReparseUnderlyingFSChangeDoesNotAffectOldSnapshot(t *testing.T) {
	mem := fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte(simpleCatalog("en", "Old"))}}
	tr := mustLoad(t, mem, Config{Default: "en"})
	mem["en.json"] = &fstest.MapFile{Data: []byte(simpleCatalog("en", "New"))}
	if got := tr.Translate("en", "hi", nil); got != "Old" {
		t.Errorf("snapshot changed after fs mutation: %q", got)
	}
}
