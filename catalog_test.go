package translation

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

func baseCatalog(messages string) string {
	return "{\n  \"schema\": \"concertalis.translation/v1\",\n  \"language\": \"en\",\n  \"messages\": {\n" + messages + "\n  }\n}"
}

func TestValidCatalogsForLanguages(t *testing.T) {
	cases := []struct {
		language string
		key      string
		text     string
	}{
		{"en", "a.greeting", "Hello"},
		{"pt-BR", "a.greeting", "Olá"},
		{"zh-Hant-TW", "a.greeting", "您好"},
		{"sr-Latn", "a.greeting", "Zdravo"},
		{"x-private", "a.greeting", "Private"},
		{"und-x-other", "a.greeting", "Und"},
	}
	for _, tc := range cases {
		data := `{"schema":"concertalis.translation/v1","language":"` + tc.language + `","messages":{"` + tc.key + `":"` + tc.text + `"}}`
		tr, err := Load(fstest.MapFS{"c.json": &fstest.MapFile{Data: []byte(data)}}, Config{Default: Language(tc.language)})
		if err != nil {
			t.Errorf("Load(%s): %v", tc.language, err)
			continue
		}
		if got := tr.Translate(Language(tc.language), tc.key, nil); got != tc.text {
			t.Errorf("Translate(%s) = %q, want %q", tc.language, got, tc.text)
		}
	}
}

