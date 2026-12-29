// Package semver orders the versions of the client (Semantic Versioning 2.0.0).
package semver

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

var pattern = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$`)

// Valid accepts a version without build metadata.
func Valid(version string) bool {
	match := pattern.FindStringSubmatch(version)
	if match == nil || len(version) > 64 {
		return false
	}
	return !slices.ContainsFunc(suffix(match), func(part string) bool { return isNumber(part) && len(part) > 1 && part[0] == '0' })
}

// Compare returns -1, 0, or 1. Both versions must be valid.
func Compare(a, b string) int {
	x, y := pattern.FindStringSubmatch(a), pattern.FindStringSubmatch(b)
	for index := 1; index <= 3; index++ {
		if order := compareNumbers(x[index], y[index]); order != 0 {
			return order
		}
	}
	switch {
	case x[4] == "" && y[4] == "":
		return 0
	case x[4] == "": // A version with a suffix comes before the one without.
		return 1
	case y[4] == "":
		return -1
	}
	return slices.CompareFunc(suffix(x), suffix(y), func(p, q string) int {
		switch {
		case isNumber(p) && isNumber(q):
			return compareNumbers(p, q)
		case isNumber(p):
			return -1
		case isNumber(q):
			return 1
		}
		return cmp.Compare(p, q)
	})
}

func suffix(match []string) []string {
	if match[4] == "" {
		return nil
	}
	return strings.Split(match[4], ".")
}

func isNumber(part string) bool { return strings.Trim(part, "0123456789") == "" }

// compareNumbers also works for numbers that fit no integer type. They have no leading zeros.
func compareNumbers(a, b string) int {
	return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b))
}
