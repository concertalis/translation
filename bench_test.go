package translation

import "testing"

func BenchmarkTranslateSimple(b *testing.B) {
	tr, err := Load(testFS(), Config{Default: "en"})
	if err != nil {
		b.Fatal(err)
	}
	args := Args{"name": Text("Ana")}
	b.ReportAllocs()
	for b.Loop() {
		_ = tr.Translate("pt-BR", keyGreeting, args)
	}
}

func BenchmarkTranslateLoadedLanguage(b *testing.B) {
	tr, err := Load(testFS(), Config{Default: "en"})
	if err != nil {
		b.Fatal(err)
	}
	args := Args{"name": Text("Ana")}
	b.ReportAllocs()
	for b.Loop() {
		_ = tr.Translate("pt", keyGreeting, args)
	}
}

func BenchmarkTranslatePlural(b *testing.B) {
	tr, err := Load(testFS(), Config{Default: "en"})
	if err != nil {
		b.Fatal(err)
	}
	args := Args{"count": Int(5)}
	b.ReportAllocs()
	for b.Loop() {
		_ = tr.Translate("pl", "app.inbox", args)
	}
}

func BenchmarkNegotiate(b *testing.B) {
	tr, err := Load(testFS(), Config{Default: "en"})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = tr.Negotiate("pl;q=0.9,pt-BR;q=0.8,en;q=0.5", "pt")
	}
}
