package qbft

func Proposer(validators []NodeID, height Height, round Round) NodeID {
	if len(validators) == 0 {
		return 0
	}
	mod := uint64(len(validators))
	idx := (uint64(height)%mod + uint64(round)%mod) % mod
	return validators[int(idx)]
}
