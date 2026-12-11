//go:build !unix

package api

import "math"

// diskFree is unknown here; the server runs on Linux.
func diskFree(string) (int64, error) { return math.MaxInt64 / 2, nil }
