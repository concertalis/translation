package translation

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

func TestLanguageParsing(t *testing.T) {
	good := map[string]string{
		"pt_BR":        "pt-BR",
		"pt-br":        "pt-BR",
		"PT_br":        "pt-BR",
		"zh_hant_tw":   "zh-Hant-TW",
		"sr_latn_rs":   "sr-Latn-RS",
		"en":           "en",
		"x-private":    "x-private",
		"X-Mixed-Tag":  "x-mixed-tag",
		"und-x-test":   "und-x-test",
		"tlh":          "tlh",
		"zz-ZZ":        "zz-ZZ",
		"en_US_x_team": "en-US-x-team",
		"en-123":       "en-123",
	}
	for in, want := range good {
		got, err := ParseLanguage(in)
		if err != nil || string(got) != want || got.String() != want {
			t.Errorf("ParseLanguage(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{
		"", "pt--BR", "-pt", "pt-", "pt_BR_u_co", "i-klingon", "x", "toolongprimarylanguage",
		"pt BR", "en-x-", "de-CH-1996", "pt-BR-u-ca-gregory", "en-USA", "en-1234",
		"x-123456789", "und-x-", "en_US_", "ü", "en-US-u-ca-gregory", "en-a-b",
	}
	for _, raw := range bad {
		got, err := ParseLanguage(raw)
		if !errors.Is(err, ErrInvalidLanguage) {
			t.Errorf("ParseLanguage(%q) = %q, %v; want ErrInvalidLanguage", raw, got, err)
		}
	}
	huge := strings.Repeat("a", 300000)
	_, err := ParseLanguage(huge)
	if !errors.Is(err, ErrInvalidLanguage) {
		t.Fatalf("ParseLanguage(huge) error = %v", err)
	}
	if strings.Contains(err.Error(), huge) || len(err.Error()) > 200 || !strings.Contains(err.Error(), "300000") || !strings.Contains(err.Error(), "64") {
		t.Errorf("huge tag error = %q, want bounded byte count and limit", err)
	}
}

func TestCatalogNamesStayStrict(t *testing.T) {
	for _, lang := range []string{"de-CH-1996", "pt-BR-u-ca-gregory", "de-1996", "en-US-u-hc-h12"} {
		data := `{"schema":"concertalis.translation/v1","language":"` + lang + `","messages":{}}`
		_, err := Load(fstest.MapFS{"c.json": &fstest.MapFile{Data: []byte(data)}}, Config{Default: "de-CH-1996"})
		if !errors.Is(err, ErrInvalidCatalog) {
			// The default may fail first with an invalid language; only a valid default isolates the catalog language.
			_, err = Load(fstest.MapFS{
				"en.json": &fstest.MapFile{Data: []byte(simpleCatalog("en", "Hello"))},
				"c.json":  &fstest.MapFile{Data: []byte(data)},
			}, Config{Default: "en"})
		}
		if !errors.Is(err, ErrInvalidCatalog) {
			t.Errorf("catalog language %q error = %v, want ErrInvalidCatalog", lang, err)
		}
	}
}

func TestParentLanguageLikelyScripts(t *testing.T) {
	cases := []struct {
		in   Language
		want Language
		ok   bool
	}{
		{"zh-Hant-TW", "zh-Hant", true},
		{"zh-TW", "zh-Hant", true},
		{"zh-HK", "zh-Hant", true},
		{"zh-MO", "zh-Hant", true},
		{"zh-US", "zh-Hant", true},
		{"zh-Hans-CN", "zh-Hans", true},
		{"zh-Hans", "zh", true},
		{"zh-CN", "zh", true},
		{"zh", "zh-Hans", true},
		{"zh-Hant", "", false},
		{"sr-Cyrl", "sr", true},
		{"sr-RS", "sr", true},
		{"sr-ME", "sr-Latn", true},
		{"sr-Latn-RS", "sr-Latn", true},
		{"sr-Latn", "", false},
		{"sr", "sr-Cyrl", true},
		{"az-IR", "az-Arab", true},
		{"uz", "uz-Latn", true},
		{"pt-BR", "pt", true},
		{"pt-AO", "pt", true},
		{"en-GB", "en", true},
		{"en-US-x-team", "en-US", true},
		{"en-US", "en", true},
		{"en", "en-Latn", true},
		{"und-x-test", "und", true},
		{"und", "", false},
		{"x-private", "", false},
		{"zz-ZZ", "zz", true},
	}
	for _, tc := range cases {
		got, ok := parentLanguage(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parentLanguage(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestLikelyScriptFallbacks(t *testing.T) {
	basic := catalogFS(map[string]string{
		"en": simpleCatalog("en", "Hello"),
		"zh": simpleCatalog("zh", "你好"),
		"pt": simpleCatalog("pt", "Olá"),
	})
	tr := mustLoad(t, basic, Config{Default: "en"})
	cases := map[string]Language{
		"zh-Hans-CN":          "zh",
		"zh-Hans":             "zh",
		"zh-TW":               "en",
		"zh-HK":               "en",
		"zh-MO":               "en",
		"zh-Hant-TW":          "en",
		"zh-Hant":             "en",
		"zh-Hant-TW,en;q=0.8": "en",
		"zh-Hans-CN,en;q=0.5": "zh",
		"zh-TW,pt;q=0.8":      "pt",
		"pt-BR":               "pt",
		"pt-AO":               "pt",
		"en-GB":               "en",
		"zz-ZZ":               "en",
		"tlh":                 "en",
		"sr-Latn":             "en",
		"sr-Latn-RS":          "en",
	}
	for header, want := range cases {
		if got := tr.Negotiate(header); got != want {
			t.Errorf("Negotiate(%q) with en/zh/pt = %q, want %q", header, got, want)
		}
	}
	if got := tr.Translate("zh-Hans-CN", "hi", nil); got != "你好" {
		t.Errorf("Translate(zh-Hans-CN) = %q, want 你好", got)
	}
	if got := tr.Translate("zh-TW", "hi", nil); got != "Hello" {
		t.Errorf("Translate(zh-TW) with only zh loaded = %q, want Hello", got)
	}

	traditional := catalogFS(map[string]string{
		"en":      simpleCatalog("en", "Hello"),
		"zh":      simpleCatalog("zh", "你好"),
		"zh-Hant": simpleCatalog("zh-Hant", "您好"),
		"pt":      simpleCatalog("pt", "Olá"),
	})
	trHant := mustLoad(t, traditional, Config{Default: "en"})
	for _, header := range []string{"zh-TW", "zh-HK", "zh-MO", "zh-Hant-TW", "zh-Hant"} {
		if got := trHant.Negotiate(header); got != "zh-Hant" {
			t.Errorf("Negotiate(%q) with zh-Hant loaded = %q, want zh-Hant", header, got)
		}
	}
	if got := trHant.Negotiate("zh-Hans-CN"); got != "zh" {
		t.Errorf("Negotiate(zh-Hans-CN) with zh-Hant loaded = %q, want zh", got)
	}
	if got := trHant.Translate("zh-TW", "hi", nil); got != "您好" {
		t.Errorf("Translate(zh-TW) with zh-Hant loaded = %q, want 您好", got)
	}

	srFS := catalogFS(map[string]string{
		"en":      simpleCatalog("en", "Hello"),
		"sr":      simpleCatalog("sr", "Здраво"),
		"sr-Latn": simpleCatalog("sr-Latn", "Zdravo"),
	})
	sr := mustLoad(t, srFS, Config{Default: "en"})
	for header, want := range map[string]Language{
		"sr-Cyrl":    "sr",
		"sr-Cyrl-RS": "sr",
		"sr-RS":      "sr",
		"sr":         "sr",
		"sr-Latn":    "sr-Latn",
		"sr-Latn-RS": "sr-Latn",
		"sr-ME":      "sr-Latn",
	} {
		if got := sr.Negotiate(header); got != want {
			t.Errorf("Negotiate(%q) with sr/sr-Latn = %q, want %q", header, got, want)
		}
	}
	srOnly := mustLoad(t, catalogFS(map[string]string{
		"en": simpleCatalog("en", "Hello"),
		"sr": simpleCatalog("sr", "Здраво"),
	}), Config{Default: "en"})
	for _, header := range []string{"sr-Latn", "sr-Latn-RS", "sr-ME"} {
		if got := srOnly.Negotiate(header); got != "en" {
			t.Errorf("Negotiate(%q) with only sr = %q, want en", header, got)
		}
	}
	if got := srOnly.Negotiate("sr-Cyrl"); got != "sr" {
		t.Errorf("Negotiate(sr-Cyrl) with sr loaded = %q, want sr", got)
	}
}

func TestCatalogNamedWithLikelyScript(t *testing.T) {
	scripts := mustLoad(t, catalogFS(map[string]string{
		"en":      simpleCatalog("en", "Hello"),
		"zh-Hans": simpleCatalog("zh-Hans", "简体"),
		"zh-Hant": simpleCatalog("zh-Hant", "繁體"),
		"sr-Cyrl": simpleCatalog("sr-Cyrl", "Здраво"),
		"uz-Latn": simpleCatalog("uz-Latn", "Salom"),
	}), Config{Default: "en"})
	texts := map[string]string{
		"en":      "Hello",
		"zh-Hans": "简体",
		"zh-Hant": "繁體",
		"sr-Cyrl": "Здраво",
		"uz-Latn": "Salom",
	}
	for in, want := range map[string]string{
		"zh-CN": "zh-Hans", "zh": "zh-Hans", "zh-SG": "zh-Hans",
		"zh-TW": "zh-Hant", "zh-HK": "zh-Hant",
		"sr": "sr-Cyrl", "sr-RS": "sr-Cyrl", "sr-ME": "en", "sr-Latn": "en",
		"uz": "uz-Latn", "xx": "en", "x-team": "en",
	} {
		if got := scripts.Negotiate(in); string(got) != want {
			t.Errorf("Negotiate(%q) = %q, want %q", in, got, want)
		}
		if got := scripts.Translate(Language(in), "hi", nil); got != texts[want] {
			t.Errorf("Translate(%q) = %q, want %q", in, got, texts[want])
		}
	}
	if got := mustLoad(t, catalogFS(map[string]string{
		"en":      simpleCatalog("en", "Hello"),
		"zh":      simpleCatalog("zh", "你好"),
		"zh-Hans": simpleCatalog("zh-Hans", "简体"),
	}), Config{Default: "en"}).Negotiate("zh-CN"); got != "zh" {
		t.Errorf("with both names loaded zh-CN chose %q, want zh", got)
	}
}

func TestConfiguredFallbackWinsAndFallbackConfig(t *testing.T) {
	traditional := catalogFS(map[string]string{
		"en":      simpleCatalog("en", "Hello"),
		"zh":      simpleCatalog("zh", "你好"),
		"zh-Hant": simpleCatalog("zh-Hant", "您好"),
	})
	configured := mustLoad(t, traditional, Config{Default: "en", Fallbacks: map[Language]Language{"zh-TW": "zh"}})
	if got := configured.Negotiate("zh-TW"); got != "zh" {
		t.Errorf("configured zh-TW -> zh = %q, want zh", got)
	}
	configuredHant := mustLoad(t, catalogFS(map[string]string{
		"en": simpleCatalog("en", "Hello"),
		"zh": simpleCatalog("zh", "你好"),
	}), Config{Default: "en", Fallbacks: map[Language]Language{"zh-Hant": "zh"}})
	if got := configuredHant.Negotiate("zh-TW"); got != "zh" {
		t.Errorf("configured zh-Hant -> zh for zh-TW = %q, want zh", got)
	}
	if got := configuredHant.Translate("zh-TW", "hi", nil); got != "你好" {
		t.Errorf("configured zh-TW translate = %q", got)
	}
	// Configured edge runs before the automatic parent.
	ptFS := catalogFS(map[string]string{
		"en":    simpleCatalog("en", "Hello"),
		"pt":    simpleCatalog("pt", "Olá"),
		"pt-PT": simpleCatalog("pt-PT", "Olá de Portugal"),
	})
	pt := mustLoad(t, ptFS, Config{Default: "en", Fallbacks: map[Language]Language{"pt-AO": "pt-PT"}})
	if got := pt.Translate("pt-AO", "hi", nil); got != "Olá de Portugal" {
		t.Errorf("pt-AO configured to pt-PT = %q", got)
	}
	// Keys and targets are normalized.
	normalized := mustLoad(t, catalogFS(map[string]string{
		"en": simpleCatalog("en", "Hello"),
		"pl": simpleCatalog("pl", "Cześć"),
	}), Config{Default: "en", Fallbacks: map[Language]Language{"pt_br": "PL"}})
	if got := normalized.Translate("pt-BR", "hi", nil); got != "Cześć" {
		t.Errorf("normalized fallback = %q, want Cześć", got)
	}
	// nb and no are independent unless configured.
	nbFS := catalogFS(map[string]string{"en": simpleCatalog("en", "Hello"), "no": simpleCatalog("no", "Hei")})
	nb := mustLoad(t, nbFS, Config{Default: "en"})
	if got := nb.Negotiate("nb"); got != "en" {
		t.Errorf("nb without configuration = %q, want en", got)
	}
	if got := nb.Translate("nb", "hi", nil); got != "Hello" {
		t.Errorf("Translate(nb) = %q, want Hello", got)
	}
	nbConfigured := mustLoad(t, nbFS, Config{Default: "en", Fallbacks: map[Language]Language{"nb": "no"}})
	if got := nbConfigured.Negotiate("nb"); got != "no" {
		t.Errorf("nb -> no = %q", got)
	}

	base := catalogFS(map[string]string{"en": simpleCatalog("en", "Hello"), "pt": simpleCatalog("pt", "Olá"), "pl": simpleCatalog("pl", "Cześć")})
	badConfigs := []Config{
		{Default: "en", Fallbacks: map[Language]Language{"": "pt"}},
		{Default: "en", Fallbacks: map[Language]Language{"pt": ""}},
		{Default: "en", Fallbacks: map[Language]Language{"bad tag": "pl"}},
		{Default: "en", Fallbacks: map[Language]Language{"pt": "bad tag"}},
		{Default: "en", Fallbacks: map[Language]Language{"en": "pt"}},
		{Default: "en", Fallbacks: map[Language]Language{"pt-BR": "pl", "pt_br": "en"}},
		{Default: "en", Fallbacks: map[Language]Language{"pt": "pt"}},
		{Default: "en", Fallbacks: map[Language]Language{"pt": "pl", "pl": "pt"}},
	}
	for i, cfg := range badConfigs {
		_, err := Load(base, cfg)
		if !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("bad config %d error = %v, want ErrInvalidConfig", i, err)
		}
	}
}

func TestChainsTerminate(t *testing.T) {
	tr := mustLoad(t, catalogFS(map[string]string{
		"en": simpleCatalog("en", "Hello"),
		"zh": simpleCatalog("zh", "你好"),
	}), Config{Default: "en"})
	chain := tr.chainFor("zh")
	seen := map[Language]bool{}
	for _, lang := range chain {
		if seen[lang] {
			t.Fatalf("chain for zh contains duplicate %q: %v", lang, chain)
		}
		seen[lang] = true
	}
	if !seen["zh"] || !seen["zh-Hans"] || !seen["en"] {
		t.Errorf("chain for zh = %v, want zh, zh-Hans and en terminal", chain)
	}
	// Even a hand-built cycle terminates through the visited set.
	cyclic := &Translator{defaultLang: "en", fallbacks: map[Language]Language{"a": "b", "b": "a"}}
	cycleChain := cyclic.chainFor("a")
	if len(cycleChain) != 3 || cycleChain[0] != "a" || cycleChain[1] != "b" || cycleChain[2] != "en" {
		t.Errorf("cyclic chain = %v, want [a b en]", cycleChain)
	}
}

func TestParentProfileAcrossConfiguredEdges(t *testing.T) {
	// A default catalog reached through an explicit configured edge ends the chain.
	tr := mustLoad(t, catalogFS(map[string]string{
		"en": simpleCatalog("en", "Hello"),
		"pt": simpleCatalog("pt", "Olá"),
	}), Config{Default: "en", Fallbacks: map[Language]Language{"pt-BR": "en"}})
	if got := tr.Translate("pt-BR", "hi", nil); got != "Hello" {
		t.Errorf("pt-BR -> en = %q, want Hello", got)
	}
	if got := tr.Negotiate("pt-BR"); got != "en" {
		t.Errorf("Negotiate pt-BR with configured en = %q, want en", got)
	}
}
