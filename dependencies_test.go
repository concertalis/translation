package translation

import (
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRootModuleHasNoDependencies(t *testing.T) {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "require") || strings.HasPrefix(trimmed, "replace") {
			t.Errorf("root go.mod contains a dependency directive: %s", trimmed)
		}
		if trimmed != "module github.com/concertalis/translation" && trimmed != "go 1.27" && trimmed != "" {
			t.Errorf("unexpected root go.mod line %q", trimmed)
		}
	}
	if _, statErr := os.Stat("go.work"); !os.IsNotExist(statErr) {
		t.Errorf("go.work exists: %v", statErr)
	}
	cmd := exec.Command("go", "list", "-m", "all")
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list -m all: %v\n%s", err, out)
	}
	lines := strings.Fields(strings.TrimSpace(string(out)))
	if len(lines) != 1 || lines[0] != "github.com/concertalis/translation" {
		t.Errorf("go list -m all = %q, want only the root module", out)
	}
}

func TestRootPackageImportsOnlyStandardLibrary(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(fset, filepath.Join(".", entry.Name()), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("%s: %v", entry.Name(), err)
		}
		for _, spec := range parsed.Imports {
			path := strings.Trim(spec.Path.Value, `"`)
			first, _, _ := strings.Cut(path, "/")
			if strings.Contains(first, ".") {
				t.Errorf("%s imports non-standard package %q", entry.Name(), path)
			}
		}
	}
}

func TestGeneratedTableCountsAndSizes(t *testing.T) {
	if CLDRVersion != "49" {
		t.Fatalf("CLDRVersion = %q, want 49", CLDRVersion)
	}
	if len(cldrCardinal) != 225 {
		t.Errorf("cardinal languages = %d, want 225", len(cldrCardinal))
	}
	if len(cldrOrdinal) != 109 {
		t.Errorf("ordinal languages = %d, want 109", len(cldrOrdinal))
	}
	cardinalRules := 0
	for _, rules := range cldrCardinal {
		cardinalRules += len(rules)
	}
	if cardinalRules != 503 {
		t.Errorf("cardinal rules = %d, want 503", cardinalRules)
	}
	distinct := map[string]bool{}
	for _, rules := range cldrCardinal {
		for _, rule := range rules {
			if rule.Expr != "" {
				distinct[rule.Expr] = true
			}
		}
	}
	if len(distinct) != 63 {
		t.Errorf("distinct cardinal expressions = %d, want 63", len(distinct))
	}
	if len(likelyLanguageScript) != 1030 {
		t.Errorf("non-Latn language scripts = %d, want 1030", len(likelyLanguageScript))
	}
	if len(likelyRegionScript) != 121 {
		t.Errorf("differing region scripts = %d, want 121", len(likelyRegionScript))
	}
	for file, wantSize := range map[string]int64{
		"plural_tables.go": 32999,
		"likely_script.go": 19532,
	} {
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() != wantSize {
			t.Errorf("%s is %d bytes, want %d", file, info.Size(), wantSize)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for _, want := range []string{
			"// Code generated",
			"CLDR 49.0.0",
			"raw.githubusercontent.com/unicode-org/cldr-json/49.0.0/cldr-json/cldr-core/supplemental/",
			"package translation",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s missing %q", file, want)
			}
		}
	}
}

func TestEveryGeneratedRuleCompiles(t *testing.T) {
	for lang, rules := range cldrCardinal {
		for _, rule := range rules {
			if _, err := parsePluralExpr(rule.Expr); err != nil {
				t.Errorf("cardinal %s/%s: %v", lang, rule.Category, err)
			}
		}
	}
	for lang, rules := range cldrOrdinal {
		for _, rule := range rules {
			if _, err := parsePluralExpr(rule.Expr); err != nil {
				t.Errorf("ordinal %s/%s: %v", lang, rule.Category, err)
			}
		}
	}
}

func TestRuleShapes(t *testing.T) {
	cases := []struct {
		expr string
		num  string
		want bool
	}{
		{"n = 1", "1", true},
		{"n = 1", "1.0", true},
		{"n = 1", "1.5", false},
		{"n != 1", "2", true},
		{"n != 1", "1", false},
		{"i = 1 and v = 0", "1", true},
		{"i = 1 and v = 0", "1.0", false},
		{"v = 1", "1.5", true},
		{"v = 1", "1", false},
		{"w = 1", "1.5", true},
		{"w = 1", "1.0", false},
		{"t = 5", "1.5", true},
		{"t = 5", "1.05", true},
		{"t = 5", "1.50", true},
		{"f = 50", "1.50", true},
		{"f = 50", "1.5", false},
		{"e = 0", "1", true},
		{"e != 0..5", "1", false},
		{"n % 10 = 1", "21", true},
		{"n % 10 = 1", "12", false},
		{"n = 1,3,5", "3", true},
		{"n = 1,3,5", "4", false},
		{"n = 3..10", "3.5", false},
		{"n != 3..10", "3.5", true},
		{"n = 3..10", "5", true},
		{"n = 3..10 and n % 2 = 1", "5", true},
		{"n = 1 or v = 2", "1.00", true},
		{"n = 1 and i = 1 or v = 2", "1.00", true},
	}
	for _, tc := range cases {
		expr, err := parsePluralExpr(tc.expr)
		if err != nil {
			t.Fatalf("parse %q: %v", tc.expr, err)
		}
		arg, err := Decimal(tc.num)
		if err != nil {
			t.Fatalf("Decimal(%q): %v", tc.num, err)
		}
		if got := expr.matches(arg.num); got != tc.want {
			t.Errorf("%q with %s = %v, want %v", tc.expr, tc.num, got, tc.want)
		}
	}
}

func TestUnicodeNoticeAndLicense(t *testing.T) {
	license, err := os.ReadFile(filepath.Join("third_party", "unicode", "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"UNICODE LICENSE V3",
		"Copyright © 1991-2026 Unicode, Inc.",
		"Permission is hereby granted, free of charge",
		`THE DATA FILES AND SOFTWARE ARE PROVIDED "AS IS"`,
		"Except as contained in this notice",
	} {
		if !strings.Contains(string(license), want) {
			t.Errorf("LICENSE missing %q", want)
		}
	}
	notice, err := os.ReadFile(filepath.Join("third_party", "unicode", "NOTICE"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"CLDR 49.0.0",
		`_cldrVersion: "49"`,
		`_unicodeVersion: "16.0.0"`,
		"https://raw.githubusercontent.com/unicode-org/cldr-json/49.0.0/cldr-json/cldr-core/supplemental/plurals.json",
		"https://raw.githubusercontent.com/unicode-org/cldr-json/49.0.0/cldr-json/cldr-core/supplemental/ordinals.json",
		"https://raw.githubusercontent.com/unicode-org/cldr-json/49.0.0/cldr-json/cldr-core/supplemental/likelySubtags.json",
		"166cc4c4d7f45a3888c781e4e48974aab40f50bd42e592eacdcc79419f280353",
		"3d2b2e70009e0d655f459683d1a32a124b13e75438c7ddc084e6597d3b460e6a",
		"95447c75a7e54f7f9900f696ca96881aa2f6fab26d3c1f897f5f3c2a21e876fb",
		"2026-12-27",
		"plural_tables.go",
		"likely_script.go",
		"not the author or endorser",
	} {
		if !strings.Contains(string(notice), want) {
			t.Errorf("NOTICE missing %q", want)
		}
	}
}