func TestCatalogFormatErrors(t *testing.T) {
	cases := []struct {
		name string
		file string
		data string
		want error
		key  string
		line int
		col  int
	}{
		{
			name: "duplicate key",
			file: "en.json",
			data: baseCatalog("    \"a\": \"One\",\n    \"a\": \"Two\""),
			want: ErrDuplicateKey, key: "a", line: 6, col: 5,
		},
		{
			name: "duplicate top-level field",
			file: "en.json",
			data: "{\n  \"schema\": \"concertalis.translation/v1\",\n  \"schema\": \"concertalis.translation/v1\",\n  \"language\": \"en\",\n  \"messages\": {}\n}",
			want: ErrDuplicateKey, key: "schema", line: 3, col: 3,
		},
		{
			name: "unknown field",
			file: "en.json",
			data: "{\n  \"schema\": \"concertalis.translation/v1\",\n  \"language\": \"en\",\n  \"extra\": true,\n  \"messages\": {}\n}",
			want: ErrUnknownField, key: "extra", line: 4, col: 3,
		},
		{
			name: "missing language field",
			file: "en.json",
			data: "{\n  \"schema\": \"concertalis.translation/v1\",\n  \"messages\": {}\n}",
			want: ErrInvalidCatalog, line: 1, col: 1,
		},
		{
			name: "missing schema field",
			file: "en.json",
			data: "{\n  \"language\": \"en\",\n  \"messages\": {}\n}",
			want: ErrInvalidCatalog, line: 1, col: 1,
		},
		{
			name: "missing messages field",
			file: "en.json",
			data: "{\n  \"schema\": \"concertalis.translation/v1\",\n  \"language\": \"en\"\n}",
			want: ErrInvalidCatalog, line: 1, col: 1,
		},
		{
			name: "bad schema value",
			file: "en.json",
			data: `{"schema":"other/v1","language":"en","messages":{}}`,
			want: ErrInvalidCatalog, line: 1, col: 1,
		},
		{
			name: "schema wrong type",
			file: "en.json",
			data: "{\n  \"schema\": 7,\n  \"language\": \"en\",\n  \"messages\": {}\n}",
			want: ErrInvalidCatalog, key: "schema", line: 2, col: 13,
		},
		{
			name: "language wrong type",
			file: "en.json",
			data: "{\n  \"schema\": \"concertalis.translation/v1\",\n  \"language\": [],\n  \"messages\": {}\n}",
			want: ErrInvalidCatalog, key: "language", line: 3, col: 15,
		},
		{
			name: "messages wrong type",
			file: "en.json",
			data: "{\n  \"schema\": \"concertalis.translation/v1\",\n  \"language\": \"en\",\n  \"messages\": []\n}",
			want: ErrInvalidCatalog, key: "messages", line: 4, col: 15,
		},
		{
			name: "message wrong type",
			file: "en.json",
			data: baseCatalog("    \"a\": 1"),
			want: ErrInvalidCatalog, key: "a", line: 5, col: 10,
		},
		{
			name: "invalid utf8",
			file: "en.json",
			data: "{\n  \"schema\": \"concertalis.translation/v1\",\n  \"language\": \"en\",\n  \"messages\": {\n    \"a\": \"bad \xff\"\n  }\n}",
			want: ErrInvalidUTF8, line: 5, col: 15,
		},
		{
			name: "truncated json",
			file: "en.json",
			data: "{",
			want: ErrInvalidCatalog, line: 1, col: 2,
		},
		{
			name: "trailing data",
			file: "en.json",
			data: `{"schema":"concertalis.translation/v1","language":"en","messages":{}} x`,
			want: ErrInvalidCatalog, line: 1, col: 71,
		},
		{
			name: "json bad escape",
			file: "en.json",
			data: baseCatalog("    \"a\": \"bad \\q\""),
			want: ErrInvalidCatalog, line: 5, col: 15,
		},
		{
			name: "raw control character in json string",
			file: "en.json",
			data: baseCatalog("    \"a\": \"bad\tbad\""),
			want: ErrInvalidCatalog, line: 5, col: 14,
		},
		{
			name: "bad language",
			file: "en.json",
			data: `{"schema":"concertalis.translation/v1","language":"pt--BR","messages":{}}`,
			want: ErrInvalidCatalog, line: 1, col: 51,
		},
		{
			name: "bad message escape",
			file: "en.json",
			data: baseCatalog(`    "a": "bad \\q"`),
			want: ErrInvalidMessage, key: "a", line: 5, col: 15,
		},
		{
			name: "unescaped closing brace",
			file: "en.json",
			data: baseCatalog(`    "a": "bad }"`),
			want: ErrInvalidMessage, key: "a", line: 5, col: 15,
		},
		{
			name: "dangling backslash",
			file: "en.json",
			data: baseCatalog(`    "a": "bad \\"`),
			want: ErrInvalidMessage, key: "a", line: 5, col: 15,
		},
		{
			name: "broken placeholder",
			file: "en.json",
			data: baseCatalog(`    "a": "Hello, {name"`),
			want: ErrInvalidMessage, key: "a", line: 5, col: 23,
		},
		{
			name: "missing other plural",
			file: "en.json",
			data: baseCatalog(`    "a": "{count, plural, one {one}}"`),
			want: ErrInvalidMessage, key: "a", line: 5, col: 11,
		},
		{
			name: "missing other ordinal",
			file: "en.json",
			data: baseCatalog(`    "a": "{place, ordinal, one {#st}}"`),
			want: ErrInvalidMessage, key: "a", line: 5, col: 11,
		},
		{
			name: "missing other select",
			file: "en.json",
			data: baseCatalog(`    "a": "{gender, select, male {He}}"`),
			want: ErrInvalidMessage, key: "a", line: 5, col: 11,
		},
		{
			name: "unknown plural category",
			file: "en.json",
			data: baseCatalog(`    "a": "{count, plural, ohter {other}}"`),
			want: ErrInvalidMessage, key: "a", line: 5, col: 27,
		},
		{
			name: "nested selector",
			file: "en.json",
			data: baseCatalog(`    "a": "{c, plural, other {{g, select, other {x}}}}"`),
			want: ErrInvalidMessage, key: "a", line: 5, col: 30,
		},
		{
			name: "duplicate branch",
			file: "en.json",
			data: baseCatalog(`    "a": "{count, plural, one {a} one {b} other {c}}"`),
			want: ErrInvalidMessage, key: "a", line: 5, col: 35,
		},
		{
			name: "empty branch",
			file: "en.json",
			data: baseCatalog(`    "a": "{count, plural, one {} other {x}}"`),
			want: ErrInvalidMessage, key: "a", line: 5, col: 27,
		},
		{
			name: "whitespace only message",
			file: "en.json",
			data: baseCatalog(`    "a": "   "`),
			want: ErrInvalidMessage, key: "a", line: 5, col: 11,
		},
		{
			name: "control character key",
			file: "en.json",
			data: baseCatalog(`    "bad\nkey": "One"`),
			want: ErrInvalidCatalog, key: "bad\nkey", line: 5, col: 5,
		},
		{
			name: "empty key",
			file: "en.json",
			data: baseCatalog(`    "": "One"`),
			want: ErrInvalidCatalog, key: "", line: 5, col: 5,
		},
		{
			name: "nul key",
			file: "en.json",
			data: baseCatalog(`    "bad\u0000key": "One"`),
			want: ErrInvalidCatalog, key: "bad\x00key", line: 5, col: 5,
		},
		{
			name: "overlong key",
			file: "en.json",
			data: baseCatalog(`    "` + strings.Repeat("a", 129) + `": "One"`),
			want: ErrInvalidCatalog, key: strings.Repeat("a", 129), line: 5, col: 5,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{tc.file: &fstest.MapFile{Data: []byte(tc.data)}}
			_, err := Load(fsys, Config{Default: "en"})
			if err == nil {
				t.Fatal("Load succeeded, want error")
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("error %v does not wrap %v", err, tc.want)
			}
			wantCatalogBase := errors.Is(tc.want, ErrInvalidCatalog) || errors.Is(tc.want, ErrInvalidUTF8) ||
				errors.Is(tc.want, ErrDuplicateKey) || errors.Is(tc.want, ErrUnknownField)
			if wantCatalogBase {
				if !errors.Is(err, ErrInvalidCatalog) {
					t.Fatalf("catalog error %v does not wrap ErrInvalidCatalog", err)
				}
			}
			var ce *CatalogError
			if !errors.As(err, &ce) {
				t.Fatalf("error is %T, want *CatalogError", err)
			}
			if ce.File != tc.file || ce.Line != tc.line || ce.Column != tc.col || ce.Key != tc.key {
				t.Fatalf("CatalogError = %+v, want file %s line %d col %d key %q", ce, tc.file, tc.line, tc.col, tc.key)
			}
			if !strings.Contains(ce.Error(), tc.file+":") {
				t.Fatalf("Error() = %q", ce.Error())
			}
			if !errors.Is(ce.Unwrap(), ce.Err) {
				t.Fatal("Unwrap did not return Err")
			}
		})
	}
}

