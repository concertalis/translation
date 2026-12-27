package translation

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ErrInvalidMessage reports broken message syntax or an invalid selector.
var ErrInvalidMessage = errors.New("translation: invalid message")

type messageError struct {
	err    error
	offset int
}

func (e *messageError) Error() string { return e.err.Error() }
func (e *messageError) Unwrap() error { return e.err }

type partKind uint8

const (
	partText partKind = iota
	partArg
	partPlural
	partSelect
)

type pieceKind uint8

const (
	pieceText pieceKind = iota
	pieceArg
	pieceHash
)

type message struct {
	parts []msgPart
}

type msgPart struct {
	text     string
	arg      string
	branches []branch
	offset   int
	kind     partKind
	ordinal  bool
}

type branch struct {
	selector string
	pieces   []branchPiece
	offset   int
	exact    bool
}

type branchPiece struct {
	text string
	arg  string
	kind pieceKind
}

type msgParser struct {
	src string
	pos int
}

func parseMessage(src string) (*message, error) {
	p := &msgParser{src: src}
	var parts []msgPart
	var lit strings.Builder
	hasContent := false
	flush := func() {
		if lit.Len() > 0 {
			parts = append(parts, msgPart{kind: partText, text: lit.String()})
			lit.Reset()
		}
	}
	for p.pos < len(src) {
		c := src[p.pos]
		switch c {
		case '\\':
			start := p.pos
			p.pos++
			if p.pos >= len(src) {
				return nil, p.errAt(start, "dangling backslash")
			}
			esc := src[p.pos]
			p.pos++
			switch esc {
			case '{', '}', '\\':
				lit.WriteByte(esc)
				hasContent = true
			default:
				return nil, p.errAt(start, "unknown escape \\%c", esc)
			}
		case '{':
			flush()
			part, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			parts = append(parts, part)
			hasContent = true
		case '}':
			return nil, p.errAt(p.pos, "unexpected }")
		default:
			r, size := utf8.DecodeRuneInString(src[p.pos:])
			lit.WriteString(src[p.pos : p.pos+size])
			if r != ' ' && r != '\t' && r != '\n' && r != '\r' {
				hasContent = true
			}
			p.pos += size
		}
	}
	flush()
	if !hasContent {
		return nil, p.errAt(0, "message is empty")
	}
	return &message{parts: parts}, nil
}

func (p *msgParser) errAt(offset int, format string, args ...any) error {
	return &messageError{offset: offset, err: fmt.Errorf("%w: %s", ErrInvalidMessage, fmt.Sprintf(format, args...))}
}

func (p *msgParser) skipWS() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *msgParser) readIdent() (string, int) {
	start := p.pos
	if p.pos >= len(p.src) {
		return "", start
	}
	c := p.src[p.pos]
	if !asciiLetter(c) && c != '_' {
		return "", start
	}
	p.pos++
	for p.pos < len(p.src) {
		c = p.src[p.pos]
		if asciiAlnum(c) || c == '_' {
			p.pos++
			continue
		}
		break
	}
	return p.src[start:p.pos], start
}

func (p *msgParser) readWord() (string, int) {
	start := p.pos
	if p.pos >= len(p.src) {
		return "", start
	}
	c := p.src[p.pos]
	if c < 'a' || c > 'z' {
		return "", start
	}
	p.pos++
	for p.pos < len(p.src) {
		c = p.src[p.pos]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			p.pos++
			continue
		}
		break
	}
	return p.src[start:p.pos], start
}

