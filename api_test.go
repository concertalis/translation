package translation

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func receiverName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return receiverName(e.X)
	case *ast.Ident:
		return e.Name
	default:
		return ""
	}
}

func TestPublicAPIMatchesADR(t *testing.T) {
	wantTypes := []string{
		"Arg", "Args", "CatalogError", "Config", "Finding", "FindingKind",
		"Language", "Part", "Problem", "ProblemKind", "Translator",
	}
	wantConsts := []string{
		"CLDRVersion", "MaxAcceptLanguageBytes", "MaxAcceptLanguageRanges",
		"MaxDecimalBytes", "MaxLanguageBytes", "TestLanguage",
		"ProblemMissingKey", "ProblemMissingArg", "ProblemWrongType",
		"ProblemUnsupportedLanguage", "ProblemEmptyOutput",
		"MissingTranslation", "MissingPluralForm", "UnusedPluralForm",
	}
	wantVars := []string{
		"ErrInvalidLanguage", "ErrInvalidConfig", "ErrInvalidCatalog",
		"ErrInvalidUTF8", "ErrDuplicateKey", "ErrUnknownField",
		"ErrDuplicateCatalog", "ErrInvalidArgument", "ErrInvalidMessage",
	}
	wantFuncs := []string{
		"ParseLanguage", "WithLanguage", "LanguageFromContext",
		"Text", "Int", "Decimal", "Load",
	}
	wantMethods := []string{
		"Language.String",
		"CatalogError.Error", "CatalogError.Unwrap",
		"Translator.Translate", "Translator.TranslateContext",
		"Translator.Lookup", "Translator.Parts", "Translator.Negotiate",
		"Translator.Languages", "Translator.Check",
	}
	wantFields := map[string][]string{
		"Problem":      {"Kind", "Language", "Key", "Arg", "Detail"},
		"Config":       {"Default", "Fallbacks", "OnProblem"},
		"Part":         {"Text", "Arg"},
		"Finding":      {"Language", "Key", "Kind", "Form", "Arg"},
		"CatalogError": {"File", "Line", "Column", "Key", "Err"},
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	gotTypes := map[string]bool{}
	gotConsts := map[string]bool{}
	gotVars := map[string]bool{}
	gotFuncs := map[string]bool{}
	gotMethods := map[string]bool{}
	gotFields := map[string]map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, parseErr := parser.ParseFile(fset, filepath.Join(".", entry.Name()), nil, 0)
		if parseErr != nil {
			t.Fatalf("%s: %v", entry.Name(), parseErr)
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() {
					continue
				}
				if d.Recv == nil {
					gotFuncs[d.Name.Name] = true
					continue
				}
				if len(d.Recv.List) == 0 {
					continue
				}
				recv := receiverName(d.Recv.List[0].Type)
				if recv == "" || recv[0] < 'A' || recv[0] > 'Z' {
					continue
				}
				gotMethods[recv+"."+d.Name.Name] = true
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if !s.Name.IsExported() {
							continue
						}
						gotTypes[s.Name.Name] = true
						if st, ok := s.Type.(*ast.StructType); ok {
							fields := map[string]bool{}
							for _, field := range st.Fields.List {
								for _, name := range field.Names {
									if name.IsExported() {
										fields[name.Name] = true
									}
								}
							}
							gotFields[s.Name.Name] = fields
						}
					case *ast.ValueSpec:
						for _, name := range s.Names {
							if !name.IsExported() {
								continue
							}
							if d.Tok == token.CONST {
								gotConsts[name.Name] = true
							} else {
								gotVars[name.Name] = true
							}
						}
					}
				}
			}
		}
	}

	compare := func(label string, got map[string]bool, want []string) {
		for _, name := range want {
			if !got[name] {
				t.Errorf("missing exported %s %s", label, name)
			}
			delete(got, name)
		}
		for name := range got {
			t.Errorf("unexpected exported %s %s", label, name)
		}
	}
	compare("type", gotTypes, wantTypes)
	compare("const", gotConsts, wantConsts)
	compare("var", gotVars, wantVars)
	compare("func", gotFuncs, wantFuncs)
	compare("method", gotMethods, wantMethods)
	for typ, fields := range gotFields {
		expected, ok := wantFields[typ]
		if !ok {
			for field := range fields {
				t.Errorf("unexpected exported field %s.%s", typ, field)
			}
			continue
		}
		for _, field := range expected {
			if !fields[field] {
				t.Errorf("missing exported field %s.%s", typ, field)
			}
			delete(fields, field)
		}
		for field := range fields {
			t.Errorf("unexpected exported field %s.%s", typ, field)
		}
	}
	for typ := range wantFields {
		if _, ok := gotFields[typ]; !ok {
			t.Errorf("missing struct type %s", typ)
		}
	}

	adr, err := os.ReadFile(filepath.Join("docs", "adr", "0001-public-contract.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(adr)
	start := strings.Index(text, "## Public API")
	end := strings.Index(text, "## Complete example")
	if start < 0 || end < 0 || end <= start {
		t.Fatal("ADR has no Public API section")
	}
	apiSection := text[start:end]
	allNames := append(append(append(append([]string{}, wantTypes...), wantConsts...), wantVars...), wantFuncs...)
	for _, method := range wantMethods {
		allNames = append(allNames, strings.TrimPrefix(method, strings.Split(method, ".")[0]+"."))
	}
	for _, fields := range wantFields {
		allNames = append(allNames, fields...)
	}
	sort.Strings(allNames)
	for _, name := range allNames {
		pattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
		if !pattern.MatchString(apiSection) {
			t.Errorf("ADR Public API section omits %q", name)
		}
	}
}
