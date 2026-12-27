package translation

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// TestLanguage is the built-in pseudo-language. It renders the default
// catalog's message with the key in corner brackets, so any text on a page
// without the marker did not come from translation.
const TestLanguage Language = "und-x-test"

// ProblemKind classifies a runtime resolution problem reported to
// Config.OnProblem.
type ProblemKind string

const (
	ProblemMissingKey          ProblemKind = "missing_key"
	ProblemMissingArg          ProblemKind = "missing_arg"
	ProblemWrongType           ProblemKind = "wrong_type"
	ProblemUnsupportedLanguage ProblemKind = "unsupported_language"
	ProblemEmptyOutput         ProblemKind = "empty_output"
)

// Problem is a developer-facing diagnostic. It is not an error returned to a
// user; Translate still returns visible non-empty text.
type Problem struct {
	Kind     ProblemKind
	Language Language
	Key      string
	Arg      string
	Detail   string
}

// Config configures Load. Default is required and must have a catalog.
// Fallbacks maps a language to the catalog tried before its automatic parent.
// OnProblem, when set, is called synchronously from Translate, Lookup and
// Parts and must be safe for concurrent use.
//
//nolint:govet // field order follows the documented public contract
type Config struct {
	Default   Language
	Fallbacks map[Language]Language
	OnProblem func(Problem)
}

// Part is one piece of a rendered message. Text is plain text; Arg is the
// argument name when the piece is a substituted argument (including '#'), and
// empty for literal message text. A template may wrap parts by Arg using its
// own escaping.
type Part struct {
	Text string
	Arg  string
}

// FindingKind classifies an issue reported by Check for a catalog test.
type FindingKind string

const (
	MissingTranslation FindingKind = "missing_translation"
	MissingPluralForm  FindingKind = "missing_plural_form"
	UnusedPluralForm   FindingKind = "unused_plural_form"
)

// Finding is one static catalog issue reported by Check. Form is the CLDR
// plural or ordinal category for plural findings; Arg is the selector argument
// name. Both are empty for MissingTranslation.
type Finding struct {
	Language Language
	Key      string
	Kind     FindingKind
	Form     string
	Arg      string
}

// Translator is an immutable set of loaded catalogs. It is safe for concurrent
// use by many goroutines. To reload, build a new Translator and swap the
// pointer in the application.
type Translator struct {
	defaultLang Language
	catalogs    map[Language]*catalog
	languages   []Language
	fallbacks   map[Language]Language
	chains      map[Language][]Language
	onProblem   func(Problem)
	findings    []Finding
}

// Load reads every regular *.json file in the root of fsys as one catalog.
// Other entries are ignored. All catalog and configuration errors are returned
// here, never at the first request.
func Load(fsys fs.FS, cfg Config) (*Translator, error) {
	if fsys == nil {
		return nil, fmt.Errorf("%w: nil fs.FS", ErrInvalidConfig)
	}
	if cfg.Default == "" {
		return nil, fmt.Errorf("%w: default language is required", ErrInvalidConfig)
	}
	defaultLang, err := ParseLanguage(string(cfg.Default))
	if err != nil {
		return nil, fmt.Errorf("%w: default %w", ErrInvalidConfig, err)
	}
	fallbacks, err := normalizeFallbacks(cfg.Fallbacks, defaultLang)
	if err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("%w: read catalog directory: %w", ErrInvalidConfig, err)
	}
	catalogs := make(map[Language]*catalog)
	sourceFiles := make(map[Language]string)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := fs.ReadFile(fsys, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("%w: read %s: %w", ErrInvalidConfig, entry.Name(), err)
		}
		cat, err := parseCatalog(entry.Name(), data)
		if err != nil {
			return nil, err
		}
		if first, dup := sourceFiles[cat.language]; dup {
			return nil, fmt.Errorf("%w: %s in %s and %s", ErrDuplicateCatalog, cat.language, first, entry.Name())
		}
		sourceFiles[cat.language] = entry.Name()
		catalogs[cat.language] = cat
	}
	if len(catalogs) == 0 {
		return nil, fmt.Errorf("%w: no catalogs found", ErrInvalidConfig)
	}
	if _, ok := catalogs[defaultLang]; !ok {
		return nil, fmt.Errorf("%w: default catalog %s is not loaded", ErrInvalidConfig, defaultLang)
	}
	languages := make([]Language, 0, len(catalogs))
	for lang := range catalogs {
		languages = append(languages, lang)
	}
	slices.Sort(languages)
	t := &Translator{
		defaultLang: defaultLang,
		catalogs:    catalogs,
		languages:   languages,
		fallbacks:   fallbacks,
		onProblem:   cfg.OnProblem,
		findings:    checkCatalogs(catalogs, defaultLang, languages),
	}
	t.chains = make(map[Language][]Language, len(languages))
	for _, lang := range languages {
		t.chains[lang] = t.buildChain(lang)
	}
	return t, nil
}

