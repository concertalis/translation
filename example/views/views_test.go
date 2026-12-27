package views_test

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/concertalis/translation"
	"github.com/concertalis/translation/example/viewmodels"
	"github.com/concertalis/translation/example/views"
)

func loadPolish(t *testing.T) *translation.Translator {
	t.Helper()
	tr, err := translation.Load(os.DirFS("../catalogs"), translation.Config{Default: "pl"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return tr
}

func TestStructuredViewModelRendersExactSentence(t *testing.T) {
	tr := loadPolish(t)
	parts := tr.Parts("pl", "docs.read", translation.Args{"guide": translation.Text("Concertalis")})
	if len(parts) != 3 || parts[0].Text != "Szczegóły znajdziesz w: " || parts[1].Arg != "guide" ||
		parts[1].Text != "Concertalis" || parts[2].Text != "." {
		t.Fatalf("Parts = %+v", parts)
	}
	page := viewmodels.Page{
		Before:    parts[0].Text,
		LinkLabel: parts[1].Text,
		After:     parts[2].Text,
		LinkParts: []viewmodels.Part{
			{Text: parts[0].Text},
			{Text: parts[1].Text, Arg: parts[1].Arg},
			{Text: parts[2].Text},
		},
	}
	var buf bytes.Buffer
	if err := views.RenderHome(context.Background(), &buf, views.HomeProps{Page: page}); err != nil {
		t.Fatal(err)
	}
	got := strings.TrimSuffix(buf.String(), "\n")
	want := `<p>Szczegóły znajdziesz w: <a href="/guide">Concertalis</a>.</p>`
	if got != want {
		t.Fatalf("RenderHome = %q, want %q", got, want)
	}
}

func TestStructuredViewModelEscapesLabel(t *testing.T) {
	page := viewmodels.Page{Before: "Read ", LinkLabel: `<b>{count}</b>`, After: " now."}
	var buf bytes.Buffer
	if err := views.RenderHome(context.Background(), &buf, views.HomeProps{Page: page}); err != nil {
		t.Fatal(err)
	}
	want := `<p>Read <a href="/guide">&lt;b&gt;{count}&lt;/b&gt;</a> now.</p>`
	if got := strings.TrimSuffix(buf.String(), "\n"); got != want {
		t.Fatalf("RenderHome = %q, want %q", got, want)
	}
}

func TestFreePartLoopKeepsDirectiveWhitespace(t *testing.T) {
	tr := loadPolish(t)
	parts := tr.Parts("pl", "docs.read", translation.Args{"guide": translation.Text("Concertalis")})
	page := viewmodels.Page{
		Before:    parts[0].Text,
		LinkLabel: parts[1].Text,
		After:     parts[2].Text,
		LinkParts: []viewmodels.Part{
			{Text: parts[0].Text},
			{Text: parts[1].Text, Arg: parts[1].Arg},
			{Text: parts[2].Text},
		},
	}
	var buf bytes.Buffer
	if err := views.RenderParts(context.Background(), &buf, views.PartsProps{Page: page}); err != nil {
		t.Fatal(err)
	}
	want := "<p>Szczegóły znajdziesz w: \n<a href=\"/guide\">Concertalis</a>\n.\n</p>\n"
	if got := buf.String(); got != want {
		t.Fatalf("RenderParts = %q, want %q (line-oriented directives keep the newlines)", got, want)
	}
}
