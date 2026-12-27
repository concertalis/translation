package translation

import "context"

type languageContextKey struct{}

// WithLanguage returns a copy of ctx carrying lang.
func WithLanguage(ctx context.Context, lang Language) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, languageContextKey{}, lang)
}

// LanguageFromContext returns the language stored by WithLanguage.
func LanguageFromContext(ctx context.Context) (Language, bool) {
	if ctx == nil {
		return "", false
	}
	lang, ok := ctx.Value(languageContextKey{}).(Language)
	if !ok || lang == "" {
		return "", false
	}
	return lang, true
}
