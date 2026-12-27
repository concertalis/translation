package translation

import (
	"sort"
	"strconv"
	"strings"
)

type acceptRange struct {
	tag   Language
	wild  bool
	q     int // 0..1000
	order int
}

// Negotiate chooses a loaded catalog language. Application preferences are
// tried first in order; then Accept-Language ranges are considered by weight,
// with ties in header order. Invalid or hostile input never fails the call:
// oversized headers are ignored, and a call with no match returns the default.
func (t *Translator) Negotiate(acceptLanguage string, preferred ...Language) Language {
	for _, pref := range preferred {
		if pref == "" {
			continue
		}
		canonical, err := ParseLanguage(string(pref))
		if err != nil {
			continue
		}
		if loaded, ok := t.resolveLoaded(canonical); ok {
			return loaded
		}
	}
	if len(acceptLanguage) > MaxAcceptLanguageBytes {
		return t.defaultLang
	}
	ranges := parseAcceptLanguage(acceptLanguage)
	var excludedTags []Language
	positiveExact := make(map[Language]bool)
	wildcardExcluded := false
	for _, r := range ranges {
		if r.wild {
			if r.q == 0 {
				wildcardExcluded = true
			}
			continue
		}
		if r.q == 0 {
			excludedTags = append(excludedTags, r.tag)
		} else {
			positiveExact[r.tag] = true
		}
	}
	isExcluded := func(lang Language) bool {
		if positiveExact[lang] {
			return false
		}
		for _, excluded := range excludedTags {
			if lang == excluded || strings.HasPrefix(string(lang), string(excluded)+"-") {
				return true
			}
		}
		return false
	}
	for _, r := range ranges {
		if r.q == 0 {
			continue
		}
		if r.wild {
			if wildcardExcluded {
				continue
			}
			candidate := t.defaultLang
			if isExcluded(candidate) {
				candidate = ""
				for _, lang := range t.languages {
					if !isExcluded(lang) {
						candidate = lang
						break
					}
				}
			}
			if candidate != "" {
				return candidate
			}
			continue
		}
		if loaded, ok := t.resolveLoaded(r.tag); ok && !isExcluded(loaded) {
			return loaded
		}
	}
	return t.defaultLang
}

func parseAcceptLanguage(header string) []acceptRange {
	var out []acceptRange
	seenItems := 0
	for item := range strings.SplitSeq(header, ",") {
		seenItems++
		if seenItems > MaxAcceptLanguageRanges {
			break
		}
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.Split(item, ";")
		tagText := strings.TrimSpace(parts[0])
		if tagText == "" {
			continue
		}
		q := 1000
		valid := true
		for _, param := range parts[1:] {
			param = strings.TrimSpace(param)
			if param == "" {
				continue
			}
			name, value, ok := strings.Cut(param, "=")
			if !ok {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(name), "q") {
				parsed, ok := parseQ(strings.TrimSpace(value))
				if !ok {
					valid = false
					break
				}
				q = parsed
			}
		}
		if !valid {
			continue
		}
		if tagText == "*" {
			out = append(out, acceptRange{wild: true, q: q, order: len(out)})
			continue
		}
		lang, ok := parseAcceptTag(tagText)
		if !ok {
			continue
		}
		out = append(out, acceptRange{tag: lang, q: q, order: len(out)})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].q > out[j].q })
	return out
}

// parseAcceptTag takes the part of an Accept-Language tag that v0.1.0
// understands: language[-Script][-Region][-x-private...]. Variant and
// extension subtags after that prefix are ignored, so pt-BR-u-ca-gregory is
// pt-BR and de-CH-1996 is de-CH. Overlong or malformed tags are skipped.
func parseAcceptTag(raw string) (Language, bool) {
	if raw == "" || len(raw) > MaxLanguageBytes {
		return "", false
	}
	normalized := strings.ReplaceAll(raw, "_", "-")
	parts := strings.Split(normalized, "-")
	for _, part := range parts {
		if part == "" || len(part) > 8 {
			return "", false
		}
		for i := 0; i < len(part); i++ {
			if !asciiAlnum(part[i]) {
				return "", false
			}
		}
	}
	first := strings.ToLower(parts[0])
	if first == "x" {
		lang, err := ParseLanguage(raw)
		return lang, err == nil
	}
	if len(first) < 2 || len(first) > 8 || !allLetters(first) {
		return "", false
	}
	end := 1
	if end < len(parts) && len(parts[end]) == 4 && allLetters(parts[end]) {
		end++
	}
	if end < len(parts) && ((len(parts[end]) == 2 && allLetters(parts[end])) || (len(parts[end]) == 3 && allDigits(parts[end]))) {
		end++
	}
	if end < len(parts) && strings.EqualFold(parts[end], "x") {
		end = len(parts)
	}
	lang, err := ParseLanguage(strings.Join(parts[:end], "-"))
	if err != nil {
		return "", false
	}
	return lang, true
}

func parseQ(text string) (int, bool) {
	if text == "" {
		return 0, false
	}
	whole, frac, hasDot := strings.Cut(text, ".")
	if whole == "" || len(whole) > 1 || whole[0] < '0' || whole[0] > '1' {
		return 0, false
	}
	q := int(whole[0]-'0') * 1000
	if hasDot {
		if frac == "" || len(frac) > 3 {
			return 0, false
		}
		for i := 0; i < len(frac); i++ {
			if frac[i] < '0' || frac[i] > '9' {
				return 0, false
			}
		}
		padded := frac + strings.Repeat("0", 3-len(frac))
		value, err := strconv.Atoi(padded)
		if err != nil {
			return 0, false
		}
		q += value
	}
	if q > 1000 {
		return 0, false
	}
	return q, true
}