func (p *msgParser) parseExpression() (msgPart, error) {
	start := p.pos
	p.pos++ // {
	p.skipWS()
	name, nameStart := p.readIdent()
	if name == "" {
		return msgPart{}, p.errAt(nameStart, "expected argument name")
	}
	p.skipWS()
	if p.pos < len(p.src) && p.src[p.pos] == '}' {
		p.pos++
		return msgPart{kind: partArg, arg: name, offset: start}, nil
	}
	if p.pos >= len(p.src) || p.src[p.pos] != ',' {
		return msgPart{}, p.errAt(p.pos, "expected , or }")
	}
	p.pos++
	p.skipWS()
	selectorStart := p.pos
	keyword, _ := p.readWord()
	var kind partKind
	var ordinal bool
	switch keyword {
	case "plural":
		kind = partPlural
	case "ordinal":
		kind = partPlural
		ordinal = true
	case "select":
		kind = partSelect
	default:
		return msgPart{}, p.errAt(selectorStart, "unknown selector %s", quoteBounded(keyword))
	}
	p.skipWS()
	if p.pos >= len(p.src) || p.src[p.pos] != ',' {
		return msgPart{}, p.errAt(p.pos, "expected , after %s", keyword)
	}
	p.pos++
	p.skipWS()
	var branches []branch
	seen := make(map[string]bool)
	for {
		branchStart := p.pos
		var selector string
		exact := false
		if kind == partPlural && p.pos < len(p.src) && p.src[p.pos] == '=' {
			p.pos++
			digitsStart := p.pos
			for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
				p.pos++
			}
			digits := p.src[digitsStart:p.pos]
			if digits == "" {
				return msgPart{}, p.errAt(digitsStart, "expected exact value after =")
			}
			if len(digits) > 1 && digits[0] == '0' {
				return msgPart{}, p.errAt(digitsStart, "exact value has a leading zero")
			}
			selector = "=" + digits
			exact = true
		} else {
			word, wordStart := p.readWord()
			if word == "" {
				return msgPart{}, p.errAt(wordStart, "expected branch selector")
			}
			if kind == partPlural && !isPluralCategory(word) {
				return msgPart{}, p.errAt(wordStart, "unknown plural category %s", quoteBounded(word))
			}
			selector = word
		}
		if seen[selector] {
			return msgPart{}, p.errAt(branchStart, "duplicate branch %s", quoteBounded(selector))
		}
		seen[selector] = true
		p.skipWS()
		if p.pos >= len(p.src) || p.src[p.pos] != '{' {
			return msgPart{}, p.errAt(p.pos, "expected { to open branch %s", quoteBounded(selector))
		}
		p.pos++
		pieces, err := p.parseBranchPieces(kind != partSelect, branchStart)
		if err != nil {
			return msgPart{}, err
		}
		branches = append(branches, branch{selector: selector, exact: exact, pieces: pieces, offset: branchStart})
		p.skipWS()
		if p.pos >= len(p.src) {
			return msgPart{}, p.errAt(p.pos, "unterminated %s expression", keyword)
		}
		if p.src[p.pos] == '}' {
			p.pos++
			break
		}
	}
	if len(branches) == 0 {
		return msgPart{}, p.errAt(start, "selector has no branches")
	}
	if !seen["other"] {
		return msgPart{}, p.errAt(start, "%s needs an other branch", keyword)
	}
	return msgPart{kind: kind, arg: name, ordinal: ordinal, branches: branches, offset: start}, nil
}

func (p *msgParser) parseBranchPieces(allowHash bool, branchStart int) ([]branchPiece, error) {
	var pieces []branchPiece
	var lit strings.Builder
	hasContent := false
	flush := func() {
		if lit.Len() > 0 {
			pieces = append(pieces, branchPiece{kind: pieceText, text: lit.String()})
			lit.Reset()
		}
	}
	for {
		if p.pos >= len(p.src) {
			return nil, p.errAt(branchStart, "unterminated branch")
		}
		c := p.src[p.pos]
		switch c {
		case '\\':
			start := p.pos
			p.pos++
			if p.pos >= len(p.src) {
				return nil, p.errAt(start, "dangling backslash")
			}
			esc := p.src[p.pos]
			p.pos++
			switch esc {
			case '{', '}', '\\':
				lit.WriteByte(esc)
				hasContent = true
			default:
				return nil, p.errAt(start, "unknown escape \\%c", esc)
			}
		case '{':
			flush()
			start := p.pos
			p.pos++
			p.skipWS()
			name, nameStart := p.readIdent()
			if name == "" {
				return nil, p.errAt(nameStart, "expected argument name")
			}
			p.skipWS()
			if p.pos < len(p.src) && p.src[p.pos] == ',' {
				return nil, p.errAt(start, "nested selectors are not supported")
			}
			if p.pos >= len(p.src) || p.src[p.pos] != '}' {
				return nil, p.errAt(p.pos, "expected } after argument name")
			}
			p.pos++
			pieces = append(pieces, branchPiece{kind: pieceArg, arg: name})
			hasContent = true
		case '}':
			p.pos++
			flush()
			if !hasContent {
				return nil, p.errAt(branchStart, "branch is empty")
			}
			return pieces, nil
		case '#':
			if allowHash {
				flush()
				pieces = append(pieces, branchPiece{kind: pieceHash})
				hasContent = true
				p.pos++
			} else {
				lit.WriteByte('#')
				hasContent = true
				p.pos++
			}
		default:
			r, size := utf8.DecodeRuneInString(p.src[p.pos:])
			lit.WriteString(p.src[p.pos : p.pos+size])
			if r != ' ' && r != '\t' && r != '\n' && r != '\r' {
				hasContent = true
			}
			p.pos += size
		}
	}
}

func isPluralCategory(s string) bool {
	switch s {
	case "zero", "one", "two", "few", "many", "other":
		return true
	}
	return false
}
