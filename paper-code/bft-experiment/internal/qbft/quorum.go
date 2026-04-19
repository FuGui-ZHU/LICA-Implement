package qbft

func MaxFaulty(n int) int {
	if n <= 1 {
		return 0
	}
	return (n - 1) / 3
}

func Quorum(n int) int {
	quorum := n - MaxFaulty(n)
	if quorum < 0 {
		return 0
	}
	return quorum
}
