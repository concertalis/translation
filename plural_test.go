package translation

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

func mustDecimal(t *testing.T, value string) Arg {
	t.Helper()
	arg, err := Decimal(value)
	if err != nil {
		t.Fatalf("Decimal(%q): %v", value, err)
	}
	return arg
}

func TestPluralCategories(t *testing.T) {
	cases := []struct {
		lang    Language
		num     string
		want    string
		ordinal bool
	}{
		{lang: "en", ordinal: false, num: "0", want: "other"},
		{lang: "en", ordinal: false, num: "1", want: "one"},
		{lang: "en", ordinal: false, num: "1.0", want: "other"},
		{lang: "en", ordinal: false, num: "1.00", want: "other"},
		{lang: "en", ordinal: false, num: "2", want: "other"},
		{lang: "en", ordinal: true, num: "1", want: "one"},
		{lang: "en", ordinal: true, num: "2", want: "two"},
		{lang: "en", ordinal: true, num: "3", want: "few"},
		{lang: "en", ordinal: true, num: "4", want: "other"},
		{lang: "en", ordinal: true, num: "11", want: "other"},
		{lang: "en", ordinal: true, num: "21", want: "one"},
		{lang: "en", ordinal: true, num: "22", want: "two"},
		{lang: "en", ordinal: true, num: "23", want: "few"},
		{lang: "pl", ordinal: false, num: "1", want: "one"},
		{lang: "pl", ordinal: false, num: "2", want: "few"},
		{lang: "pl", ordinal: false, num: "5", want: "many"},
		{lang: "pl", ordinal: false, num: "12", want: "many"},
		{lang: "pl", ordinal: false, num: "22", want: "few"},
		{lang: "pl", ordinal: false, num: "1.5", want: "other"},
		{lang: "pl", ordinal: false, num: "0", want: "many"},
		{lang: "ar", ordinal: false, num: "0", want: "zero"},
		{lang: "ar", ordinal: false, num: "1", want: "one"},
		{lang: "ar", ordinal: false, num: "2", want: "two"},
		{lang: "ar", ordinal: false, num: "3", want: "few"},
		{lang: "ar", ordinal: false, num: "11", want: "many"},
		{lang: "ar", ordinal: false, num: "100", want: "other"},
		{lang: "ar", ordinal: false, num: "3.5", want: "other"},
		{lang: "fr", ordinal: false, num: "0", want: "one"},
		{lang: "fr", ordinal: false, num: "1", want: "one"},
		{lang: "fr", ordinal: false, num: "2", want: "other"},
		{lang: "fr", ordinal: false, num: "1.5", want: "one"},
		{lang: "fr", ordinal: false, num: "1000000", want: "many"},
		{lang: "pt", ordinal: false, num: "0", want: "one"},
		{lang: "pt", ordinal: false, num: "1", want: "one"},
		{lang: "pt", ordinal: false, num: "2", want: "other"},
		{lang: "pt", ordinal: false, num: "1000000", want: "many"},
		{lang: "pt-PT", ordinal: false, num: "0", want: "other"},
		{lang: "pt-PT", ordinal: false, num: "1", want: "one"},
		{lang: "pt-BR", ordinal: false, num: "1000000", want: "many"},
		{lang: "de", ordinal: false, num: "1", want: "one"},
		{lang: "de", ordinal: false, num: "1.5", want: "other"},
		{lang: "zz", ordinal: false, num: "1", want: "other"},
	}
	for _, tc := range cases {
		arg, err := Decimal(tc.num)
		if err != nil {
			t.Fatalf("Decimal(%q): %v", tc.num, err)
		}
		if got := matchPlural(tc.lang, tc.ordinal, arg.num); got != tc.want {
			t.Errorf("plural(%s, ordinal=%v, %s) = %q, want %q", tc.lang, tc.ordinal, tc.num, got, tc.want)
		}
	}
}

