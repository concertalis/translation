// Command cldrgen generates the plural and likely-script tables from pinned
// CLDR JSON sources. Run it from the repository root:
//
//	go run ./internal/cldrgen
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	cldrRelease = "49.0.0"
	cldrVersion = "49"
	cldrBase    = "https://raw.githubusercontent.com/unicode-org/cldr-json/49.0.0/cldr-json/cldr-core/supplemental/"
)

type sourcePin struct {
	name string
	sha  string
	size int
}

var pinnedSources = []sourcePin{
	{name: "plurals.json", sha: "166cc4c4d7f45a3888c781e4e48974aab40f50bd42e592eacdcc79419f280353", size: 76770},
	{name: "ordinals.json", sha: "3d2b2e70009e0d655f459683d1a32a124b13e75438c7ddc084e6597d3b460e6a", size: 19570},
	{name: "likelySubtags.json", sha: "95447c75a7e54f7f9900f696ca96881aa2f6fab26d3c1f897f5f3c2a21e876fb", size: 222356},
}

type supplementalFile struct {
	Supplemental struct {
		Cardinal      map[string]map[string]string `json:"plurals-type-cardinal"`
		Ordinal       map[string]map[string]string `json:"plurals-type-ordinal"`
		LikelySubtags map[string]string            `json:"likelySubtags"`
		Version       versionInfo                  `json:"version"`
	} `json:"supplemental"`
}

type versionInfo struct {
	Unicode string `json:"_unicodeVersion"`
	CLDR    string `json:"_cldrVersion"`
}

var categoryOrder = []string{"zero", "one", "two", "few", "many", "other"}

// generate reads the pinned CLDR files from sourcesDir and returns the two
// generated Go source files. The output is deterministic and gofmt-formatted.
func generate(sourcesDir string) ([]byte, []byte, error) {
	raw := make(map[string][]byte, len(pinnedSources))
	for _, pin := range pinnedSources {
		path := filepath.Join(sourcesDir, pin.name)
		data, err := os.ReadFile(path) //nolint:gosec // path joins the pinned source directory with a fixed file name
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", pin.name, err)
		}
		if len(data) != pin.size {
			return nil, nil, fmt.Errorf("%s is %d bytes, want %d", pin.name, len(data), pin.size)
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != pin.sha {
			return nil, nil, fmt.Errorf("%s SHA-256 is %s, want %s", pin.name, got, pin.sha)
		}
		raw[pin.name] = data
	}

	var plurals, ordinals, likely supplementalFile
	if err := decodePinned("plurals.json", raw["plurals.json"], &plurals); err != nil {
		return nil, nil, err
	}
	if err := decodePinned("ordinals.json", raw["ordinals.json"], &ordinals); err != nil {
		return nil, nil, err
	}
	if err := decodePinned("likelySubtags.json", raw["likelySubtags.json"], &likely); err != nil {
		return nil, nil, err
	}

	pluralSrc, err := generatePluralTables(plurals.Supplemental.Cardinal, ordinals.Supplemental.Ordinal)
	if err != nil {
		return nil, nil, err
	}
	likelySrc, err := generateLikelyScripts(likely.Supplemental.LikelySubtags)
	if err != nil {
		return nil, nil, err
	}
	return pluralSrc, likelySrc, nil
}

func decodePinned(name string, data []byte, out *supplementalFile) error {
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}
	if out.Supplemental.Version.CLDR != cldrVersion {
		return fmt.Errorf("%s CLDR version %q, want %q", name, out.Supplemental.Version.CLDR, cldrVersion)
	}
	if out.Supplemental.Version.Unicode != "16.0.0" {
		return fmt.Errorf("%s Unicode version %q, want 16.0.0", name, out.Supplemental.Version.Unicode)
	}
	return nil
}

func generatePluralTables(cardinal, ordinal map[string]map[string]string) ([]byte, error) {
	var b strings.Builder
	b.WriteString("// Code generated from CLDR " + cldrRelease + " plurals.json and ordinals.json; DO NOT EDIT.\n")
	b.WriteString("// Sources:\n")
	b.WriteString("//   " + cldrBase + "plurals.json\n")
	b.WriteString("//   " + cldrBase + "ordinals.json\n\n")
	b.WriteString("package translation\n\n")
	b.WriteString("// CLDRVersion is the CLDR release from which the plural rules are generated.\n")
	b.WriteString("const CLDRVersion = \"" + cldrVersion + "\"\n\n")
	b.WriteString("type pluralRule struct {\n\tCategory string\n\tExpr     string\n}\n\n")
	writePluralMap(&b, "cldrCardinal", cardinal)
	b.WriteString("\n")
	writePluralMap(&b, "cldrOrdinal", ordinal)
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return nil, fmt.Errorf("format plural tables: %w", err)
	}
	return src, nil
}

