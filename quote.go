package translation

import (
	"strconv"
	"unicode/utf8"
)

// quoteBounded quotes user input for an error while keeping long or invalid
// input from making the error larger than the input itself.
func quoteBounded(value string) string {
	const limit = 24
	if len(value) <= limit {
		return strconv.Quote(value)
	}
	prefix := value[:limit]
	for len(prefix) > 0 && !utf8.ValidString(prefix) {
		prefix = prefix[:len(prefix)-1]
	}
	return strconv.Quote(prefix) + "...(" + strconv.Itoa(len(value)) + " bytes)"
}
