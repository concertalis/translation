package translation

import "sort"

// checkCatalogs reports the gaps a go test should fail on: default keys absent
// from another catalog, plural/ordinal categories the catalog's language needs
// but a message omits, and categories the language never uses.
func checkCatalogs(catalogs map[Language]*catalog, defaultLang Language, languages []Language) []Finding {
	defaultCat := catalogs[defaultLang]
	var findings []Finding
	for _, lang := range languages {
		cat := catalogs[lang]
		if lang != defaultLang {
			for key := range defaultCat.messages {
				if _, ok := cat.messages[key]; !ok {
					findings = append(findings, Finding{Language: lang, Key: key, Kind: MissingTranslation})
				}
			}
		}
		for key, msg := range cat.messages {
			for _, part := range msg.parts {
				if part.kind != partPlural {
					continue
				}
				needed := make(map[string]bool)
				for _, category := range pluralCategories(lang, part.ordinal) {
					needed[category] = true
				}
				have := make(map[string]bool)
				for _, br := range part.branches {
					if br.exact {
						continue
					}
					have[br.selector] = true
					if !needed[br.selector] {
						findings = append(findings, Finding{Language: lang, Key: key, Kind: UnusedPluralForm, Form: br.selector, Arg: part.arg})
					}
				}
				for _, category := range pluralCategories(lang, part.ordinal) {
					if !have[category] {
						findings = append(findings, Finding{Language: lang, Key: key, Kind: MissingPluralForm, Form: category, Arg: part.arg})
					}
				}
			}
		}
	}
	sort.Slice(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if a.Language != b.Language {
			return a.Language < b.Language
		}
		if a.Key != b.Key {
			return a.Key < b.Key
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Form != b.Form {
			return a.Form < b.Form
		}
		return a.Arg < b.Arg
	})
	return findings
}
