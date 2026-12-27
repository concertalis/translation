package translation

import (
	"fmt"
	"unicode/utf8"
)

type jsonKind uint8

const (
	jsonObject jsonKind = iota
	jsonArray
	jsonString
	jsonNumber
	jsonBool
	jsonNull
)

type jsonValue struct {
	str    string
	strMap []int
	obj    []jsonMember
	arr    []*jsonValue
	pos    int
	kind   jsonKind
}

type jsonMember struct {
	value  *jsonValue
	key    string
	keyPos int
}

type jsonParser struct {
	file string
	data []byte
	i    int
}

const maxJSONDepth = 64

func (p *jsonParser) fail(off int, format string, args ...any) error {
	return catalogErrorAt(p.file, p.data, off, "", fmt.Errorf("%w: %s", ErrInvalidCatalog, fmt.Sprintf(format, args...)))
}

func (p *jsonParser) skipWS() {
	for p.i < len(p.data) {
		switch p.data[p.i] {
		case ' ', '\t', '\n', '\r':
			p.i++
		default:
			return
		}
	}
}

func (p *jsonParser) parseValue(depth int) (*jsonValue, error) {
	if depth > maxJSONDepth {
		return nil, p.fail(p.i, "JSON nesting too deep")
	}
	p.skipWS()
	if p.i >= len(p.data) {
		return nil, p.fail(p.i, "unexpected end of JSON")
	}
	start := p.i
	switch p.data[p.i] {
	case '{':
		return p.parseObject(depth)
	case '[':
		return p.parseArray(depth)
	case '"':
		str, strMap, err := p.parseString()
		if err != nil {
			return nil, err
		}
		return &jsonValue{kind: jsonString, pos: start, str: str, strMap: strMap}, nil
	case 't':
		if err := p.expectLiteral("true"); err != nil {
			return nil, err
		}
		return &jsonValue{kind: jsonBool, pos: start}, nil
	case 'f':
		if err := p.expectLiteral("false"); err != nil {
			return nil, err
		}
		return &jsonValue{kind: jsonBool, pos: start}, nil
	case 'n':
		if err := p.expectLiteral("null"); err != nil {
			return nil, err
		}
		return &jsonValue{kind: jsonNull, pos: start}, nil
	default:
		if p.data[p.i] == '-' || (p.data[p.i] >= '0' && p.data[p.i] <= '9') {
			if err := p.parseNumber(); err != nil {
				return nil, err
			}
			return &jsonValue{kind: jsonNumber, pos: start}, nil
		}
		return nil, p.fail(p.i, "unexpected character %q", p.data[p.i])
	}
}

func (p *jsonParser) expectLiteral(lit string) error {
	if len(p.data)-p.i < len(lit) || string(p.data[p.i:p.i+len(lit)]) != lit {
		return p.fail(p.i, "expected %s", lit)
	}
	p.i += len(lit)
	return nil
}

func (p *jsonParser) parseObject(depth int) (*jsonValue, error) {
	start := p.i
	p.i++ // {
	p.skipWS()
	obj := &jsonValue{kind: jsonObject, pos: start}
	seen := make(map[string]int)
	if p.i < len(p.data) && p.data[p.i] == '}' {
		p.i++
		return obj, nil
	}
	for {
		p.skipWS()
		if p.i >= len(p.data) || p.data[p.i] != '"' {
			return nil, p.fail(p.i, "expected object key")
		}
		keyPos := p.i
		key, _, err := p.parseString()
		if err != nil {
			return nil, err
		}
		if first, dup := seen[key]; dup {
			line, column := positionAt(p.data, keyPos)
			return nil, &CatalogError{File: p.file, Line: line, Column: column, Key: key, Err: fmt.Errorf("%w: first at byte %d", ErrDuplicateKey, first)}
		}
		seen[key] = keyPos
		p.skipWS()
		if p.i >= len(p.data) || p.data[p.i] != ':' {
			return nil, p.fail(p.i, "expected : after object key")
		}
		p.i++
		value, err := p.parseValue(depth + 1)
		if err != nil {
			return nil, err
		}
		obj.obj = append(obj.obj, jsonMember{key: key, keyPos: keyPos, value: value})
		p.skipWS()
		if p.i >= len(p.data) {
			return nil, p.fail(p.i, "unterminated object")
		}
		switch p.data[p.i] {
		case ',':
			p.i++
		case '}':
			p.i++
			return obj, nil
		default:
			return nil, p.fail(p.i, "expected , or }")
		}
	}
}

func (p *jsonParser) parseArray(depth int) (*jsonValue, error) {
	start := p.i
	p.i++ // [
	p.skipWS()
	arr := &jsonValue{kind: jsonArray, pos: start}
	if p.i < len(p.data) && p.data[p.i] == ']' {
		p.i++
		return arr, nil
	}
	for {
		value, err := p.parseValue(depth + 1)
		if err != nil {
			return nil, err
		}
		arr.arr = append(arr.arr, value)
		p.skipWS()
		if p.i >= len(p.data) {
			return nil, p.fail(p.i, "unterminated array")
		}
		switch p.data[p.i] {
		case ',':
			p.i++
		case ']':
			p.i++
			return arr, nil
		default:
			return nil, p.fail(p.i, "expected , or ]")
		}
	}
}

