package sim

import (
	"sort"

	"qbftsim/internal/qbft"
)

func averageLatencyMs(samples []int64) float64 {
	if len(samples) == 0 {
		return 0
	}

	var total int64
	for _, sample := range samples {
		total += sample
	}
	return float64(total) / float64(len(samples))
}

func p95LatencyMs(samples []int64) float64 {
	if len(samples) == 0 {
		return 0
	}

	ordered := append([]int64(nil), samples...)
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i] < ordered[j]
	})

	idx := (95*len(ordered) - 1) / 100
	if idx < 0 {
		idx = 0
	}
	if idx >= len(ordered) {
		idx = len(ordered) - 1
	}
	return float64(ordered[idx])
}

func throughputDecisionsPerSec(decisions int, durationMs int64) float64 {
	if decisions <= 0 || durationMs <= 0 {
		return 0
	}
	return float64(decisions) / (float64(durationMs) / 1000.0)
}

func collectHeightDecisions(nodes map[qbft.NodeID]*qbft.HonestNode, honest []qbft.NodeID, height qbft.Height) heightDecisions {
	var decidedValue qbft.Value
	var decidedRound qbft.Round
	seenDecision := false

	for _, id := range honest {
		node := nodes[id]
		if node == nil {
			continue
		}
		certificate, ok := node.LastDecision()
		if !ok || certificate == nil {
			return heightDecisions{}
		}
		if certificate.Proposal.Height != height {
			return heightDecisions{}
		}
		if !seenDecision {
			decidedValue = certificate.Proposal.Value
			decidedRound = certificate.Proposal.Round
			seenDecision = true
			continue
		}
		if certificate.Proposal.Value != decidedValue || certificate.Proposal.Round != decidedRound {
			return heightDecisions{SafetyViolation: true}
		}
	}

	return heightDecisions{AllDecided: seenDecision}
}
