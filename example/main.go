package main

import (
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/concertalis/forms"
	"github.com/concertalis/translation"
	"github.com/concertalis/validator"
)

//go:embed catalogs/*.json
var embeddedCatalogs embed.FS

type Signup struct {
	Email string
	Age   int
}

func signupSchema() *validator.Schema[Signup] {
	schema := validator.NewSchema[Signup]("signup")
	_ = schema.Add(
		validator.Bind(validator.Required[string]("email"), func(u Signup) validator.Field[string] {
			return forms.Value(u.Email)
		}),
		validator.Bind(validator.Length[string]("email", 3, 12), func(u Signup) validator.Field[string] {
			return forms.Value(u.Email)
		}),
	)
	return schema
}

// paramsToArgs keeps validator.enum's repeated value parameters in order and
// joins them into one display argument: "A, B, C".
func paramsToArgs(params validator.Params) translation.Args {
	args := make(translation.Args, len(params))
	var values []string
	for _, p := range params {
		if p.Name == "value" {
			values = append(values, p.Value)
			continue
		}
		if n, err := strconv.ParseInt(p.Value, 10, 64); err == nil {
			args[p.Name] = translation.Int(n)
		} else {
			args[p.Name] = translation.Text(p.Value)
		}
	}
	if len(values) > 0 {
		args["value"] = translation.Text(strings.Join(values, ", "))
	}
	return args
}

// formsTranslator adapts a language-bound translator to forms.TranslateFunc.
// forms v0.1.0 supplies no context, so one form is built per language. Lookup
// returns "" for a key no catalog has, letting forms show its own English text
// instead of a missing marker.
func formsTranslator(tr *translation.Translator, lang translation.Language) forms.TranslateFunc {
	return func(key string, params validator.Params) string {
		text, _ := tr.Lookup(lang, key, paramsToArgs(params))
		return text
	}
}

type App struct {
	tr       *translation.Translator
	forms    map[translation.Language]*forms.Form[Signup]
	template *template.Template
}

type pageData struct {
	AgeValue     string
	Greeting     string
	Inbox        string
	Place        string
	Lang         translation.Language
	LabelEmail   string
	LabelAge     string
	LabelSubmit  string
	FormValue    string
	AgeError     string
	FieldError   string
	LinkParts    []translation.Part
	AgeInvalid   bool
	FieldInvalid bool
	Submitted    bool
	Valid        bool
}

func newApp(tr *translation.Translator) (*App, error) {
	app := &App{
		tr:    tr,
		forms: make(map[translation.Language]*forms.Form[Signup]),
	}
	for _, lang := range tr.Languages() {
		form, err := forms.New(forms.Config[Signup]{
			ID:        "signup",
			Action:    "/?lang=" + string(lang),
			CSRF:      forms.CSRFNone,
			Schema:    signupSchema(),
			Translate: formsTranslator(tr, lang),
		},
			forms.Email("email", tr.Translate(lang, "form.email", nil), func(u *Signup) *string { return &u.Email }),
			forms.Number("age", tr.Translate(lang, "form.age", nil), func(u *Signup) *int { return &u.Age }),
		)
		if err != nil {
			return nil, err
		}
		app.forms[lang] = form
	}
	app.template = template.Must(template.New("page").Parse(pageTemplate))
	return app, nil
}

