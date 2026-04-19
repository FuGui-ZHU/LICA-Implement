package sim

import "qbftsim/internal/qbft"

type SingleTrialResult struct {
	N int `json:"n"`
	F int `json:"f"`
	B int `json:"b"`

	AttackProfile  string `json:"attack_profile"`
	NetworkProfile string `json:"network_profile"`
	Seed           int64  `json:"seed"`

	HeightsTarget  int   `json:"heights_target"`
	HeightsDecided int   `json:"heights_decided"`
	DurationMs     int64 `json:"duration_ms"`
	Success        bool  `json:"success"`

	ThroughputDecisionsPerSec float64 `json:"throughput_decisions_per_sec"`
	AvgLatencyMs              float64 `json:"avg_latency_ms"`
	P95LatencyMs              float64 `json:"p95_latency_ms"`
	RoundChanges              int     `json:"round_changes"`
	SafetyViolation           bool    `json:"safety_violation"`
	LivenessFailure           bool    `json:"liveness_failure"`
}

type SummaryResult struct {
	N int `json:"n"`
	F int `json:"f"`
	B int `json:"b"`

	AttackProfile  string `json:"attack_profile"`
	NetworkProfile string `json:"network_profile"`

	Trials               int     `json:"trials"`
	SuccessRate          float64 `json:"success_rate"`
	SuccessRateVariance  float64 `json:"success_rate_variance"`
	SuccessRateStddev    float64 `json:"success_rate_stddev"`
	MeanThroughput       float64 `json:"mean_throughput"`
	ThroughputVariance   float64 `json:"throughput_variance"`
	ThroughputStddev     float64 `json:"throughput_stddev"`
	MeanLatencyMs        float64 `json:"mean_latency_ms"`
	LatencyVarianceMs    float64 `json:"latency_variance_ms"`
	LatencyStddevMs      float64 `json:"latency_stddev_ms"`
	P95LatencyMs         float64 `json:"p95_latency_ms"`
	MeanRoundChanges     float64 `json:"mean_round_changes"`

	SafetyViolations int `json:"safety_violations"`
	LivenessFailures int `json:"liveness_failures"`
}

type trialTimeout struct {
	Node   qbft.NodeID
	Height qbft.Height
	Round  qbft.Round
}

type proposalKey struct {
	From   qbft.NodeID
	Height qbft.Height
	Round  qbft.Round
}

type singleHeightOutcome struct {
	Decided         bool
	DurationMs      int64
	RoundChanges    int
	SafetyViolation bool
}

type heightDecisions struct {
	AllDecided      bool
	SafetyViolation bool
}
