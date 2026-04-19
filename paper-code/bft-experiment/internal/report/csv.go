package report

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"

	"qbftsim/internal/sim"
)

func WriteRawTrialCSV(w io.Writer, results []sim.SingleTrialResult) error {
	if w == nil {
		return fmt.Errorf("writer is nil")
	}
	writer := csv.NewWriter(w)
	if err := writer.Write(RawTrialCSVColumns); err != nil {
		return fmt.Errorf("write raw trial csv header: %w", err)
	}
	for _, result := range SortRawTrialResults(results) {
		if err := writer.Write(rawTrialCSVRow(result)); err != nil {
			return fmt.Errorf("write raw trial csv row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush raw trial csv: %w", err)
	}
	return nil
}

func WriteSummaryCSV(w io.Writer, results []sim.SummaryResult) error {
	if w == nil {
		return fmt.Errorf("writer is nil")
	}
	writer := csv.NewWriter(w)
	if err := writer.Write(SummaryCSVColumns); err != nil {
		return fmt.Errorf("write summary csv header: %w", err)
	}
	for _, result := range SortSummaryResults(results) {
		if err := writer.Write(summaryCSVRow(result)); err != nil {
			return fmt.Errorf("write summary csv row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush summary csv: %w", err)
	}
	return nil
}

func WriteRobustnessPlotReadyCSV(w io.Writer, results []sim.SummaryResult) error {
	if w == nil {
		return fmt.Errorf("writer is nil")
	}
	writer := csv.NewWriter(w)
	if err := writer.Write(RobustnessPlotReadyCSVColumns); err != nil {
		return fmt.Errorf("write robustness plot-ready csv header: %w", err)
	}
	for _, result := range SortSummaryResults(results) {
		if err := writer.Write(robustnessPlotReadyCSVRow(result)); err != nil {
			return fmt.Errorf("write robustness plot-ready csv row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush robustness plot-ready csv: %w", err)
	}
	return nil
}

func WritePaperMetricsSummaryCSV(w io.Writer, results []sim.SummaryResult) error {
	if w == nil {
		return fmt.Errorf("writer is nil")
	}
	writer := csv.NewWriter(w)
	if err := writer.Write(PaperMetricsSummaryCSVColumns); err != nil {
		return fmt.Errorf("write paper metrics summary csv header: %w", err)
	}
	for _, result := range SortSummaryResults(results) {
		if result.AttackProfile != sim.CompleteAttackProfileName || result.NetworkProfile != sim.LivenessProfileName {
			continue
		}
		switch result.N {
		case 4, 8, 12, 16, 20, 24:
		default:
			continue
		}
		if err := writer.Write(paperMetricsSummaryCSVRow(result)); err != nil {
			return fmt.Errorf("write paper metrics summary csv row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush paper metrics summary csv: %w", err)
	}
	return nil
}

func rawTrialCSVRow(result sim.SingleTrialResult) []string {
	return []string{
		strconv.Itoa(result.N),
		strconv.Itoa(result.F),
		strconv.Itoa(result.B),
		result.AttackProfile,
		result.NetworkProfile,
		strconv.FormatInt(result.Seed, 10),
		strconv.Itoa(result.HeightsTarget),
		strconv.Itoa(result.HeightsDecided),
		strconv.FormatInt(result.DurationMs, 10),
		strconv.FormatBool(result.Success),
		strconv.FormatFloat(result.ThroughputDecisionsPerSec, 'f', -1, 64),
		strconv.FormatFloat(result.AvgLatencyMs, 'f', -1, 64),
		strconv.FormatFloat(result.P95LatencyMs, 'f', -1, 64),
		strconv.Itoa(result.RoundChanges),
		strconv.FormatBool(result.SafetyViolation),
		strconv.FormatBool(result.LivenessFailure),
	}
}

func summaryCSVRow(result sim.SummaryResult) []string {
	return []string{
		strconv.Itoa(result.N),
		strconv.Itoa(result.F),
		strconv.Itoa(result.B),
		result.AttackProfile,
		result.NetworkProfile,
		strconv.Itoa(result.Trials),
		strconv.FormatFloat(result.SuccessRate, 'f', -1, 64),
		strconv.FormatFloat(result.SuccessRateVariance, 'f', -1, 64),
		strconv.FormatFloat(result.SuccessRateStddev, 'f', -1, 64),
		strconv.FormatFloat(result.MeanThroughput, 'f', -1, 64),
		strconv.FormatFloat(result.ThroughputVariance, 'f', -1, 64),
		strconv.FormatFloat(result.ThroughputStddev, 'f', -1, 64),
		strconv.FormatFloat(result.MeanLatencyMs, 'f', -1, 64),
		strconv.FormatFloat(result.LatencyVarianceMs, 'f', -1, 64),
		strconv.FormatFloat(result.LatencyStddevMs, 'f', -1, 64),
		strconv.FormatFloat(result.P95LatencyMs, 'f', -1, 64),
		strconv.FormatFloat(result.MeanRoundChanges, 'f', -1, 64),
		strconv.Itoa(result.SafetyViolations),
		strconv.Itoa(result.LivenessFailures),
	}
}

func robustnessPlotReadyCSVRow(result sim.SummaryResult) []string {
	thresholdRatio := 0.0
	if result.F > 0 {
		thresholdRatio = float64(result.B) / float64(result.F)
	}
	return []string{
		strconv.Itoa(result.N),
		strconv.Itoa(result.F),
		strconv.Itoa(result.B),
		strconv.Itoa(result.Trials),
		result.AttackProfile,
		result.NetworkProfile,
		strconv.FormatFloat(float64(result.B)/float64(result.N), 'f', -1, 64),
		strconv.FormatFloat(thresholdRatio, 'f', -1, 64),
		strconv.FormatBool(result.B <= result.F),
		strconv.FormatFloat(result.SuccessRate, 'f', -1, 64),
		strconv.FormatFloat(result.MeanThroughput, 'f', -1, 64),
		strconv.FormatFloat(result.MeanLatencyMs, 'f', -1, 64),
		strconv.FormatFloat(result.P95LatencyMs, 'f', -1, 64),
		strconv.FormatFloat(result.MeanRoundChanges, 'f', -1, 64),
		strconv.Itoa(result.SafetyViolations),
		strconv.Itoa(result.LivenessFailures),
	}
}

func paperMetricsSummaryCSVRow(result sim.SummaryResult) []string {
	return []string{
		strconv.Itoa(result.N),
		strconv.Itoa(result.F),
		strconv.Itoa(result.B),
		strconv.Itoa(result.Trials),
		strconv.FormatFloat(result.SuccessRate, 'f', -1, 64),
		strconv.FormatFloat(result.SuccessRateVariance, 'f', -1, 64),
		strconv.FormatFloat(result.SuccessRateStddev, 'f', -1, 64),
		strconv.FormatFloat(result.MeanThroughput, 'f', -1, 64),
		strconv.FormatFloat(result.ThroughputVariance, 'f', -1, 64),
		strconv.FormatFloat(result.ThroughputStddev, 'f', -1, 64),
		strconv.FormatFloat(result.MeanLatencyMs, 'f', -1, 64),
		strconv.FormatFloat(result.LatencyVarianceMs, 'f', -1, 64),
		strconv.FormatFloat(result.LatencyStddevMs, 'f', -1, 64),
	}
}
