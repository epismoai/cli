package cli

import (
	"strings"
	"unicode"
)

// snakeCase normalizes camelCase or hyphenated machine identifiers (such as API
// error codes) to snake_case so callers can uppercase them into SCREAMING_SNAKE.
func snakeCase(value string) string {
	runes := []rune(value)
	var result strings.Builder
	lastWasUnderscore := false
	for index, current := range runes {
		if current == '-' || unicode.IsSpace(current) {
			if result.Len() > 0 && !lastWasUnderscore {
				result.WriteRune('_')
				lastWasUnderscore = true
			}
			continue
		}
		if unicode.IsUpper(current) {
			previousIsLowerOrDigit := index > 0 && (unicode.IsLower(runes[index-1]) || unicode.IsDigit(runes[index-1]))
			nextIsLower := index+1 < len(runes) && unicode.IsLower(runes[index+1])
			previousIsUpper := index > 0 && unicode.IsUpper(runes[index-1])
			if result.Len() > 0 && (previousIsLowerOrDigit || previousIsUpper && nextIsLower) {
				result.WriteRune('_')
			}
			result.WriteRune(unicode.ToLower(current))
			lastWasUnderscore = false
			continue
		}
		result.WriteRune(current)
		lastWasUnderscore = current == '_'
	}
	return result.String()
}