func TestPluralCatalogFallbackRulesAndGaps(t *testing.T) {
	fr := `{"schema":"concertalis.translation/v1","language":"fr","messages":{"items":"{count, plural, one {# article} other {# articles}}"}}`
	tr, err := Load(fstest.MapFS{"fr.json": &fstest.MapFile{Data: []byte(fr)}}, Config{Default: "fr"})
	if err != nil {
		t.Fatalf("Load refused one/other French catalog: %v", err)
	}
	if got := tr.Translate("fr", "items", Args{"count": Int(1000000)}); got != "1000000 articles" {
		t.Errorf("French 1000000 with one/other = %q, want other form", got)
	}
	findings := tr.Check()
	if len(findings) != 1 || findings[0] != (Finding{Language: "fr", Key: "items", Kind: MissingPluralForm, Form: "many", Arg: "count"}) {
		t.Errorf("French Check = %+v", findings)
	}

	pt := `{"schema":"concertalis.translation/v1","language":"pt","messages":{"items":"{count, plural, one {# item} other {# itens}}"}}`
	ptTr, err := Load(fstest.MapFS{"pt.json": &fstest.MapFile{Data: []byte(pt)}}, Config{Default: "pt"})
	if err != nil {
		t.Fatalf("Load refused one/other Portuguese catalog: %v", err)
	}
	if got := ptTr.Translate("pt", "items", Args{"count": Int(1000000)}); got != "1000000 itens" {
		t.Errorf("Portuguese 1000000 = %q", got)
	}

	en := `{"schema":"concertalis.translation/v1","language":"en","messages":{"items":"{count, plural, one {# item} many {MANY} other {# items}}"}}`
	unused, err := Load(fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte(en)}}, Config{Default: "en"})
	if err != nil {
		t.Fatalf("Load refused unused category: %v", err)
	}
	if got := unused.Translate("en", "items", Args{"count": Int(5)}); got != "5 items" {
		t.Errorf("English 5 with unused many = %q", got)
	}
	if unusedFindings := unused.Check(); len(unusedFindings) != 1 || unusedFindings[0] != (Finding{Language: "en", Key: "items", Kind: UnusedPluralForm, Form: "many", Arg: "count"}) {
		t.Errorf("unused Check = %+v", unusedFindings)
	}

	// Catalog language owns the plural rules on fallback: 0 is one in French,
	// but the English fallback catalog must use English rules and choose other.
	enCat := `{"schema":"concertalis.translation/v1","language":"en","messages":{"items":"{count, plural, one {ONE} other {OTHER}}"}}`
	fallback, err := Load(fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte(enCat)}}, Config{Default: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if got := fallback.Translate("fr", "items", Args{"count": Int(0)}); got != "OTHER" {
		t.Errorf("request fr counted by catalog en = %q, want OTHER", got)
	}

	// An unknown language uses only other and reports its other categories unused.
	zz := `{"schema":"concertalis.translation/v1","language":"zz","messages":{"items":"{count, plural, one {ONE} many {MANY} other {OTHER}}"}}`
	unknown, err := Load(fstest.MapFS{"zz.json": &fstest.MapFile{Data: []byte(zz)}}, Config{Default: "zz"})
	if err != nil {
		t.Fatalf("unknown language catalog: %v", err)
	}
	if got := unknown.Translate("zz", "items", Args{"count": Int(1)}); got != "OTHER" {
		t.Errorf("unknown language 1 = %q, want OTHER", got)
	}
	findings = unknown.Check()
	if len(findings) != 2 || findings[0].Kind != UnusedPluralForm || findings[1].Kind != UnusedPluralForm {
		t.Errorf("unknown language Check = %+v, want two unused forms", findings)
	}

	// Missing other still fails load.
	if _, err := Load(fstest.MapFS{"en.json": &fstest.MapFile{Data: []byte(`{"schema":"concertalis.translation/v1","language":"en","messages":{"items":"{count, plural, one {ONE}}"}}`)}}, Config{Default: "en"}); !errors.Is(err, ErrInvalidMessage) {
		t.Errorf("missing other error = %v, want ErrInvalidMessage", err)
	}
}

