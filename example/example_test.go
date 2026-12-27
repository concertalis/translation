package main

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/concertalis/translation"
	"github.com/concertalis/validator"
)

func loadExample(t *testing.T, catalogs fs.FS) *App {
	t.Helper()
	tr, err := translation.Load(catalogs, translation.Config{Default: "en"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	app, err := newApp(tr)
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}
	return app
}

func TestPagesInThreeLanguages(t *testing.T) {
	sub, err := fs.Sub(embeddedCatalogs, "catalogs")
	if err != nil {
		t.Fatal(err)
	}
	app := loadExample(t, sub)
	cases := []struct {
		name    string
		target  string
		header  string
		wantLan string
		want    []string
		status  int
	}{
		{
			name:    "english",
			target:  "/?name=Ana&n=2&p=21",
			header:  "en-US,en;q=0.9",
			want:    []string{"Hello, Ana!", "2 messages", "21st place", "Read the", "Concertalis", "Email address"},
			wantLan: "en",
			status:  http.StatusOK,
		},
		{
			name:    "portuguese from pt-BR fallback",
			target:  "/?name=Ana&n=2&p=1",
			header:  "pt-BR,pt;q=0.9,en;q=0.5",
			want:    []string{"Olá, Ana!", "2 mensagens", "1.º lugar", "Leia o", "Endereço de e-mail"},
			wantLan: "pt",
			status:  http.StatusOK,
		},
		{
			name:    "polish",
			target:  "/?name=Ana&n=5&p=3",
			header:  "pl,en;q=0.5",
			want:    []string{"Cześć, Ana!", "5 wiadomości", "3. miejsce", "Szczegóły", "Adres e-mail"}, //nolint:misspell // Polish for address
			wantLan: "pl",
			status:  http.StatusOK,
		},
		{
			name:    "portuguese million many form",
			target:  "/?n=1000000&lang=pt",
			header:  "en",
			want:    []string{"1000000 mensagens"},
			wantLan: "pt",
			status:  http.StatusOK,
		},
		{
			name:    "explicit query language beats header",
			target:  "/?lang=pl",
			header:  "pt",
			want:    []string{"Cześć, Ana!"},
			wantLan: "pl",
			status:  http.StatusOK,
		},
		{
			name:    "hostile header ignored",
			target:  "/",
			header:  strings.Repeat("pl;q=1,", 600),
			want:    []string{"Hello, Ana!"},
			wantLan: "en",
			status:  http.StatusOK,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			req.Header.Set("Accept-Language", tc.header)
			rec := httptest.NewRecorder()
			app.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body.String())
			}
			body := rec.Body.String()
			for _, want := range tc.want {
				if !strings.Contains(body, want) {
					t.Errorf("body missing %q:\n%s", want, body)
				}
			}
			if got := rec.Header().Get("Content-Language"); got != tc.wantLan || rec.Header().Get("Vary") != "Accept-Language" {
				t.Errorf("headers = Content-Language %q, Vary %q; want %q and Accept-Language", got, rec.Header().Get("Vary"), tc.wantLan)
			}
		})
	}
}

func TestValidationErrorTranslated(t *testing.T) {
	sub, err := fs.Sub(embeddedCatalogs, "catalogs")
	if err != nil {
		t.Fatal(err)
	}
	app := loadExample(t, sub)
	cases := []struct {
		lang   string
		header string
		want   string
	}{
		{"en", "en", "Use between 3 and 12 characters."},
		{"pt", "pt-BR", "Use entre 3 e 12 caracteres."},
		{"pl", "pl", "Użyj od 3 do 12 znaków."},
	}
	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			form := url.Values{"email": {"ab"}}
			req := httptest.NewRequest(http.MethodPost, "/?lang="+tc.lang, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Accept-Language", tc.header)
			rec := httptest.NewRecorder()
			app.ServeHTTP(rec, req)
			body := rec.Body.String()
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422: %s", rec.Code, body)
			}
			if !strings.Contains(body, tc.want) {
				t.Fatalf("body missing %q:\n%s", tc.want, body)
			}
			if !strings.Contains(body, `aria-invalid="true"`) {
				t.Fatalf("field not invalid:\n%s", body)
			}
		})
	}
}

func TestArgumentMarkupEscapedAndNotReparsed(t *testing.T) {
	sub, err := fs.Sub(embeddedCatalogs, "catalogs")
	if err != nil {
		t.Fatal(err)
	}
	app := loadExample(t, sub)
	req := httptest.NewRequest(http.MethodGet, "/?name=%3Cb%3E%7Bcount%7D%3C%2Fb%3E", nil)
	req.Header.Set("Accept-Language", "en")
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	body := rec.Body.String()
	if strings.Contains(body, "<b>{count}</b>") {
		t.Fatalf("argument markup was not escaped:\n%s", body)
	}
	if !strings.Contains(body, "&lt;b&gt;{count}&lt;/b&gt;") {
		t.Fatalf("expected escaped literal argument:\n%s", body)
	}
}

func TestFieldErrorAndValueEscaped(t *testing.T) {
	sub, err := fs.Sub(embeddedCatalogs, "catalogs")
	if err != nil {
		t.Fatal(err)
	}
	app := loadExample(t, sub)
	hostile := `<script>alert(1)</script>`
	form := url.Values{"email": {hostile}}
	req := httptest.NewRequest(http.MethodPost, "/?lang=en", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, hostile) {
		t.Fatalf("hostile field value or error was not escaped:\n%s", body)
	}
	if !strings.Contains(body, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatalf("expected escaped field value:\n%s", body)
	}
	if !strings.Contains(body, "Use between 3 and 12 characters.") {
		t.Fatalf("translated field error missing:\n%s", body)
	}
}

