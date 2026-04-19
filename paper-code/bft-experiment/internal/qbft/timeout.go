package qbft

import "math"

func RoundTimeout(base int64, round Round) int64 {
	if base <= 0 {
		return 0
	}
	if round <= 1 {
		return base
	}

	shift := round - 1
	if shift >= 63 || base > math.MaxInt64>>shift {
		return math.MaxInt64
	}

	return base << shift
}