func TestExactSelectorsAndNegativeValues(t *testing.T) {
	tr := loadOneMessage(t, "en", `{n, plural, =0 {zero} =1 {one exact} one {one} other {other}}`)
	cases := []struct {
		num  string
		want string
	}{
		{"0", "zero"},
		{"0.0", "zero"},
		{"-0", "zero"},
		{"1", "one exact"},
		{"1.00", "one exact"},
		{"1.0", "one exact"},
		{"2", "other"},
	}
	for _, tc := range cases {
		arg := mustDecimal(t, tc.num)
		if got := tr.Translate("en", "m", Args{"n": arg}); got != tc.want {
			t.Errorf("exact selector %s = %q, want %q", tc.num, got, tc.want)
		}
	}
	categories := loadOneMessage(t, "en", `{n, plural, one {one} other {other}}`)
	if got := categories.Translate("en", "m", Args{"n": mustDecimal(t, "1")}); got != "one" {
		t.Errorf("category 1 = %q", got)
	}
	if got := categories.Translate("en", "m", Args{"n": mustDecimal(t, "1.0")}); got != "other" {
		t.Errorf("category 1.0 = %q", got)
	}
	display := loadOneMessage(t, "en", `{n, plural, one {# item ({n})} other {# items ({n})}}`)
	if got := display.Translate("en", "m", Args{"n": Int(-1)}); got != "-1 item (-1)" {
		t.Errorf("negative plural one = %q", got)
	}
	if got := display.Translate("en", "m", Args{"n": Int(-2)}); got != "-2 items (-2)" {
		t.Errorf("negative plural other = %q", got)
	}
	if got := display.Translate("en", "m", Args{"n": mustDecimal(t, "-1.0")}); got != "-1.0 items (-1.0)" {
		t.Errorf("negative decimal plural = %q", got)
	}
	hash := loadOneMessage(t, "en", `{n, plural, other {#}}`)
	for _, tc := range []struct{ num, want string }{
		{"1.50", "1.50"},
		{"-0.0", "-0.0"},
		{"-5", "-5"},
	} {
		if got := hash.Translate("en", "m", Args{"n": mustDecimal(t, tc.num)}); got != tc.want {
			t.Errorf("# for %s = %q, want %q", tc.num, got, tc.want)
		}
	}
	if got := hash.Translate("en", "m", Args{"n": Int(1234567)}); got != "1234567" {
		t.Errorf("Int display = %q", got)
	}
}

func TestFormattingBoundary(t *testing.T) {
	tr := loadOneMessage(t, "de", `{n, plural, one {one {amount} #} other {other {amount} #}}`)
	got := tr.Translate("de", "m", Args{
		"n":      mustDecimal(t, "1234.5"),
		"amount": mustDecimal(t, "1234.5"),
	})
	if got != "other 1234.5 1234.5" {
		t.Errorf("German decimal = %q, want raw ASCII digits 1234.5", got)
	}
	got = tr.Translate("de", "m", Args{
		"n":      Int(1),
		"amount": Text("1.234,5"),
	})
	if got != "one 1.234,5 1" {
		t.Errorf("German formatted text = %q", got)
	}
}

func TestDecimalValidationAndBounds(t *testing.T) {
	for _, bad := range []string{"", "+1", ".5", "1.", "1e3", "1,5", "NaN", "--1", "1 0", "007", "00", "-007", "00.5"} {
		if _, err := Decimal(bad); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("Decimal(%q) = %v, want ErrInvalidArgument", bad, err)
		}
	}
	for _, good := range []string{"0", "0.5", "-0", "-0.5", "10", "1.00"} {
		if _, err := Decimal(good); err != nil {
			t.Errorf("Decimal(%q) = %v, want accepted", good, err)
		}
	}
	long := strings.Repeat("9", 300000)
	_, err := Decimal(long)
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("Decimal(300000 digits) = %v, want ErrInvalidArgument", err)
	}
	if len(err.Error()) > 200 || !strings.Contains(err.Error(), "300000") || !strings.Contains(err.Error(), "64") {
		t.Errorf("over-limit error = %q, want bounded byte count and limit", err)
	}
	exact64 := "1" + strings.Repeat("0", 63)
	if _, exactErr := Decimal(exact64); exactErr != nil {
		t.Errorf("Decimal(64 bytes) = %v, want accepted", exactErr)
	}
	over65 := "1" + strings.Repeat("0", 64)
	if _, overErr := Decimal(over65); !errors.Is(overErr, ErrInvalidArgument) {
		t.Errorf("Decimal(65 bytes) = %v, want ErrInvalidArgument", overErr)
	}
	abbreviated := strings.Repeat("x", 64)
	_, err = Decimal(abbreviated)
	if err == nil {
		t.Fatal("Decimal(64 x) accepted")
	}
	if strings.Contains(err.Error(), abbreviated) || len(err.Error()) > 160 {
		t.Errorf("invalid input error repeats input or is long: %q", err.Error())
	}
	medium := strings.Repeat("9", 63) + "x"
	_, err = Decimal(medium)
	if err == nil || len(err.Error()) > 160 {
		t.Errorf("64-digit invalid error = %v", err)
	}
}

