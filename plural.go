package translation

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// pluralCondition is one `operand [% mod] (=|!=) ranges` condition.
type pluralCondition struct {
	ranges  [][2]int64
	mod     int64
	operand byte
	hasMod  bool
	negate  bool
}

type pluralExpr struct {
	or [][]pluralCondition
}

type compiledRule struct {
	category string
	expr     pluralExpr
}

var (
	compiledCardinal map[string][]compiledRule
	compiledOrdinal  map[string][]compiledRule
)

func init() {
	var err error
	compiledCardinal, err = compilePluralTable(cldrCardinal)
	if err != nil {
		panic("translation: generated cardinal plural table: " + err.Error())
	}
	compiledOrdinal, err = compilePluralTable(cldrOrdinal)
	if err != nil {
		panic("translation: generated ordinal plural table: " + err.Error())
	}
}

func compilePluralTable(src map[string][]pluralRule) (map[string][]compiledRule, error) {
	out := make(map[string][]compiledRule, len(src))
	for lang, rules := range src {
		compiled := make([]compiledRule, 0, len(rules))
		for _, rule := range rules {
			expr, err := parsePluralExpr(rule.Expr)
			if err != nil {
				return nil, fmt.Errorf("%s/%s: %w", lang, rule.Category, err)
			}
			compiled = append(compiled, compiledRule{category: rule.Category, expr: expr})
		}
		out[lang] = compiled
	}
	return out, nil
}

func parsePluralExpr(text string) (pluralExpr, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return pluralExpr{or: [][]pluralCondition{{}}}, nil
	}
	fields := strings.Fields(text)
	var expr pluralExpr
	var current []pluralCondition
	i := 0
	for i < len(fields) {
		var cond pluralCondition
		tok := fields[i]
		if len(tok) != 1 || !strings.ContainsRune("niftvwe", rune(tok[0])) {
			return pluralExpr{}, fmt.Errorf("expected operand, got %q", tok)
		}
		cond.operand = tok[0]
		i++
		if i < len(fields) && fields[i] == "%" {
			i++
			if i >= len(fields) {
				return pluralExpr{}, errors.New("missing modulus")
			}
			mod, err := strconv.ParseInt(fields[i], 10, 64)
			if err != nil || mod <= 0 {
				return pluralExpr{}, fmt.Errorf("invalid modulus %q", fields[i])
			}
			cond.hasMod = true
			cond.mod = mod
			i++
		}
		if i >= len(fields) {
			return pluralExpr{}, errors.New("missing relation")
		}
		switch fields[i] {
		case "=":
			cond.negate = false
		case "!=":
			cond.negate = true
		default:
			return pluralExpr{}, fmt.Errorf("invalid relation %q", fields[i])
		}
		i++
		if i >= len(fields) {
			return pluralExpr{}, errors.New("missing range")
		}
		for item := range strings.SplitSeq(fields[i], ",") {
			lowText, highText, isRange := strings.Cut(item, "..")
			low, err := strconv.ParseInt(lowText, 10, 64)
			if err != nil || low < 0 {
				return pluralExpr{}, fmt.Errorf("invalid range %q", item)
			}
			high := low
			if isRange {
				high, err = strconv.ParseInt(highText, 10, 64)
				if err != nil || high < low {
					return pluralExpr{}, fmt.Errorf("invalid range %q", item)
				}
			}
			cond.ranges = append(cond.ranges, [2]int64{low, high})
		}
		i++
		current = append(current, cond)
		if i < len(fields) {
			switch fields[i] {
			case "and":
				i++
			case "or":
				i++
				expr.or = append(expr.or, current)
				current = nil
			default:
				return pluralExpr{}, fmt.Errorf("unexpected token %q", fields[i])
			}
		}
	}
	if len(current) > 0 {
		expr.or = append(expr.or, current)
	}
	return expr, nil
}

func (e pluralExpr) matches(d decimal) bool {
	for _, group := range e.or {
		ok := true
		for _, cond := range group {
			if !cond.matches(d) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func inIntRanges(v *big.Int, ranges [][2]int64) bool {
	for _, r := range ranges {
		if v.Cmp(big.NewInt(r[0])) >= 0 && v.Cmp(big.NewInt(r[1])) <= 0 {
			return true
		}
	}
	return false
}

func (c pluralCondition) matches(d decimal) bool {
	if c.operand == 'n' {
		// CLDR's n ranges contain integer values; a visible non-zero fraction
		// keeps 3.5 out of 3..10, and negation then inverts that answer.
		scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d.v)), nil)
		inRange := false
		if d.fracSign.Sign() == 0 {
			value := new(big.Int).Set(&d.nScaled)
			if c.hasMod {
				mod := new(big.Int).Mul(big.NewInt(c.mod), scale)
				value.Mod(value, mod)
			}
			for _, r := range c.ranges {
				low := new(big.Int).Mul(big.NewInt(r[0]), scale)
				high := new(big.Int).Mul(big.NewInt(r[1]), scale)
				if value.Cmp(low) >= 0 && value.Cmp(high) <= 0 {
					inRange = true
					break
				}
			}
		}
		if c.negate {
			return !inRange
		}
		return inRange
	}
	var value *big.Int
	switch c.operand {
	case 'i':
		value = new(big.Int).Set(&d.intPart)
	case 'f':
		value = new(big.Int).Set(&d.fracAll)
	case 't':
		value = new(big.Int).Set(&d.fracSign)
	default:
		var small int64
		switch c.operand {
		case 'v':
			small = int64(d.v)
		case 'w':
			small = int64(d.w)
		case 'e':
			small = int64(d.e)
		}
		if c.hasMod {
			small %= c.mod
		}
		value = big.NewInt(small)
	}
	if c.hasMod {
		value.Mod(value, big.NewInt(c.mod))
	}
	inRange := inIntRanges(value, c.ranges)
	if c.negate {
		return !inRange
	}
	return inRange
}

func pluralRulesFor(lang Language, ordinal bool) []compiledRule {
	table := compiledCardinal
	if ordinal {
		table = compiledOrdinal
	}
	for current := lang; current != ""; {
		if rules, ok := table[string(current)]; ok {
			return rules
		}
		parent, ok := cldrRuleParent(current)
		if !ok {
			break
		}
		current = parent
	}
	return nil
}

// cldrRuleParent walks toward the base language for CLDR rule data lookup.
// Catalog fallback keeps scripts, but CLDR stores rules for Chinese and Serbian
// under zh and sr, so rule selection uses the found catalog's language.
func cldrRuleParent(lang Language) (Language, bool) {
	s := string(lang)
	for {
		i := strings.LastIndexByte(s, '-')
		if i <= 0 {
			return "", false
		}
		s = s[:i]
		if parent, err := ParseLanguage(s); err == nil {
			return parent, true
		}
	}
}

func pluralCategories(lang Language, ordinal bool) []string {
	rules := pluralRulesFor(lang, ordinal)
	if len(rules) == 0 {
		return []string{"other"}
	}
	out := make([]string, 0, len(rules))
	for _, rule := range rules {
		out = append(out, rule.category)
	}
	return out
}

func matchPlural(lang Language, ordinal bool, d decimal) string {
	rules := pluralRulesFor(lang, ordinal)
	for _, rule := range rules {
		if rule.expr.matches(d) {
			return rule.category
		}
	}
	return "other"
}
