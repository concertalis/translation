package translation

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestDocumentationIsCurrent(t *testing.T) {
	readme := readFile(t, "README.md")
	for _, want := range []string{
		"Status:",
		"## Install",
		"## Quick start",
		"## Examples",
		"docs/guide.md",
		"github.com/concertalis/translation",
		"xdrun ci",
	} {
		if !strings.Contains(readme, want) {
			t.Errorf("README.md missing %q", want)
		}
	}
	for _, stale := range []string{"No code yet", "Status: design", "No implementation is included"} {
		if strings.Contains(readme, stale) {
			t.Errorf("README.md still contains %q", stale)
		}
	}

	guide := readFile(t, filepath.Join("docs", "guide.md"))
	for _, want := range []string{
		"adr/0001-public-contract.md",
		"translation.Load",
		"Translate",
		"Negotiate",
		"Check",
		"TestLanguage",
		"Vary",
		"dir",
		"bidi",
		"isolate",
		"Libretto",
		"static",
		"cannot",
	} {
		if !strings.Contains(guide, want) {
			t.Errorf("docs/guide.md missing %q", want)
		}
	}

	index := readFile(t, filepath.Join("docs", "index.md"))
	for _, want := range []string{"guide.md", "adr/0001-public-contract.md"} {
		if !strings.Contains(index, want) {
			t.Errorf("docs/index.md missing %q", want)
		}
	}
	for _, stale := range []string{"No code yet", "Status: design", "No code is implemented"} {
		if strings.Contains(index, stale) {
			t.Errorf("docs/index.md still contains %q", stale)
		}
	}

	nav := readFile(t, "zensical.toml")
	if !strings.Contains(nav, `"Guide" = "guide.md"`) {
		t.Error("zensical.toml does not list the guide in navigation")
	}

	changelog := readFile(t, "CHANGELOG.md")
	_, first, ok := strings.Cut(changelog, "## [0.1.0]")
	if !ok {
		t.Fatal("CHANGELOG.md has no 0.1.0 section")
	}
	for _, want := range []string{"CLDR", "likely", "Negotiate", "Lookup", "Check", "example", "generator"} {
		if !strings.Contains(strings.ToLower(first), strings.ToLower(want)) {
			t.Errorf("CHANGELOG.md 0.1.0 section missing %q", want)
		}
	}

	llms := readFile(t, filepath.Join("docs", "llms.txt"))
	for _, stale := range []string{"Status\n\nDesign", "no code is implemented", "planned v0.1.0"} {
		if strings.Contains(llms, stale) {
			t.Errorf("docs/llms.txt still contains %q", stale)
		}
	}
	if !strings.Contains(llms, "guide") {
		t.Error("docs/llms.txt does not link the guide")
	}
}

func TestPublicDocsDoNotLinkPrivateDocumentationRepository(t *testing.T) {
	paths := []string{
		"README.md", "AGENTS.md", "SCAFFOLDING.md", "CHANGELOG.md", "SECURITY.md",
		"zensical.toml",
		filepath.Join("docs", "index.md"), filepath.Join("docs", "guide.md"),
		filepath.Join("docs", "glossary.md"), filepath.Join("docs", "llms.txt"),
		filepath.Join("docs", "adr", "0001-public-contract.md"),
	}
	linkPattern := regexp.MustCompile(`(?i)\]\([^)]*documentation`)
	for _, path := range paths {
		body := readFile(t, path)
		for _, forbidden := range []string{"github.com/concertalis/documentation", "../documentation"} {
			if strings.Contains(body, forbidden) {
				t.Errorf("%s contains a private documentation reference %q", path, forbidden)
			}
		}
		if linkPattern.MatchString(body) {
			t.Errorf("%s contains a Markdown link to the private documentation repository", path)
		}
	}
}