func TestCompleteCatalogsHaveNoFindings(t *testing.T) {
	sub, err := fs.Sub(embeddedCatalogs, "catalogs")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := translation.Load(sub, translation.Config{Default: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if findings := tr.Check(); len(findings) != 0 {
		t.Fatalf("catalog findings: %+v", findings)
	}
}

func TestCheckGapAndTranslateMarker(t *testing.T) {
	en := `{"schema":"concertalis.translation/v1","language":"en","messages":{"app.greeting":"Hello, {name}!","app.extra":"Extra"}}`
	pt := `{"schema":"concertalis.translation/v1","language":"pt","messages":{"app.greeting":"Olá, {name}!"}}`
	tr, err := translation.Load(fstest.MapFS{
		"en.json": &fstest.MapFile{Data: []byte(en)},
		"pt.json": &fstest.MapFile{Data: []byte(pt)},
	}, translation.Config{Default: "en"})
	if err != nil {
		t.Fatal(err)
	}
	findings := tr.Check()
	if len(findings) != 1 || findings[0].Language != "pt" || findings[0].Key != "app.extra" || findings[0].Kind != translation.MissingTranslation {
		t.Fatalf("Check = %+v", findings)
	}
	if got := tr.Translate("pt", "app.missing_everywhere", nil); got != `[[missing:"app.missing_everywhere"]]` {
		t.Fatalf("missing key text = %q", got)
	}
	if text, ok := tr.Lookup("pt", "app.missing_everywhere", nil); ok || text != "" {
		t.Fatalf("Lookup missing = %q, %v", text, ok)
	}
	if text, ok := tr.Lookup("pt", "app.extra", nil); !ok || text != "Extra" {
		t.Fatalf("Lookup fallback = %q, %v", text, ok)
	}
}

func TestFormsOnlyKeyFallsBack(t *testing.T) {
	sub, err := fs.Sub(embeddedCatalogs, "catalogs")
	if err != nil {
		t.Fatal(err)
	}
	app := loadExample(t, sub)
	for _, lang := range app.tr.Languages() {
		if got := formsTranslator(app.tr, lang)("forms.invalid_number", nil); got != "" {
			t.Errorf("%s forms.invalid_number should return empty so forms falls back, got %q", lang, got)
		}
	}
}

func TestFormsOnlyKeyFallsBackInAllLanguages(t *testing.T) {
	sub, err := fs.Sub(embeddedCatalogs, "catalogs")
	if err != nil {
		t.Fatal(err)
	}
	app := loadExample(t, sub)
	labels := map[string]string{"en": "Age", "pt": "Idade", "pl": "Wiek"}
	for _, lang := range []string{"en", "pt", "pl"} {
		t.Run(lang, func(t *testing.T) {
			form := url.Values{"email": {"ana@x.co"}, "age": {"abc"}}
			req := httptest.NewRequest(http.MethodPost, "/?lang="+lang, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			app.ServeHTTP(rec, req)
			body := rec.Body.String()
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422: %s", rec.Code, body)
			}
			if !strings.Contains(body, "Enter a valid number.") {
				t.Fatalf("forms fallback sentence missing:\n%s", body)
			}
			if strings.Contains(body, "[[missing:") {
				t.Fatalf("missing marker leaked into page:\n%s", body)
			}
			if !strings.Contains(body, labels[lang]) {
				t.Fatalf("translated age label %q missing:\n%s", labels[lang], body)
			}
		})
	}
}

func TestValidSubmission(t *testing.T) {
	sub, err := fs.Sub(embeddedCatalogs, "catalogs")
	if err != nil {
		t.Fatal(err)
	}
	app := loadExample(t, sub)
	form := url.Values{"email": {"ana@x.co"}, "age": {"30"}}
	req := httptest.NewRequest(http.MethodPost, "/?lang=pt", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, body)
	}
	if strings.Contains(body, `class="error"`) || strings.Contains(body, `aria-invalid="true"`) {
		t.Fatalf("valid form reported an error:\n%s", body)
	}
	if !strings.Contains(body, "Endereço de e-mail") {
		t.Fatalf("Portuguese label missing:\n%s", body)
	}
}

func TestEnumParamsJoinedInOrder(t *testing.T) {
	sub, err := fs.Sub(embeddedCatalogs, "catalogs")
	if err != nil {
		t.Fatal(err)
	}
	app := loadExample(t, sub)
	params := validator.Params{
		{Name: "value", Value: "A"},
		{Name: "value", Value: "B"},
		{Name: "value", Value: "C"},
	}
	want := map[translation.Language]string{
		"en": "Choose one of: A, B, C.",
		"pt": "Escolha uma opção: A, B, C.",
		"pl": "Wybierz jedną z opcji: A, B, C.",
	}
	for _, lang := range app.tr.Languages() {
		got := formsTranslator(app.tr, lang)(string(validator.MessageEnum), params)
		if got != want[lang] {
			t.Errorf("%s enum = %q, want %q", lang, got, want[lang])
		}
	}
}

func TestContextLanguageAndTestLanguage(t *testing.T) {
	sub, err := fs.Sub(embeddedCatalogs, "catalogs")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := translation.Load(sub, translation.Config{Default: "en"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := translation.WithLanguage(t.Context(), "pl")
	if got := tr.TranslateContext(ctx, "app.greeting", translation.Args{"name": translation.Text("Ana")}); got != "Cześć, Ana!" {
		t.Fatalf("TranslateContext = %q", got)
	}
	if got := tr.Translate(translation.TestLanguage, "app.greeting", translation.Args{"name": translation.Text("Ana")}); !strings.HasPrefix(got, "⟦app.greeting⟧ ") {
		t.Fatalf("test language = %q", got)
	}
}