var annotationPattern = regexp.MustCompile(`@(integer|decimal)\s+([^@]*)`)

func TestEveryCLDRSample(t *testing.T) {
	type source struct {
		file    string
		key     string
		ordinal bool
	}
	for _, src := range []source{
		{"plurals.json", "plurals-type-cardinal", false},
		{"ordinals.json", "plurals-type-ordinal", true},
	} {
		var doc struct {
			Supplemental map[string]json.RawMessage `json:"supplemental"`
		}
		data, err := os.ReadFile(filepath.Join("internal", "cldrgen", "testdata", src.file))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		var rules map[string]map[string]string
		if err := json.Unmarshal(doc.Supplemental[src.key], &rules); err != nil {
			t.Fatal(err)
		}
		skippedCompact := map[string]bool{}
		samples := 0
		for lang, categories := range rules {
			tag, err := ParseLanguage(lang)
			if err != nil {
				t.Fatalf("CLDR language %q: %v", lang, err)
			}
			for key, value := range categories {
				category := strings.TrimPrefix(key, "pluralRule-count-")
				for _, match := range annotationPattern.FindAllStringSubmatch(value, -1) {
					for item := range strings.SplitSeq(match[2], ",") {
						item = strings.TrimSpace(item)
						if item == "" || item == "…" {
							continue
						}
						if strings.Contains(item, "c") {
							skippedCompact[item] = true
							continue
						}
						values, err := expandSample(item)
						if err != nil {
							t.Fatalf("%s %s %s sample %q: %v", src.file, lang, category, item, err)
						}
						for _, value := range values {
							arg, err := Decimal(value)
							if err != nil {
								t.Fatalf("%s %s sample %q: %v", src.file, lang, value, err)
							}
							samples++
							if got := matchPlural(tag, src.ordinal, arg.num); got != category {
								t.Errorf("%s %s sample %s = %q, want %q", src.file, lang, value, got, category)
							}
						}
					}
				}
			}
		}
		if samples == 0 {
			t.Errorf("%s produced no samples", src.file)
		}
		if len(skippedCompact) > 0 {
			keys := make([]string, 0, len(skippedCompact))
			for key := range skippedCompact {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			t.Logf("%s: compact-decimal samples not expressible as Decimal: %s", src.file, strings.Join(keys, ", "))
		}
	}
}

func expandSample(item string) ([]string, error) {
	if !strings.Contains(item, "~") {
		return []string{item}, nil
	}
	low, high, ok := strings.Cut(item, "~")
	if !ok || low == "" || high == "" {
		return nil, errors.New("malformed range")
	}
	places := 0
	if i := strings.IndexByte(low, '.'); i >= 0 {
		places = len(low) - i - 1
	}
	scale := int64(1)
	for i := 0; i < places; i++ {
		scale *= 10
	}
	lo, err := parseSampleScaled(low, places)
	if err != nil {
		return nil, err
	}
	hi, err := parseSampleScaled(high, places)
	if err != nil {
		return nil, err
	}
	if hi < lo {
		return nil, errors.New("reversed range")
	}
	var out []string
	for v := lo; v <= hi; v++ {
		if places == 0 {
			out = append(out, strconv.FormatInt(v, 10))
			continue
		}
		whole := v / scale
		frac := v % scale
		fracText := strconv.FormatInt(frac, 10)
		for len(fracText) < places {
			fracText = "0" + fracText
		}
		out = append(out, strconv.FormatInt(whole, 10)+"."+fracText)
	}
	return out, nil
}

func parseSampleScaled(text string, places int) (int64, error) {
	whole, frac, hasDot := strings.Cut(text, ".")
	if hasDot {
		if len(frac) != places {
			return 0, errors.New("mixed decimal places in range")
		}
	} else if places != 0 {
		return 0, errors.New("integer in decimal range")
	}
	if frac == "" && places == 0 {
		frac = ""
	}
	v, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, err
	}
	if places > 0 {
		f, err := strconv.ParseInt(frac, 10, 64)
		if err != nil {
			return 0, err
		}
		scale := int64(1)
		for range places {
			scale *= 10
		}
		v = v*scale + f
	}
	return v, nil
}
