package translation

import (
	"bytes"
	"html/template"
	"reflect"
	"strings"
	"testing"
)

func TestArgumentsAndCatalogTextArePlainData(t *testing.T) {
	tr := mustLoad(t, testFS(), Config{Default: "en"})
	arg := `{count} } <b> "quoted" https://example.com/?a=1&b=2`
	got := tr.Translate("en", "app.greeting", Args{"name": Text(arg)})
	if got != "Hello, "+arg+"!" {
		t.Fatalf("argument was altered: %q", got)
	}
	if strings.Contains(got, "&lt;") {
		t.Fatal("plain translation escaped HTML, which is the template's job")
	}
	parts := tr.Parts("en", "app.greeting", Args{"name": Text(arg)})
	if len(parts) != 3 || parts[0].Text != "Hello, " || parts[1].Arg != "name" || parts[1].Text != arg || parts[2].Text != "!" {
		t.Errorf("Parts = %+v", parts)
	}
	if reflect.TypeOf(Part{}.Text) != reflect.TypeFor[string]() {
		t.Error("Part.Text is not a plain string")
	}

	tmpl := template.Must(template.New("t").Parse(
		`<p>{{.Greeting}}</p><p>{{range .Parts}}{{if eq .Arg "guide"}}<a href="/guide">{{.Text}}</a>{{else}}{{.Text}}{{end}}{{end}}</p>`))
	var buf bytes.Buffer
	data := struct {
		Greeting string
		Parts    []Part
	}{
		Greeting: tr.Translate("en", "app.greeting", Args{"name": Text("<b>{count}</b>")}),
		Parts:    tr.Parts("en", "docs.read", Args{"guide": Text("Concertalis")}),
	}
	if err := tmpl.Execute(&buf, data); err != nil {
		t.Fatal(err)
	}
	want := `<p>Hello, &lt;b&gt;{count}&lt;/b&gt;!</p><p>Read the <a href="/guide">Concertalis</a> for details.</p>`
	if buf.String() != want {
		t.Errorf("html/template output = %q, want %q", buf.String(), want)
	}
}

func TestRTLAndBidiPassThrough(t *testing.T) {
	tr := loadOneMessage(t, "en", `a {x} b`)
	rtl := "שלום\u202Eabc\u2066x\u2069"
	got := tr.Translate("en", "m", Args{"x": Text(rtl)})
	if got != "a "+rtl+" b" {
		t.Errorf("bidi text was altered: %q", got)
	}
	for _, forbidden := range []string{"\u2068", "\u2069"} {
		if strings.Contains(got, forbidden) && !strings.Contains(rtl, forbidden) {
			t.Errorf("output inserted isolate %q", forbidden)
		}
	}
	catalog := loadOneMessage(t, "he", "שלום {x}")
	if got := catalog.Translate("he", "m", Args{"x": Text("Concertalis")}); got != "שלום Concertalis" {
		t.Errorf("RTL catalog = %q", got)
	}
}
