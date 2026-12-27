package translation

import (
	"fmt"
	"strings"
)

// Parts renders key in lang and returns plain-text pieces naming substituted
// arguments. It never panics and never returns an empty result.
func (t *Translator) Parts(lang Language, key string, args Args) []Part {
	parts, _ := t.resolveParts(lang, key, args, false)
	return parts
}

// Lookup renders key in lang when the requested language or one of its
// fallbacks, including the default catalog, has the key. It returns "" and
// false when no catalog has the key, and does not report ProblemMissingKey for
// that expected miss; the caller can then use its own fallback text. Problems
// inside a found message (missing or wrong-type arguments, empty output) and
// a missing or invalid language match are still reported to Config.OnProblem.
func (t *Translator) Lookup(lang Language, key string, args Args) (string, bool) {
	parts, ok := t.resolveParts(lang, key, args, true)
	if !ok {
		return "", false
	}
	return joinParts(parts), true
}

func (t *Translator) resolveParts(lang Language, key string, args Args, optional bool) ([]Part, bool) {
	canonical, err := ParseLanguage(string(lang))
	if err != nil {
		t.report(Problem{Kind: ProblemUnsupportedLanguage, Language: lang, Key: key, Detail: err.Error()})
		if optional {
			return t.renderOptional(t.catalogs[t.defaultLang], key, args, lang)
		}
		return t.renderInCatalog(t.catalogs[t.defaultLang], key, args, lang), true
	}
	problemLang := canonical
	if canonical == TestLanguage {
		if optional {
			return t.lookupTest(key, args)
		}
		return t.renderTest(key, args), true
	}
	var found *catalog
	for _, candidate := range t.chainFor(canonical) {
		cat, ok := t.catalogs[candidate]
		if !ok {
			continue
		}
		if _, ok := cat.messages[key]; ok {
			found = cat
			break
		}
	}
	// en-GB served by an en catalog is an ordinary fallback, also when en is the
	// default. Only a language that leads to no catalog is unsupported.
	if _, ok := t.resolveLoaded(canonical); !ok {
		t.report(Problem{Kind: ProblemUnsupportedLanguage, Language: problemLang, Key: key, Detail: "no catalog matches the requested language"})
	}
	if found == nil {
		if optional {
			return nil, false
		}
		t.report(Problem{Kind: ProblemMissingKey, Language: problemLang, Key: key})
		return []Part{{Text: fmt.Sprintf("[[missing:%q]]", key)}}, true
	}
	if optional {
		return t.renderOptional(found, key, args, problemLang)
	}
	return t.renderInCatalog(found, key, args, problemLang), true
}

func (t *Translator) lookupTest(key string, args Args) ([]Part, bool) {
	cat := t.catalogs[t.defaultLang]
	msg, ok := cat.messages[key]
	if !ok {
		return nil, false
	}
	parts := t.evalMessage(cat, msg, args, key, TestLanguage)
	if renderedText(parts) == "" {
		t.report(Problem{Kind: ProblemEmptyOutput, Language: TestLanguage, Key: key})
		return nil, false
	}
	return append([]Part{{Text: "⟦" + key + "⟧ "}}, parts...), true
}

func (t *Translator) renderOptional(cat *catalog, key string, args Args, problemLang Language) ([]Part, bool) {
	msg, ok := cat.messages[key]
	if !ok {
		return nil, false
	}
	parts := t.evalMessage(cat, msg, args, key, problemLang)
	if renderedText(parts) == "" {
		t.report(Problem{Kind: ProblemEmptyOutput, Language: problemLang, Key: key})
		return nil, false
	}
	return parts, true
}

func joinParts(parts []Part) string {
	if len(parts) == 1 {
		return parts[0].Text
	}
	var b strings.Builder
	for _, part := range parts {
		b.WriteString(part.Text)
	}
	return b.String()
}

func (t *Translator) renderTest(key string, args Args) []Part {
	cat := t.catalogs[t.defaultLang]
	prefix := Part{Text: "⟦" + key + "⟧ "}
	msg, ok := cat.messages[key]
	if !ok {
		t.report(Problem{Kind: ProblemMissingKey, Language: TestLanguage, Key: key})
		return []Part{prefix, {Text: fmt.Sprintf("[[missing:%q]]", key)}}
	}
	parts := t.evalMessage(cat, msg, args, key, TestLanguage)
	if renderedText(parts) == "" {
		t.report(Problem{Kind: ProblemEmptyOutput, Language: TestLanguage, Key: key})
		parts = []Part{{Text: fmt.Sprintf("[[empty:%q]]", key)}}
	}
	return append([]Part{prefix}, parts...)
}

