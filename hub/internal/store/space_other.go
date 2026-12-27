//go:build !unix

package store

import "math"

// The hub runs on Linux. Elsewhere, a full disk is only noticed when writing fails.
func freeSpace(string) (int64, error) { return math.MaxInt64, nil }
