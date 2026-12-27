package translation

import (
	"errors"
	"fmt"
	"strconv"
	"unicode"
	"unicode/utf8"
)

const (
	catalogSchema      = "concertalis.translation/v1"
	maxMessageKeyBytes = 128
)

var (
	// ErrInvalidConfig reports an invalid Config or an invalid fallback graph.
	ErrInvalidConfig = errors.New("translation: invalid configuration")
	// ErrInvalidCatalog is the base error for a malformed catalog.
	ErrInvalidCatalog = errors.New("translation: invalid catalog")
	// ErrInvalidUTF8 reports bytes that are not valid UTF-8 in a catalog.
	ErrInvalidUTF8 = fmt.Errorf("%w: invalid UTF-8", ErrInvalidCatalog)
	// ErrDuplicateKey reports a message key written twice in one catalog.
	ErrDuplicateKey = fmt.Errorf("%w: duplicate key", ErrInvalidCatalog)
	// ErrUnknownField reports a field that is not part of the catalog schema.
	ErrUnknownField = fmt.Errorf("%w: unknown field", ErrInvalidCatalog)
	// ErrDuplicateCatalog reports two files for the same language.
	ErrDuplicateCatalog = errors.New("translation: duplicate catalog language")
)

// CatalogError is one catalog failure with its file and position.
//
//nolint:govet // field order follows the documented public contract
type CatalogError struct {
	File   string
	Line   int
	Column int
	Key    string
	Err    error
}

func (e *CatalogError) Error() string {
	if e.Key != "" {
		key := strconv.Quote(e.Key)
		if len(e.Key) > maxMessageKeyBytes {
			key = quoteBounded(e.Key)
		}
		return fmt.Sprintf("%s:%d:%d: key %s: %v", e.File, e.Line, e.Column, key, e.Err)
	}
	return fmt.Sprintf("%s:%d:%d: %v", e.File, e.Line, e.Column, e.Err)
}

func (e *CatalogError) Unwrap() error { return e.Err }

type catalog struct {
	messages map[string]*message
	language Language
}

func catalogErrorAt(file string, data []byte, offset int, key string, err error) *CatalogError {
	line, column := positionAt(data, offset)
	return &CatalogError{File: file, Line: line, Column: column, Key: key, Err: err}
}

func positionAt(data []byte, offset int) (line, column int) {
	line, column = 1, 1
	if offset > len(data) {
		offset = len(data)
	}
	for i := 0; i < offset; {
		r, size := utf8.DecodeRune(data[i:])
		if r == '\n' {
			line++
			column = 1
		} else {
			column++
		}
		i += size
	}
	return line, column
}

func parseCatalog(file string, data []byte) (*catalog, error) {
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && size == 1 {
			return nil, catalogErrorAt(file, data, i, "", fmt.Errorf("%w: byte offset %d", ErrInvalidUTF8, i))
		}
		i += size
	}
	p := &jsonParser{file: file, data: data}
	root, err := p.parseValue(0)
	if err != nil {
		return nil, err
	}
	p.skipWS()
	if p.i != len(data) {
		return nil, catalogErrorAt(file, data, p.i, "", fmt.Errorf("%w: trailing data", ErrInvalidCatalog))
	}
	if root.kind != jsonObject {
		return nil, catalogErrorAt(file, data, root.pos, "", fmt.Errorf("%w: catalog must be a JSON object", ErrInvalidCatalog))
	}
	var schema, languageValue string
	var languagePos int
	var messagesValue *jsonValue
	seen := make(map[string]bool)
	for _, member := range root.obj {
		seen[member.key] = true
		switch member.key {
		case "schema":
			if member.value.kind != jsonString {
				return nil, catalogErrorAt(file, data, member.value.pos, "schema", fmt.Errorf("%w: schema must be a string", ErrInvalidCatalog))
			}
			schema = member.value.str
		case "language":
			if member.value.kind != jsonString {
				return nil, catalogErrorAt(file, data, member.value.pos, "language", fmt.Errorf("%w: language must be a string", ErrInvalidCatalog))
			}
			languageValue = member.value.str
			languagePos = member.value.pos
		case "messages":
			if member.value.kind != jsonObject {
				return nil, catalogErrorAt(file, data, member.value.pos, "messages", fmt.Errorf("%w: messages must be an object", ErrInvalidCatalog))
			}
			messagesValue = member.value
		default:
			return nil, catalogErrorAt(file, data, member.keyPos, member.key, fmt.Errorf("%w: %s", ErrUnknownField, quoteBounded(member.key)))
		}
	}
	for _, required := range []string{"schema", "language", "messages"} {
		if !seen[required] {
			return nil, catalogErrorAt(file, data, root.pos, "", fmt.Errorf("%w: missing field %q", ErrInvalidCatalog, required))
		}
	}
	if schema != catalogSchema {
		return nil, catalogErrorAt(file, data, root.pos, "", fmt.Errorf("%w: schema must be %q", ErrInvalidCatalog, catalogSchema))
	}
	lang, err := ParseLanguage(languageValue)
	if err != nil {
		return nil, catalogErrorAt(file, data, languagePos, "", fmt.Errorf("%w: %w", ErrInvalidCatalog, err))
	}
	cat := &catalog{language: lang, messages: make(map[string]*message, len(messagesValue.obj))}
	for _, member := range messagesValue.obj {
		key := member.key
		if !validMessageKey(key) {
			return nil, catalogErrorAt(file, data, member.keyPos, key, fmt.Errorf("%w: invalid message key", ErrInvalidCatalog))
		}
		if member.value.kind != jsonString {
			return nil, catalogErrorAt(file, data, member.value.pos, key, fmt.Errorf("%w: message must be a string", ErrInvalidCatalog))
		}
		msg, err := parseMessage(member.value.str)
		if err != nil {
			return nil, catalogMessageError(file, data, member.value, key, err)
		}
		cat.messages[key] = msg
	}
	return cat, nil
}

func catalogMessageError(file string, data []byte, value *jsonValue, key string, err error) error {
	if me, ok := errors.AsType[*messageError](err); ok {
		srcOffset := value.pos
		if me.offset >= 0 && me.offset < len(value.strMap) {
			srcOffset = value.strMap[me.offset]
		}
		return catalogErrorAt(file, data, srcOffset, key, me.err)
	}
	return catalogErrorAt(file, data, value.pos, key, err)
}

// validMessageKey accepts any non-empty valid UTF-8 key up to 128 bytes with
// no control characters, covering every key validator accepts for WithMessage
// while keeping keys safe in error messages and logs.
func validMessageKey(key string) bool {
	if key == "" || len(key) > maxMessageKeyBytes || !utf8.ValidString(key) {
		return false
	}
	for _, r := range key {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