func normalizeFallbacks(raw map[Language]Language, defaultLang Language) (map[Language]Language, error) {
	fallbacks := make(map[Language]Language, len(raw))
	keys := make([]Language, 0, len(raw))
	for key := range raw {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, rawKey := range keys {
		key, err := ParseLanguage(string(rawKey))
		if err != nil {
			return nil, fmt.Errorf("%w: fallback key %w", ErrInvalidConfig, err)
		}
		if key == defaultLang {
			return nil, fmt.Errorf("%w: default language %s cannot have a fallback", ErrInvalidConfig, defaultLang)
		}
		if _, dup := fallbacks[key]; dup {
			return nil, fmt.Errorf("%w: duplicate fallback for %s", ErrInvalidConfig, key)
		}
		value, err := ParseLanguage(string(raw[rawKey]))
		if err != nil {
			return nil, fmt.Errorf("%w: fallback target %w", ErrInvalidConfig, err)
		}
		fallbacks[key] = value
	}
	if err := checkFallbackCycles(fallbacks); err != nil {
		return nil, err
	}
	return fallbacks, nil
}

func checkFallbackCycles(fallbacks map[Language]Language) error {
	keys := make([]Language, 0, len(fallbacks))
	for key := range fallbacks {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, start := range keys {
		seen := map[Language]bool{start: true}
		current := start
		for {
			next, ok := fallbacks[current]
			if !ok {
				break
			}
			if seen[next] {
				return fmt.Errorf("%w: fallback cycle through %s", ErrInvalidConfig, next)
			}
			seen[next] = true
			current = next
		}
	}
	return nil
}

// Languages returns the loaded catalog languages sorted, as a copy.
func (t *Translator) Languages() []Language {
	return append([]Language(nil), t.languages...)
}

// Check returns the static catalog issues a go test should fail on: missing
// translations, missing CLDR plural/ordinal forms and unused plural/ordinal
// forms, sorted by language, key, kind, form and argument. It returns a copy.
func (t *Translator) Check() []Finding {
	return append([]Finding(nil), t.findings...)
}

func (t *Translator) report(p Problem) {
	if t.onProblem != nil {
		t.onProblem(p)
	}
}

func (t *Translator) nextStep(current Language) (Language, bool) {
	if next, ok := t.fallbacks[current]; ok {
		return next, next != ""
	}
	return parentLanguage(current)
}

func (t *Translator) buildChain(lang Language) []Language {
	var chain []Language
	visited := make(map[Language]bool)
	current := lang
	for current != "" && !visited[current] {
		chain = append(chain, current)
		visited[current] = true
		if current == t.defaultLang {
			break
		}
		next, ok := t.nextStep(current)
		if !ok {
			break
		}
		current = next
	}
	if !visited[t.defaultLang] {
		chain = append(chain, t.defaultLang)
	}
	return chain
}

func (t *Translator) chainFor(lang Language) []Language {
	if chain, ok := t.chains[lang]; ok {
		return chain
	}
	return t.buildChain(lang)
}

// resolveLoaded resolves lang through configured and likely-script edges
// without falling back to the default implicitly.
func (t *Translator) resolveLoaded(lang Language) (Language, bool) {
	if _, ok := t.catalogs[lang]; ok {
		return lang, true
	}
	visited := map[Language]bool{}
	current := lang
	for current != "" && !visited[current] {
		visited[current] = true
		if _, ok := t.catalogs[current]; ok {
			return current, true
		}
		next, ok := t.nextStep(current)
		if !ok {
			break
		}
		current = next
	}
	return "", false
}

// Translate renders key in lang as plain text. It never returns an empty string
// and never panics; missing inputs leave visible markers and are reported to
// Config.OnProblem.
func (t *Translator) Translate(lang Language, key string, args Args) string {
	return joinParts(t.Parts(lang, key, args))
}

// TranslateContext uses the language carried by ctx, or the default language
// when ctx carries none.
func (t *Translator) TranslateContext(ctx context.Context, key string, args Args) string {
	lang, ok := LanguageFromContext(ctx)
	if !ok {
		lang = t.defaultLang
	}
	return t.Translate(lang, key, args)
}
