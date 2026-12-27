// Package nickname holds the rules for display names.
package nickname

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

const maxLength = 32

// Valid reports whether a name has 1 to 32 characters and no whitespace, @, or slashes.
func Valid(name string) bool {
	length := utf8.RuneCountInString(name)
	return length >= 1 && length <= maxLength && utf8.ValidString(name) &&
		!strings.ContainsAny(name, `@/\`) &&
		!strings.ContainsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\ufeff' })
}

// Key returns the form used for comparison, in which "Flo" and "flo" are equal.
func Key(name string) string {
	return norm.NFC.String(cases.Fold().String(norm.NFC.String(name)))
}
