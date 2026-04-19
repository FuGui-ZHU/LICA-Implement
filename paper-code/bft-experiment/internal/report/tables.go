package report

import (
	"sort"

	"qbftsim/internal/sim"
)

var (
	RawTrialCSVColumns = []string{
		"n",
		"f",
		"b",
		"attack_profile",
		"network_profile",
		"seed",
		"heights_target",
		"heights_decided",
		"duration_ms",
		"success",
		"throughput_decisions_per_sec",
		"avg_latency_ms",
		"p95_latency_ms",
		"round_changes",
		"safety_violation",
		"liveness_failure",
	}
	SummaryCSVColumns = []string{
		"n",
		"f",
		"b",
		"attack_profile",
		"network_profile",
		"trials",
		"success_rate",
		"success_rate_variance",
		"success_rate_stddev",
		"mean_throughput",
		"throughput_variance",
		"throughput_stddev",
		"mean_latency_ms",
		"latency_variance_ms",
		"latency_stddev_ms",
		"p95_latency_ms",
		"mean_round_changes",
		"safety_violations",
		"liveness_failures",
	}
	RobustnessPlotReadyCSVColumns = []string{
		"n",
		"f",
		"b",
		"trials",
		"attack_profile",
		"network_profile",
		"byzantine_ratio",
		"threshold_ratio",
		"within_bound",
		"success_rate",
		"mean_throughput",
		"mean_latency_ms",
		"p95_latency_ms",
		"mean_round_changes",
		"safety_violations",
		"liveness_failures",
	}
	PaperMetricsSummaryCSVColumns = []string{
		"n",
		"f",
		"b",
		"trials",
		"success_rate_mean",
		"success_rate_variance",
		"success_rate_stddev",
		"throughput_mean",
		"throughput_variance",
		"throughput_stddev",
		"latency_mean_ms",
		"latency_variance_ms",
		"latency_stddev_ms",
	}
)

type MarkdownTable struct {
	Headers []string
	Rows    [][]string
}

func SortRawTrialResults(results []sim.SingleTrialResult) []sim.SingleTrialResult {
	ordered := append([]sim.SingleTrialResult(nil), results...)
	sort.SliceStable(ordered, func(i, j int) bool {
		left := ordered[i]
		right := ordered[j]
		if left.N != right.N {
			return left.N < right.N
		}
		if left.F != right.F {
			return left.F < right.F
		}
		if left.B != right.B {
			return left.B < right.B
		}
		if left.AttackProfile != right.AttackProfile {
			return left.AttackProfile < right.AttackProfile
		}
		if left.NetworkProfile != right.NetworkProfile {
			return left.NetworkProfile < right.NetworkProfile
		}
		if left.Seed != right.Seed {
			return left.Seed < right.Seed
		}
		if left.HeightsTarget != right.HeightsTarget {
			return left.HeightsTarget < right.HeightsTarget
		}
		if left.HeightsDecided != right.HeightsDecided {
			return left.HeightsDecided < right.HeightsDecided
		}
		if left.DurationMs != right.DurationMs {
			return left.DurationMs < right.DurationMs
		}
		if left.Success != right.Success {
			return !left.Success && right.Success
		}
		if left.ThroughputDecisionsPerSec != right.ThroughputDecisionsPerSec {
			return left.ThroughputDecisionsPerSec < right.ThroughputDecisionsPerSec
		}
		if left.AvgLatencyMs != right.AvgLatencyMs {
			return left.AvgLatencyMs < right.AvgLatencyMs
		}
		if left.P95LatencyMs != right.P95LatencyMs {
			return left.P95LatencyMs < right.P95LatencyMs
		}
		if left.RoundChanges != right.RoundChanges {
			return left.RoundChanges < right.RoundChanges
		}
		if left.SafetyViolation != right.SafetyViolation {
			return !left.SafetyViolation && right.SafetyViolation
		}
		if left.LivenessFailure != right.LivenessFailure {
			return !left.LivenessFailure && right.LivenessFailure
		}
		return false
	})
	return ordered
}

func SortSummaryResults(results []sim.SummaryResult) []sim.SummaryResult {
	ordered := append([]sim.SummaryResult(nil), results...)
	sort.SliceStable(ordered, func(i, j int) bool {
		left := ordered[i]
		right := ordered[j]
		if left.N != right.N {
			return left.N < right.N
		}
		if left.F != right.F {
			return left.F < right.F
		}
		if left.B != right.B {
			return left.B < right.B
		}
		if left.AttackProfile != right.AttackProfile {
			return left.AttackProfile < right.AttackProfile
		}
		if left.NetworkProfile != right.NetworkProfile {
			return left.NetworkProfile < right.NetworkProfile
		}
		if left.Trials != right.Trials {
			return left.Trials < right.Trials
		}
		if left.SuccessRate != right.SuccessRate {
			return left.SuccessRate < right.SuccessRate
		}
		if left.MeanThroughput != right.MeanThroughput {
			return left.MeanThroughput < right.MeanThroughput
		}
		if left.MeanLatencyMs != right.MeanLatencyMs {
			return left.MeanLatencyMs < right.MeanLatencyMs
		}
		if left.P95LatencyMs != right.P95LatencyMs {
			return left.P95LatencyMs < right.P95LatencyMs
		}
		if left.MeanRoundChanges != right.MeanRoundChanges {
			return left.MeanRoundChanges < right.MeanRoundChanges
		}
		if left.SafetyViolations != right.SafetyViolations {
			return left.SafetyViolations < right.SafetyViolations
		}
		if left.LivenessFailures != right.LivenessFailures {
			return left.LivenessFailures < right.LivenessFailures
		}
		return false
	})
	return ordered
}

func NewMarkdownTable(headers []string, rows [][]string) MarkdownTable {
	return MarkdownTable{
		Headers: append([]string(nil), headers...),
		Rows:    cloneMarkdownRows(rows),
	}
}

func cloneMarkdownRows(rows [][]string) [][]string {
	cloned := make([][]string, len(rows))
	for i := range rows {
		cloned[i] = append([]string(nil), rows[i]...)
	}
	return cloned
}
