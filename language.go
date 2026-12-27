package translation

import (
	"errors"
	"fmt"
	"strings"
)

// Limits on language tags and Accept-Language input.
const (
	MaxLanguageBytes        = 64
	MaxAcceptLanguageBytes  = 2048
	MaxAcceptLanguageRanges = 16
)

// ErrInvalidLanguage reports a malformed language tag.
var ErrInvalidLanguage = errors.New("translation: invalid language tag")

// Language is a canonical BCP 47-like language tag. Use ParseLanguage, or a
// string constant in the canonical form, to obtain a Language.
type Language string

func (l Language) String() string { return string(l) }

func invalidLanguage(raw string) error {
	if len(raw) > MaxLanguageBytes {
		return fmt.Errorf("%w: language tag is %d bytes, maximum is %d", ErrInvalidLanguage, len(raw), MaxLanguageBytes)
	}
	return fmt.Errorf("%w: %s", ErrInvalidLanguage, quoteBounded(raw))
}

// ParseLanguage normalizes a language tag. Underscores become hyphens; the
// primary language is lower case, a script is title case and a region is upper
// case. The accepted shape is language[-Script][-Region][-x-private...] or
// x-private..., bounded by MaxLanguageBytes. Unknown but syntactically valid
// tags are accepted.
func ParseLanguage(raw string) (Language, error) {
	if raw == "" || len(raw) > MaxLanguageBytes {
		return "", invalidLanguage(raw)
	}
	normalized := strings.ReplaceAll(raw, "_", "-")
	if normalized == "" || normalized[0] == '-' || normalized[len(normalized)-1] == '-' {
		return "", invalidLanguage(raw)
	}
	parts := strings.Split(normalized, "-")
	for _, part := range parts {
		if part == "" || len(part) > 8 {
			return "", invalidLanguage(raw)
		}
		for i := 0; i < len(part); i++ {
			if !asciiAlnum(part[i]) {
				return "", invalidLanguage(raw)
			}
		}
	}
	first := strings.ToLower(parts[0])
	if first == "x" {
		if len(parts) < 2 {
			return "", invalidLanguage(raw)
		}
		parts[0] = "x"
		for i := 1; i < len(parts); i++ {
			parts[i] = strings.ToLower(parts[i])
		}
		return Language(strings.Join(parts, "-")), nil
	}
	if len(first) < 2 || len(first) > 8 {
		return "", invalidLanguage(raw)
	}
	for i := 0; i < len(first); i++ {
		if first[i] < 'a' || first[i] > 'z' {
			return "", invalidLanguage(raw)
		}
	}
	out := []string{first}
	idx := 1
	if idx < len(parts) && len(parts[idx]) == 4 && allLetters(parts[idx]) {
		out = append(out, strings.ToUpper(parts[idx][:1])+strings.ToLower(parts[idx][1:]))
		idx++
	}
	if idx < len(parts) && ((len(parts[idx]) == 2 && allLetters(parts[idx])) || (len(parts[idx]) == 3 && allDigits(parts[idx]))) {
		out = append(out, strings.ToUpper(parts[idx]))
		idx++
	}
	if idx < len(parts) && strings.EqualFold(parts[idx], "x") {
		if idx+1 >= len(parts) {
			return "", invalidLanguage(raw)
		}
		out = append(out, "x")
		for j := idx + 1; j < len(parts); j++ {
			out = append(out, strings.ToLower(parts[j]))
		}
		idx = len(parts)
	}
	if idx != len(parts) {
		return "", invalidLanguage(raw)
	}
	return Language(strings.Join(out, "-")), nil
}

func asciiLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func asciiDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func asciiAlnum(c byte) bool {
	return asciiLetter(c) || asciiDigit(c)
}

func allLetters(s string) bool {
	for i := 0; i < len(s); i++ {
		if !asciiLetter(s[i]) {
			return false
		}
	}
	return len(s) > 0
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !asciiDigit(s[i]) {
			return false
		}
	}
	return len(s) > 0
}

// likelyScriptOfParts returns the CLDR 49 likely script for canonical parts
// (language, optional script, optional region). An explicit script wins; a
// language-region entry that differs from the language wins next; otherwise
// the language's script is used, with Latn as the default.
func likelyScriptOfParts(parts []string) string {
	if len(parts) >= 2 && len(parts[1]) == 4 && allLetters(parts[1]) {
		return parts[1]
	}
	base := likelyLanguageScript[parts[0]]
	if base == "" {
		base = "Latn"
	}
	if len(parts) >= 2 {
		if script := likelyRegionScript[parts[0]+"-"+parts[1]]; script != "" {
			return script
		}
	}
	return base
}

// parentLanguage returns the next automatic catalog-fallback tag of l. A tag
// may fall back to a shorter one only when both have the same likely script. It
// strips private-use suffixes and regions, drops a script only when that script
// is the language's likely script, maps a region whose likely script differs
// from the language's to the language-script form, and gives a bare language
// its likely script so a catalog named either way can be found.
func parentLanguage(l Language) (Language, bool) {
	parts := strings.Split(string(l), "-")
	if l == "" || parts[0] == "x" {
		return "", false
	}
	if len(parts) == 1 {
		if parts[0] == "und" {
			return "", false
		}
		script := likelyLanguageScript[parts[0]]
		if script == "" {
			script = "Latn"
		}
		return Language(parts[0] + "-" + script), true
	}
	for i := 1; i < len(parts); i++ {
		if parts[i] == "x" {
			if i == 1 {
				return Language(parts[0]), true
			}
			parent, err := ParseLanguage(strings.Join(parts[:i], "-"))
			if err != nil {
				return "", false
			}
			return parent, true
		}
	}
	idx := 1
	explicitScript := ""
	if idx < len(parts) && len(parts[idx]) == 4 && allLetters(parts[idx]) {
		explicitScript = parts[idx]
		idx++
	}
	region := ""
	if idx < len(parts) {
		region = parts[idx]
		idx++
	}
	if idx != len(parts) {
		return "", false
	}
	baseScript := likelyLanguageScript[parts[0]]
	if baseScript == "" {
		baseScript = "Latn"
	}
	if region != "" {
		if explicitScript == "" {
			if rs := likelyRegionScript[parts[0]+"-"+region]; rs != "" && rs != baseScript {
				parent, err := ParseLanguage(parts[0] + "-" + rs)
				if err != nil {
					return "", false
				}
				return parent, true
			}
		}
		short := []string{parts[0]}
		if explicitScript != "" {
			short = append(short, explicitScript)
		}
		if likelyScriptOfParts(short) != likelyScriptOfParts(parts) {
			return "", false
		}
		parent, err := ParseLanguage(strings.Join(short, "-"))
		if err != nil {
			return "", false
		}
		return parent, true
	}
	if explicitScript != "" {
		if explicitScript != baseScript {
			return "", false
		}
		parent, err := ParseLanguage(parts[0])
		if err != nil {
			return "", false
		}
		return parent, true
	}
	return "", false
}
