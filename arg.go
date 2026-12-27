package translation

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// ErrInvalidArgument reports a malformed numeric argument.
var ErrInvalidArgument = errors.New("translation: invalid argument")

// MaxDecimalBytes is the longest decimal literal Decimal accepts.
const MaxDecimalBytes = 64

type argKind uint8

const (
	argText argKind = iota
	argNumber
)

// Arg is a named message argument: plain text or a decimal number.
type Arg struct {
	display string
	num     decimal
	kind    argKind
}

// Args maps argument names to values.
type Args map[string]Arg

// Text returns a plain text argument. The text is substituted once and never
// reparsed as message syntax or HTML.
func Text(value string) Arg {
	return Arg{kind: argText, display: value}
}

// Int returns an integer argument for plural selection and display.
func Int(value int64) Arg {
	text := strconv.FormatInt(value, 10)
	num, _ := parseDecimal(text)
	return Arg{kind: argNumber, display: text, num: num}
}

// Decimal parses a plain decimal literal: an optional leading '-', digits, and
// an optional fraction with at least one digit. No exponent, spaces,
// underscores or leading integer zeros (except a single 0) are accepted.
// Visible fraction digits are preserved for plural selection and '#'. Input
// over MaxDecimalBytes is refused, and errors abbreviate long input.
func Decimal(value string) (Arg, error) {
	if value == "" {
		return Arg{}, invalidDecimal(value, "empty input")
	}
	if len(value) > MaxDecimalBytes {
		return Arg{}, fmt.Errorf("%w: decimal input is %d bytes, maximum is %d", ErrInvalidArgument, len(value), MaxDecimalBytes)
	}
	num, err := parseDecimal(value)
	if err != nil {
		return Arg{}, err
	}
	return Arg{kind: argNumber, display: value, num: num}, nil
}

func invalidDecimal(raw, reason string) error {
	return fmt.Errorf("%w: decimal %s: %s", ErrInvalidArgument, quoteBounded(raw), reason)
}

type decimal struct {
	intPart  big.Int
	fracAll  big.Int
	fracSign big.Int
	nScaled  big.Int
	v        int
	w        int
	e        int
	neg      bool
	zero     bool
}

func parseDecimal(text string) (decimal, error) {
	raw := text
	var d decimal
	s := text
	if strings.HasPrefix(s, "-") {
		d.neg = true
		s = s[1:]
	}
	if s == "" {
		return decimal{}, invalidDecimal(raw, "missing digits")
	}
	if strings.Contains(s, ".") {
		intPart, fracPart, ok := strings.Cut(s, ".")
		if !ok || intPart == "" || fracPart == "" || strings.Contains(fracPart, ".") {
			return decimal{}, invalidDecimal(raw, "malformed fraction")
		}
		if !allDigits(intPart) || !allDigits(fracPart) {
			return decimal{}, invalidDecimal(raw, "digits only")
		}
		if len(intPart) > 1 && intPart[0] == '0' {
			return decimal{}, invalidDecimal(raw, "leading zero in integer part")
		}
		d.v = len(fracPart)
		trimmed := strings.TrimRight(fracPart, "0")
		d.w = len(trimmed)
		d.fracAll.SetString(fracPart, 10)
		if trimmed == "" {
			d.fracSign.SetInt64(0)
		} else {
			d.fracSign.SetString(trimmed, 10)
		}
		d.intPart.SetString(intPart, 10)
		scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d.v)), nil)
		d.nScaled.Mul(&d.intPart, scale)
		d.nScaled.Add(&d.nScaled, &d.fracAll)
	} else {
		if !allDigits(s) {
			return decimal{}, invalidDecimal(raw, "digits only")
		}
		if len(s) > 1 && s[0] == '0' {
			return decimal{}, invalidDecimal(raw, "leading zero in integer part")
		}
		d.intPart.SetString(s, 10)
		d.nScaled.Set(&d.intPart)
	}
	d.zero = d.nScaled.Sign() == 0
	d.e = 0
	return d, nil
}

func (a Arg) isNumber() bool { return a.kind == argNumber }

func (d decimal) equalsDigits(digits string) bool {
	if d.neg && !d.zero {
		return false
	}
	want, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		return false
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d.v)), nil)
	want.Mul(want, scale)
	return d.nScaled.Cmp(want) == 0
}
