package translation

import (
	"strings"
	"testing"
)

func TestNegotiatePreferredOrderAndWeights(t *testing.T) {
	tr := mustLoad(t, testFS(), Config{Default: "en"})
	cases := []struct {
		header    string
		want      Language
		preferred []Language
	}{
		{header: "pt-BR,pt;q=0.9,en;q=0.5", preferred: nil, want: "pt"},
		{header: "pl;q=0.9,pt;q=0.9", preferred: nil, want: "pl"},
		{header: "pt;q=0.9,pl;q=0.9", preferred: nil, want: "pt"},
		{header: "en;q=0.9,pl;q=0.8", preferred: []Language{"pt"}, want: "pt"},
		{header: "", preferred: []Language{"pt", "pl"}, want: "pt"},
		{header: "", preferred: []Language{"xx", "pl"}, want: "pl"},
		{header: "", preferred: []Language{"bad tag", "pl"}, want: "pl"},
		{header: "", preferred: []Language{"pt-BR"}, want: "pt"},
		{header: "en;q=0.5", preferred: []Language{"ja", "pt"}, want: "pt"},
		{header: "ja,fr;q=0.8", preferred: nil, want: "en"},
		{header: "*;q=0.1,pl;q=0.9", preferred: nil, want: "pl"},
		{header: "*;q=1", preferred: nil, want: "en"},
		{header: "garbage!!", preferred: nil, want: "en"},
		{header: "garbage!!, pl;q=0.7", preferred: nil, want: "pl"},
		{header: "pl;q=2,pt;q=0.5", preferred: nil, want: "pt"},
		{header: "pl;q=0.1234,pt;q=0.5", preferred: nil, want: "pt"},
		{header: "pl;q=1.001,pt;q=0.5", preferred: nil, want: "pt"},
		{header: "pl;q=.5,pt;q=0.5", preferred: nil, want: "pt"},
		{header: "pl;q=0,pt;q=0.5", preferred: nil, want: "pt"},
		{header: "pl;q=0.5,pt;q=0.5", preferred: nil, want: "pl"},
		{header: "pt;q=0.5,pl;q=0.5", preferred: nil, want: "pt"},
		{header: "en;q=0,*", preferred: nil, want: "pl"},
		{header: "*,en;q=0", preferred: nil, want: "pl"},
		{header: "de-x-team", preferred: []Language{"pt"}, want: "pt"},
	}
	for _, tc := range cases {
		if got := tr.Negotiate(tc.header, tc.preferred...); got != tc.want {
			t.Errorf("Negotiate(%q, %v) = %q, want %q", tc.header, tc.preferred, got, tc.want)
		}
	}
	// Strict preferred tags do not accept variants or extensions.
	deFS := catalogFS(map[string]string{
		"en": simpleCatalog("en", "Hello"),
		"de": simpleCatalog("de", "Hallo"),
		"pl": simpleCatalog("pl", "Cześć"),
	})
	de := mustLoad(t, deFS, Config{Default: "en"})
	if got := de.Negotiate("pl", "de-CH-1996"); got != "pl" {
		t.Errorf("variant preferred tag = %q, want pl", got)
	}
	if got := de.Negotiate("de-CH-1996"); got != "de" {
		t.Errorf("header variant = %q, want de", got)
	}
	// An unresolved preferred language does not stop the header search.
	zhFS := catalogFS(map[string]string{
		"en": simpleCatalog("en", "Hello"),
		"zh": simpleCatalog("zh", "你好"),
		"pl": simpleCatalog("pl", "Cześć"),
	})
	zh := mustLoad(t, zhFS, Config{Default: "en"})
	if got := zh.Negotiate("pl", "zh-TW"); got != "pl" {
		t.Errorf("unresolved preferred zh-TW = %q, want pl", got)
	}
	if got := zh.Negotiate("zh-TW", "pt"); got != "en" {
		t.Errorf("zh-TW with no zh-Hant must not resolve to zh: got %q", got)
	}
}

func TestHeaderVariantAndExtension(t *testing.T) {
	tr := mustLoad(t, catalogFS(map[string]string{
		"en": simpleCatalog("en", "Hello"),
		"pt": simpleCatalog("pt", "Olá"),
		"de": simpleCatalog("de", "Hallo"),
	}), Config{Default: "en"})
	cases := map[string]Language{
		"de-CH-1996":                        "de",
		"de-1996":                           "de",
		"pt-BR-u-ca-gregory":                "pt",
		"pt-BR-u-ca-gregory,en;q=0.5":       "pt",
		"de-CH-1996,fr;q=0.5":               "de",
		"en-US-u-hc-h12":                    "en",
		"de-CH-1996-x-team":                 "de",
		"pt-BR-u-ca-gregory;q=0.9,de;q=0.5": "pt",
		"de--1996":                          "en",
		"pt-BR-":                            "en",
		"de_DE":                             "de",
		"de-x-team":                         "de",
		"x-team":                            "en",
	}
	for header, want := range cases {
		if got := tr.Negotiate(header); got != want {
			t.Errorf("Negotiate(%q) = %q, want %q", header, got, want)
		}
	}
	withRegion := mustLoad(t, catalogFS(map[string]string{
		"en":    simpleCatalog("en", "Hello"),
		"de":    simpleCatalog("de", "Hallo"),
		"de-CH": simpleCatalog("de-CH", "Grüezi"),
	}), Config{Default: "en"})
	if got := withRegion.Negotiate("de-CH-1996"); got != "de-CH" {
		t.Errorf("Negotiate(de-CH-1996) with de-CH loaded = %q, want de-CH", got)
	}
}