func (a *App) pageData(r *http.Request, lang translation.Language, state *forms.State[Signup], submitted bool) pageData {
	name := r.URL.Query().Get("name")
	if name == "" {
		name = "Ana"
	}
	count := 3
	if raw := r.URL.Query().Get("n"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			count = parsed
		}
	}
	place := 2
	if raw := r.URL.Query().Get("p"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			place = parsed
		}
	}
	data := pageData{
		Lang:        lang,
		Greeting:    a.tr.Translate(lang, "app.greeting", translation.Args{"name": translation.Text(name)}),
		Inbox:       a.tr.Translate(lang, "app.inbox", translation.Args{"count": translation.Int(int64(count))}),
		Place:       a.tr.Translate(lang, "app.place", translation.Args{"place": translation.Int(int64(place))}),
		LinkParts:   a.tr.Parts(lang, "docs.read", translation.Args{"guide": translation.Text("Concertalis")}),
		LabelEmail:  a.tr.Translate(lang, "form.email", nil),
		LabelAge:    a.tr.Translate(lang, "form.age", nil),
		LabelSubmit: a.tr.Translate(lang, "form.submit", nil),
		Submitted:   submitted,
		Valid:       state.Valid,
	}
	for _, field := range state.Fields {
		switch field.Name {
		case "email":
			data.FormValue = field.Value
			data.FieldInvalid = field.Invalid
			if len(field.Errors) > 0 {
				data.FieldError = field.Errors[0].Message
			}
		case "age":
			data.AgeValue = field.Value
			data.AgeInvalid = field.Invalid
			if len(field.Errors) > 0 {
				data.AgeError = field.Errors[0].Message
			}
		}
	}
	return data
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	lang := a.tr.Negotiate(r.Header.Get("Accept-Language"), translation.Language(r.URL.Query().Get("lang")))
	w.Header().Set("Vary", "Accept-Language")
	w.Header().Set("Content-Language", string(lang))
	form := a.forms[lang]
	if form == nil {
		form = a.forms[a.tr.Languages()[0]]
	}
	var state *forms.State[Signup]
	submitted := false
	status := http.StatusOK
	if r.Method == http.MethodPost {
		submitted = true
		var err error
		state, err = form.Read(r)
		if err != nil {
			http.Error(w, translationError(a.tr, lang, err), forms.StatusOf(err))
			return
		}
		if !state.Valid {
			status = http.StatusUnprocessableEntity
		}
	} else {
		var err error
		state, err = form.Blank()
		if err != nil {
			http.Error(w, translationError(a.tr, lang, err), forms.StatusOf(err))
			return
		}
	}
	defer func() {
		if state != nil {
			_ = state.Close()
		}
	}()
	data := a.pageData(r, lang, state, submitted)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = a.template.Execute(w, data)
}

func translationError(tr *translation.Translator, lang translation.Language, err error) string {
	if reqErr, ok := errors.AsType[*forms.RequestError](err); ok && reqErr.Key != "" {
		if text, ok := tr.Lookup(lang, reqErr.Key, nil); ok {
			return text
		}
	}
	return "The form could not be read."
}

const pageTemplate = `<!doctype html>
<html lang="{{.Lang}}" dir="auto">
<head><meta charset="utf-8"><title>{{.Greeting}}</title></head>
<body>
<p>{{.Greeting}}</p>
<p>{{.Inbox}}</p>
<p>{{.Place}}</p>
<p>{{range .LinkParts}}{{if eq .Arg "guide"}}<a href="/guide">{{.Text}}</a>{{else}}{{.Text}}{{end}}{{end}}</p>
<form method="post" action="/?lang={{.Lang}}">
<label for="email">{{.LabelEmail}}</label>
<input id="email" name="email" value="{{.FormValue}}" aria-invalid="{{.FieldInvalid}}">
{{if .FieldError}}<p class="error">{{.FieldError}}</p>{{end}}
<label for="age">{{.LabelAge}}</label>
<input id="age" name="age" value="{{.AgeValue}}" aria-invalid="{{.AgeInvalid}}">
{{if .AgeError}}<p class="error">{{.AgeError}}</p>{{end}}
<button type="submit">{{.LabelSubmit}}</button>
</form>
</body>
</html>
`

func main() {
	sub, err := fs.Sub(embeddedCatalogs, "catalogs")
	if err != nil {
		panic(err)
	}
	tr, err := translation.Load(sub, translation.Config{
		Default:   "en",
		OnProblem: func(p translation.Problem) { fmt.Printf("translation problem: %+v\n", p) },
	})
	if err != nil {
		panic(err)
	}
	app, err := newApp(tr)
	if err != nil {
		panic(err)
	}
	server := &http.Server{Addr: "127.0.0.1:8080", Handler: app, ReadHeaderTimeout: 5 * time.Second}
	fmt.Println("open http://127.0.0.1:8080/?lang=pl")
	if err := server.ListenAndServe(); err != nil {
		panic(err)
	}
}
