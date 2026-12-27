package translation

import (
	"embed"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

//go:embed testdata/embed/*.json
var embeddedCatalogs embed.FS

func TestEmbeddedCatalogLoadsThroughSub(t *testing.T) {
	sub, err := fs.Sub(embeddedCatalogs, "testdata/embed")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := Load(sub, Config{Default: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if got := tr.Translate("pt-BR", "app.greeting", Args{"name": Text("Ana")}); got != "Olá, Ana!" {
		t.Fatalf("pt-BR greeting = %q", got)
	}
	if got := tr.Translate("en", "app.items", Args{"count": Int(2)}); got != "2 items" {
		t.Fatalf("en items = %q", got)
	}
}

func TestLoadParsesEveryMessageBeforeReturning(t *testing.T) {
	data := baseCatalog("    \"good\": \"Hello\",\n    \"bad\": \"{count, plural, one {one}}\"")
	_, err := Load(fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte(data)}}, Config{Default: "en"})
	var ce *CatalogError
	if !errors.As(err, &ce) || ce.Key != "bad" || !errors.Is(err, ErrInvalidMessage) {
		t.Fatalf("Load error = %v, want broken key bad", err)
	}
}

type countingFS struct {
	inner  fs.FS
	opens  int
	closed bool
}

func (c *countingFS) Open(name string) (fs.File, error) {
	c.opens++
	if c.closed {
		return nil, errors.New("unexpected I/O during request")
	}
	return c.inner.Open(name)
}

func (c *countingFS) ReadDir(name string) ([]fs.DirEntry, error) {
	c.opens++
	if c.closed {
		return nil, errors.New("unexpected I/O during request")
	}
	return fs.ReadDir(c.inner, name)
}

func TestRequestsDoNoIOAndCheckIsPrecomputed(t *testing.T) {
	inner := testFS()
	inner["pt.json"] = &fstest.MapFile{Data: []byte(`{"schema":"concertalis.translation/v1","language":"pt","messages":{"app.greeting":"Olá, {name}!"}}`)}
	fsys := &countingFS{inner: inner}
	tr, err := Load(fsys, Config{Default: "en"})
	if err != nil {
		t.Fatal(err)
	}
	fsys.closed = true
	before := fsys.opens
	if got := tr.Translate("pt-BR", "app.greeting", Args{"name": Text("Ana")}); got != "Olá, Ana!" {
		t.Errorf("Translate = %q", got)
	}
	if got, ok := tr.Lookup("pt-BR", "app.greeting", Args{"name": Text("Ana")}); !ok || got != "Olá, Ana!" {
		t.Errorf("Lookup = %q, %v", got, ok)
	}
	if parts := tr.Parts("en", "docs.read", Args{"guide": Text("x")}); len(parts) == 0 {
		t.Error("Parts returned no parts")
	}
	if got := tr.Negotiate("pt-BR,en;q=0.5"); got != "pt" {
		t.Errorf("Negotiate = %q", got)
	}
	if got := tr.Languages(); len(got) != 3 {
		t.Errorf("Languages = %v", got)
	}
	findings := tr.Check()
	if len(findings) == 0 {
		t.Error("Check returned no findings for a gapped catalog")
	}
	if fsys.opens != before {
		t.Errorf("request path opened the filesystem %d times", fsys.opens-before)
	}
}

func TestNoLazyParsingAndCheckFindingsStable(t *testing.T) {
	data := baseCatalog(`    "good": "Hello",` + "\n" + `    "later": "{n, plural, one {one}}"`)
	if _, err := Load(fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte(data)}}, Config{Default: "en"}); !errors.Is(err, ErrInvalidMessage) {
		t.Fatalf("broken later message not reported at Load: %v", err)
	}
	tr := mustLoad(t, testFS(), Config{Default: "en"})
	first := tr.Check()
	second := tr.Check()
	if len(first) != len(second) {
		t.Fatalf("Check changed between calls: %v vs %v", first, second)
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("Check changed at %d: %+v vs %+v", i, first[i], second[i])
		}
	}
	// Other entries in the directory are ignored.
	extra := testFS()
	extra["README.txt"] = &fstest.MapFile{Data: []byte("not a catalog")}
	extra["dir.json"] = &fstest.MapFile{Mode: fs.ModeDir | 0o755}
	if _, err := Load(extra, Config{Default: "en"}); err != nil {
		t.Fatalf("Load with non-catalog entries: %v", err)
	}
	// A read error while loading is returned.
	if _, err := Load(failingFS{}, Config{Default: "en"}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("read error = %v, want ErrInvalidConfig", err)
	}
	// Missing JSON suffix is ignored, leaving no catalogs.
	if _, err := Load(fstest.MapFS{"en.txt": &fstest.MapFile{Data: []byte("x")}}, Config{Default: "en"}); !errors.Is(err, ErrInvalidConfig) || !strings.Contains(err.Error(), "no catalogs") {
		t.Fatalf("no catalogs error = %v", err)
	}
}

type failingFS struct{}

func (failingFS) Open(string) (fs.File, error) { return nil, errors.New("disk failed") }