func TestNegotiateExclusionCoversLongerTags(t *testing.T) {
	tr := mustLoad(t, catalogFS(map[string]string{
		"en":    simpleCatalog("en", "Hello"),
		"en-GB": simpleCatalog("en-GB", "Hello UK"),
		"pt":    simpleCatalog("pt", "Olá"),
	}), Config{Default: "en"})
	cases := map[string]Language{
		"en;q=0, *":              "pt",
		"*, en;q=0":              "pt",
		"en;q=0, en-GB":          "en-GB",
		"en;q=0, en-GB;q=0.5, *": "en-GB",
		"en;q=0, *;q=0.5":        "pt",
		"en-GB;q=0, *":           "en",
		"en;q=0, en-GB;q=0":      "en",
		"en;q=0, *;q=0":          "en",
	}
	for header, want := range cases {
		if got := tr.Negotiate(header); got != want {
			t.Errorf("Negotiate(%q) with en/en-GB/pt = %q, want %q", header, got, want)
		}
	}
	if got := tr.Negotiate("en;q=0, *", "en"); got != "en" {
		t.Errorf("explicit preferred en must beat en;q=0: got %q", got)
	}
	onlyGB := mustLoad(t, catalogFS(map[string]string{
		"en":    simpleCatalog("en", "Hello"),
		"en-GB": simpleCatalog("en-GB", "Hello UK"),
	}), Config{Default: "en"})
	if got := onlyGB.Negotiate("en;q=0, *"); got != "en" {
		t.Errorf("all languages excluded = %q, want default en", got)
	}
	ptDefault := mustLoad(t, catalogFS(map[string]string{
		"pt": simpleCatalog("pt", "Olá"),
		"en": simpleCatalog("en", "Hello"),
	}), Config{Default: "pt"})
	if got := ptDefault.Negotiate("en;q=0, en-GB"); got != "pt" {
		t.Errorf("positive en-GB resolves to excluded en = %q, want pt", got)
	}
	simple := mustLoad(t, catalogFS(map[string]string{
		"en": simpleCatalog("en", "Hello"),
		"pt": simpleCatalog("pt", "Olá"),
	}), Config{Default: "en"})
	for header, want := range map[string]Language{
		"en;q=0, *":       "pt",
		"*, en;q=0":       "pt",
		"pt;q=0, *":       "en",
		"*":               "en",
		"en;q=0, *;q=0":   "en",
		"en;q=0, *;q=0.5": "pt",
	} {
		if got := simple.Negotiate(header); got != want {
			t.Errorf("Negotiate(%q) = %q, want %q", header, got, want)
		}
	}
	if got := simple.Negotiate("en;q=0, *", "en"); got != "en" {
		t.Errorf("preferred en beat exclusion = %q, want en", got)
	}
}

func TestNegotiateHostileHeadersAndLimits(t *testing.T) {
	tr := mustLoad(t, testFS(), Config{Default: "en"})
	loaded := map[Language]bool{}
	for _, lang := range tr.Languages() {
		loaded[lang] = true
	}
	oversized := strings.Repeat("pl;q=1,", 600)
	if len(oversized) <= MaxAcceptLanguageBytes {
		t.Fatal("test header is not oversized")
	}
	if got := tr.Negotiate(oversized); got != "en" {
		t.Errorf("oversized header = %q, want default en", got)
	}
	if got := tr.Negotiate(oversized, "pt"); got != "pt" {
		t.Errorf("oversized header with preferred = %q, want pt", got)
	}
	if got := tr.Negotiate(strings.Repeat("pl;q=1,", 16) + "pt"); got != "pl" {
		t.Errorf("16 ranges cap = %q, want pl", got)
	}
	if got := tr.Negotiate(strings.Repeat("xx;q=1,", 16) + "pl"); got != "en" {
		t.Errorf("17th range ignored = %q, want en", got)
	}
	longTag := strings.Repeat("a", 65)
	if got := tr.Negotiate(longTag + ",pl;q=0.5"); got != "pl" {
		t.Errorf("overlong tag skipped = %q, want pl", got)
	}
	if got := tr.Negotiate(longTag); got != "en" {
		t.Errorf("overlong tag only = %q, want en", got)
	}
	yes := strings.Repeat("pl;q=1,", MaxAcceptLanguageBytes/len("pl;q=1,")+2)
	hostile := []string{
		"", ",", ",,", ";", "pl;", "pl;q", "pl;q=", "pl;q=abc", "pl;q=1.000",
		"pl;q=0.000", "pl;q=-1", "pl;q=1.1", "*;q=0", "*;q=0.5", "**",
		"garbage!!", "pl;q=0.9,garbage!!", "pl;q=0.9,", ",pl;q=0.9",
		longTag, longTag + ";q=1", yes, strings.Repeat("pl,", 500),
		"pl;q=0.9;level=1", "pl;q=\"0.9\"", "x-private", "und-x-test",
	}
	for _, header := range hostile {
		got := tr.Negotiate(header)
		if !loaded[got] {
			t.Errorf("Negotiate(%q) = %q, not a loaded language", header, got)
		}
	}
	if got := tr.Negotiate(strings.Repeat("pl;q=1,", 16)); got != "pl" {
		t.Errorf("exact 16 pl ranges = %q, want pl", got)
	}
}