func (p *jsonParser) parseString() (string, []int, error) {
	start := p.i
	if p.i >= len(p.data) || p.data[p.i] != '"' {
		return "", nil, p.fail(p.i, "expected string")
	}
	p.i++
	var out []byte
	var srcMap []int
	for p.i < len(p.data) {
		c := p.data[p.i]
		if c == '"' {
			p.i++
			srcMap = append(srcMap, p.i-1)
			return string(out), srcMap, nil
		}
		if c < 0x20 {
			return "", nil, p.fail(p.i, "control character in string")
		}
		if c != '\\' {
			r, size := utf8.DecodeRune(p.data[p.i:])
			if r == utf8.RuneError && size == 1 {
				return "", nil, p.fail(p.i, "invalid UTF-8")
			}
			for k := range size {
				out = append(out, p.data[p.i+k])
				srcMap = append(srcMap, p.i)
			}
			p.i += size
			continue
		}
		escStart := p.i
		p.i++
		if p.i >= len(p.data) {
			return "", nil, p.fail(escStart, "unterminated escape")
		}
		esc := p.data[p.i]
		p.i++
		var r rune
		switch esc {
		case '"', '\\', '/':
			r = rune(esc)
		case 'b':
			r = '\b'
		case 'f':
			r = '\f'
		case 'n':
			r = '\n'
		case 'r':
			r = '\r'
		case 't':
			r = '\t'
		case 'u':
			u, err := p.parseHex4()
			if err != nil {
				return "", nil, err
			}
			switch {
			case u >= 0xD800 && u <= 0xDBFF:
				if p.i+6 > len(p.data) || p.data[p.i] != '\\' || p.data[p.i+1] != 'u' {
					return "", nil, p.fail(escStart, "missing low surrogate")
				}
				p.i += 2
				low, err := p.parseHex4()
				if err != nil {
					return "", nil, err
				}
				if low < 0xDC00 || low > 0xDFFF {
					return "", nil, p.fail(escStart, "invalid low surrogate")
				}
				r = 0x10000 + ((u - 0xD800) << 10) + (low - 0xDC00)
			case u >= 0xDC00 && u <= 0xDFFF:
				return "", nil, p.fail(escStart, "unexpected low surrogate")
			default:
				r = u
			}
		default:
			return "", nil, p.fail(escStart, "invalid escape \\%c", esc)
		}
		var buf [utf8.UTFMax]byte
		n := utf8.EncodeRune(buf[:], r)
		for k := range n {
			out = append(out, buf[k])
			srcMap = append(srcMap, escStart)
		}
	}
	return "", nil, p.fail(start, "unterminated string")
}

func (p *jsonParser) parseHex4() (rune, error) {
	if p.i+4 > len(p.data) {
		return 0, p.fail(p.i, "short unicode escape")
	}
	var value rune
	for k := range 4 {
		c := p.data[p.i+k]
		value <<= 4
		switch {
		case c >= '0' && c <= '9':
			value |= rune(c - '0')
		case c >= 'a' && c <= 'f':
			value |= rune(c-'a') + 10
		case c >= 'A' && c <= 'F':
			value |= rune(c-'A') + 10
		default:
			return 0, p.fail(p.i+k, "invalid hex digit")
		}
	}
	p.i += 4
	return value, nil
}

func (p *jsonParser) parseNumber() error {
	if p.data[p.i] == '-' {
		p.i++
		if p.i >= len(p.data) {
			return p.fail(p.i, "invalid number")
		}
	}
	switch {
	case p.data[p.i] == '0':
		p.i++
	case p.data[p.i] >= '1' && p.data[p.i] <= '9':
		for p.i < len(p.data) && p.data[p.i] >= '0' && p.data[p.i] <= '9' {
			p.i++
		}
	default:
		return p.fail(p.i, "invalid number")
	}
	if p.i < len(p.data) && p.data[p.i] == '.' {
		p.i++
		start := p.i
		for p.i < len(p.data) && p.data[p.i] >= '0' && p.data[p.i] <= '9' {
			p.i++
		}
		if p.i == start {
			return p.fail(p.i, "invalid fraction")
		}
	}
	if p.i < len(p.data) && (p.data[p.i] == 'e' || p.data[p.i] == 'E') {
		p.i++
		if p.i < len(p.data) && (p.data[p.i] == '+' || p.data[p.i] == '-') {
			p.i++
		}
		start := p.i
		for p.i < len(p.data) && p.data[p.i] >= '0' && p.data[p.i] <= '9' {
			p.i++
		}
		if p.i == start {
			return p.fail(p.i, "invalid exponent")
		}
	}
	return nil
}