func TestCatalogExampleErrorText(t *testing.T) {
	data := "{\n  \"schema\": \"concertalis.translation/v1\",\n  \"language\": \"en\",\n  \"messages\": {\n    \"a\": \"{count, plural, one {one}}\"\n  }\n}"
	_, err := Load(fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte(data)}}, Config{Default: "en"})
	want := `en.json:5:11: key "a": translation: invalid message: plural needs an other branch`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v\nwant    %s", err, want)
	}
}

func TestCatalogDuplicateAndLoadErrors(t *testing.T) {
	dup := testFS()
	dup["en-extra.json"] = &fstest.MapFile{Data: []byte(enMessages)}
	if _, err := Load(dup, Config{Default: "en"}); !errors.Is(err, ErrDuplicateCatalog) {
		t.Fatalf("duplicate catalog error = %v, want ErrDuplicateCatalog", err)
	}
	if _, err := Load(fstest.MapFS{}, Config{Default: "en"}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("empty directory error = %v, want ErrInvalidConfig", err)
	}
	if _, err := Load(testFS(), Config{Default: "fr"}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("missing default error = %v, want ErrInvalidConfig", err)
	}
	if _, err := Load(nil, Config{Default: "en"}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("nil fs error = %v, want ErrInvalidConfig", err)
	}
	if _, err := Load(testFS(), Config{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("empty default error = %v, want ErrInvalidConfig", err)
	}
	if _, err := Load(testFS(), Config{Default: "bad tag"}); !errors.Is(err, ErrInvalidConfig) || !errors.Is(err, ErrInvalidLanguage) {
		t.Fatalf("bad default error = %v, want ErrInvalidConfig and ErrInvalidLanguage", err)
	}
}

func TestCatalogKeysAccepted(t *testing.T) {
	catalog := `{"schema":"concertalis.translation/v1","language":"en","messages":{
		"a.passwordMismatch":"Passwords do not match.",
		"a.password-mismatch":"Passwords do not match (hyphen).",
		"SIGNUP_TAKEN":"That name is taken.",
		"a.1st":"First one."}}`
	tr, err := Load(fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte(catalog)}}, Config{Default: "en"})
	if err != nil {
		t.Fatalf("Load refused accepted keys: %v", err)
	}
	for key, want := range map[string]string{
		"a.passwordMismatch":  "Passwords do not match.",
		"a.password-mismatch": "Passwords do not match (hyphen).",
		"SIGNUP_TAKEN":        "That name is taken.",
		"a.1st":               "First one.",
	} {
		if got := tr.Translate("en", key, nil); got != want {
			t.Errorf("Translate(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestCatalogHostileInputs(t *testing.T) {
	// Deep nesting fails with a bounded error instead of exhausting the stack.
	deep := strings.Repeat("[", 200) + strings.Repeat("]", 200)
	_, err := Load(fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte(deep)}}, Config{Default: "en"})
	if !errors.Is(err, ErrInvalidCatalog) {
		t.Errorf("deep nesting error = %v, want ErrInvalidCatalog", err)
	}
	// A byte order mark is not JSON.
	bom := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"schema":"concertalis.translation/v1","language":"en","messages":{}}`)...)
	_, err = Load(fstest.MapFS{"en.json": &fstest.MapFile{Data: bom}}, Config{Default: "en"})
	if !errors.Is(err, ErrInvalidCatalog) {
		t.Errorf("BOM error = %v, want ErrInvalidCatalog", err)
	}
	// A large catalog with many keys still loads.
	var b strings.Builder
	b.WriteString(`{"schema":"concertalis.translation/v1","language":"en","messages":{`)
	for i := range 5000 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`"k`)
		b.WriteString(strings.Repeat("0", 4))
		b.WriteString(itoa(i))
		b.WriteString(`":"value `)
		b.WriteString(itoa(i))
		b.WriteByte('"')
	}
	b.WriteString("}}")
	tr, err := Load(fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte(b.String())}}, Config{Default: "en"})
	if err != nil {
		t.Fatalf("large catalog: %v", err)
	}
	if len(tr.Languages()) != 1 {
		t.Fatalf("languages = %v", tr.Languages())
	}
	// A long message loads without reparsing or truncation at unexpected places.
	longMessage := strings.Repeat("x", 1<<20)
	data := `{"schema":"concertalis.translation/v1","language":"en","messages":{"long":"` + longMessage + `"}}`
	tr, err = Load(fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte(data)}}, Config{Default: "en"})
	if err != nil {
		t.Fatalf("long message: %v", err)
	}
	if got := tr.Translate("en", "long", nil); got != longMessage {
		t.Errorf("long message length = %d, want %d", len(got), len(longMessage))
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