func (t *Translator) renderInCatalog(cat *catalog, key string, args Args, problemLang Language) []Part {
	msg, ok := cat.messages[key]
	if !ok {
		t.report(Problem{Kind: ProblemMissingKey, Language: problemLang, Key: key})
		return []Part{{Text: fmt.Sprintf("[[missing:%q]]", key)}}
	}
	parts := t.evalMessage(cat, msg, args, key, problemLang)
	if renderedText(parts) == "" {
		t.report(Problem{Kind: ProblemEmptyOutput, Language: problemLang, Key: key})
		return []Part{{Text: fmt.Sprintf("[[empty:%q]]", key)}}
	}
	return parts
}

func renderedText(parts []Part) string {
	var b strings.Builder
	for _, part := range parts {
		b.WriteString(part.Text)
	}
	return b.String()
}

func (t *Translator) evalMessage(cat *catalog, msg *message, args Args, key string, problemLang Language) []Part {
	reported := make(map[string]bool)
	report := func(p Problem) {
		sig := string(p.Kind) + "\x00" + p.Arg
		if reported[sig] {
			return
		}
		reported[sig] = true
		p.Language = problemLang
		p.Key = key
		t.report(p)
	}
	var parts []Part
	appendArg := func(dest *[]Part, name string) {
		value, ok := args[name]
		if !ok {
			report(Problem{Kind: ProblemMissingArg, Arg: name})
			*dest = append(*dest, Part{Text: "[[missing-arg:" + name + "]]", Arg: name})
			return
		}
		*dest = append(*dest, Part{Text: value.display, Arg: name})
	}
	for _, part := range msg.parts {
		switch part.kind {
		case partText:
			parts = append(parts, Part{Text: part.text})
		case partArg:
			appendArg(&parts, part.arg)
		case partPlural:
			value, ok := args[part.arg]
			if !ok {
				report(Problem{Kind: ProblemMissingArg, Arg: part.arg})
				marker := "[[missing-arg:" + part.arg + "]]"
				parts = append(parts, t.evalBranch(part, "other", marker, part.arg, marker, args, appendArg)...)
				continue
			}
			if !value.isNumber() {
				report(Problem{Kind: ProblemWrongType, Arg: part.arg, Detail: "plural and ordinal selectors need a numeric argument"})
				marker := "[[invalid-arg:" + part.arg + "]]"
				parts = append(parts, t.evalBranch(part, "other", marker, part.arg, marker, args, appendArg)...)
				continue
			}
			selected := ""
			for _, br := range part.branches {
				if br.exact && value.num.equalsDigits(strings.TrimPrefix(br.selector, "=")) {
					selected = br.selector
					break
				}
			}
			if selected == "" {
				selected = matchPlural(cat.language, part.ordinal, value.num)
			}
			parts = append(parts, t.evalBranch(part, selected, value.display, part.arg, "", args, appendArg)...)
		case partSelect:
			value, ok := args[part.arg]
			if !ok {
				report(Problem{Kind: ProblemMissingArg, Arg: part.arg})
				marker := "[[missing-arg:" + part.arg + "]]"
				parts = append(parts, t.evalBranch(part, "other", "", part.arg, marker, args, appendArg)...)
				continue
			}
			parts = append(parts, t.evalBranch(part, value.display, "", part.arg, "", args, appendArg)...)
		}
	}
	return parts
}

func (t *Translator) evalBranch(part msgPart, selector, hashText, selectorArg, overrideText string, args Args, appendArg func(*[]Part, string)) []Part {
	var chosen *branch
	for i := range part.branches {
		if part.branches[i].selector == selector {
			chosen = &part.branches[i]
			break
		}
	}
	if chosen == nil {
		for i := range part.branches {
			if part.branches[i].selector == "other" {
				chosen = &part.branches[i]
				break
			}
		}
	}
	if chosen == nil {
		return nil
	}
	var parts []Part
	for _, piece := range chosen.pieces {
		switch piece.kind {
		case pieceText:
			parts = append(parts, Part{Text: piece.text})
		case pieceHash:
			parts = append(parts, Part{Text: hashText, Arg: selectorArg})
		case pieceArg:
			if overrideText != "" && piece.arg == selectorArg {
				parts = append(parts, Part{Text: overrideText, Arg: piece.arg})
				break
			}
			appendArg(&parts, piece.arg)
		}
	}
	return parts
}