func writePluralMap(b *strings.Builder, name string, rules map[string]map[string]string) {
	langs := make([]string, 0, len(rules))
	for lang := range rules {
		langs = append(langs, lang)
	}
	sort.Strings(langs)
	b.WriteString("var " + name + " = map[string][]pluralRule{\n")
	for _, lang := range langs {
		cats := rules[lang]
		b.WriteString("\t" + quote(lang) + ": {")
		first := true
		for _, cat := range categoryOrder {
			key := "pluralRule-count-" + cat
			value, ok := cats[key]
			if !ok {
				continue
			}
			if !first {
				b.WriteString(", ")
			}
			first = false
			expr := value
			if i := strings.IndexByte(expr, '@'); i >= 0 {
				expr = expr[:i]
			}
			expr = strings.TrimSpace(expr)
			b.WriteString("{Category: " + quote(cat) + ", Expr: " + quote(expr) + "}")
		}
		b.WriteString("},\n")
	}
	b.WriteString("}\n")
}

func generateLikelyScripts(likely map[string]string) ([]byte, error) {
	languageScript := make(map[string]string)
	regionScript := make(map[string]string)
	keys := make([]string, 0, len(likely))
	for key := range likely {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		lang, script, region, ok := splitLikelyTag(key)
		if !ok || script != "" || region != "" {
			continue
		}
		_, valueScript, _, ok := splitLikelyTag(likely[key])
		if !ok {
			return nil, fmt.Errorf("likelySubtags entry %q has malformed value %q", key, likely[key])
		}
		if valueScript != "Latn" {
			languageScript[lang] = valueScript
		}
	}
	for _, key := range keys {
		lang, script, region, ok := splitLikelyTag(key)
		if !ok {
			continue
		}
		if script != "" || region == "" {
			continue
		}
		_, valueScript, _, ok := splitLikelyTag(likely[key])
		if !ok {
			return nil, fmt.Errorf("likelySubtags entry %q has malformed value %q", key, likely[key])
		}
		base := languageScript[lang]
		if base == "" {
			base = "Latn"
		}
		if valueScript != base {
			regionScript[key] = valueScript
		}
	}

	var b strings.Builder
	b.WriteString("// Code generated from CLDR " + cldrRelease + " likelySubtags.json; DO NOT EDIT.\n")
	b.WriteString("// Source: " + cldrBase + "likelySubtags.json\n\n")
	b.WriteString("package translation\n\n")
	b.WriteString("// likelyLanguageScript holds the likely script of each language whose likely\n")
	b.WriteString("// script is not Latn. Latn is the default when a language is absent. The " + strconv.Itoa(len(languageScript)) + "\n")
	b.WriteString("// entries are generated from CLDR " + cldrVersion + " likelySubtags.json.\n")
	writeScriptMap(&b, "likelyLanguageScript", languageScript)
	b.WriteString("\n")
	b.WriteString("// likelyRegionScript holds language-region entries whose likely script\n")
	b.WriteString("// differs from the language's likely script. Other regions inherit the\n")
	b.WriteString("// language script. The " + strconv.Itoa(len(regionScript)) + " entries are generated from CLDR " + cldrVersion + " likelySubtags.json.\n")
	writeScriptMap(&b, "likelyRegionScript", regionScript)
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return nil, fmt.Errorf("format likely script table: %w", err)
	}
	return src, nil
}

func writeScriptMap(b *strings.Builder, name string, values map[string]string) {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	b.WriteString("var " + name + " = map[string]string{\n")
	for _, key := range keys {
		b.WriteString("\t" + quote(key) + ": " + quote(values[key]) + ",\n")
	}
	b.WriteString("}\n")
}

func splitLikelyTag(tag string) (lang, script, region string, ok bool) {
	parts := strings.Split(tag, "-")
	if len(parts) == 0 || parts[0] == "" {
		return "", "", "", false
	}
	lang = parts[0]
	i := 1
	if i < len(parts) && len(parts[i]) == 4 && allLetters(parts[i]) {
		script = parts[i]
		i++
	}
	if i < len(parts) && ((len(parts[i]) == 2 && allLetters(parts[i])) || (len(parts[i]) == 3 && allDigits(parts[i]))) {
		region = parts[i]
		i++
	}
	if i != len(parts) {
		return "", "", "", false
	}
	return lang, script, region, true
}

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func allLetters(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isASCIILetter(s[i]) {
			return false
		}
	}
	return len(s) > 0
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

func quote(s string) string { return strconv.Quote(s) }
