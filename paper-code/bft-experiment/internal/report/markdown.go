package report

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"qbftsim/internal/sim"
)

func (t MarkdownTable) String() string {
	widths := markdownColumnWidths(t.Headers, t.Rows)
	if len(widths) == 0 {
		return ""
	}

	lines := make([]string, 0, len(t.Rows)+2)
	lines = append(lines, markdownTableRow(t.Headers, widths))
	lines = append(lines, markdownSeparatorRow(widths))
	for _, row := range t.Rows {
		lines = append(lines, markdownTableRow(row, widths))
	}
	return strings.Join(lines, "\n")
}

func WriteAnalysisMarkdown(w io.Writer, results []sim.SummaryResult) error {
	if w == nil {
		return fmt.Errorf("writer is nil")
	}

	ordered := SortSummaryResults(results)
	sections := []string{
		"# QBFT Analysis",
		analysisTheorySection(ordered),
		analysisRobustnessSection(ordered),
		analysisTablesSection(ordered),
	}
	_, err := io.WriteString(w, strings.Join(sections, "\n\n"))
	if err != nil {
		return fmt.Errorf("write analysis markdown: %w", err)
	}
	return nil
}

func analysisTheorySection(results []sim.SummaryResult) string {
	maxF := 0
	for _, result := range results {
		if result.F > maxF {
			maxF = result.F
		}
	}

	lines := []string{
		"## Theory and guarantee boundary",
		"QBFT is configured around the resilience condition n >= 3f + 1, which means the committee is large enough to tolerate up to f Byzantine validators while still assembling quorum certificates from an honest supermajority.",
	}
	if len(results) > 0 {
		lines = append(lines, fmt.Sprintf("Across these summaries, f ranges up to %d and the protocol guarantee is expected to hold while b <= f.", maxF))
	}
	lines = append(lines,
		"The guarantee boundary is explicit: when b <= f, safety and liveness should remain within the protocol's design envelope; when b = f + 1, the experiment has moved beyond the proven bound, so safety violations or liveness failures are no longer contradictory to theory.",
	)
	return strings.Join(lines, "\n\n")
}

func analysisRobustnessSection(results []sim.SummaryResult) string {
	lines := []string{
		"## Robustness interpretation",
		"- Success rate staying high indicates the network and adversary remain inside a robust operating region for the tested configuration.",
		"- Throughput falling usually means the protocol is spending more time coordinating, retrying rounds, or recovering from disruption instead of deciding new blocks.",
		"- Latency rising signals that decisions still happen, but they require more communication delay and more recovery work before commit.",
	}
	if len(results) > 0 {
		lines = append(lines,
			"- A healthy robustness pattern is high success rate with relatively stable throughput and latency for b <= f, followed by sharper degradation as b approaches the boundary and especially once b = f + 1.",
		)
	}
	return strings.Join(lines, "\n")
}

func analysisTablesSection(results []sim.SummaryResult) string {
	lines := []string{
		"## Plot-ready summary tables",
		"### Summary by configuration",
		analysisSummaryTable(results).String(),
		"### Robustness interpretation by configuration",
		analysisInterpretationTable(results).String(),
	}
	return strings.Join(lines, "\n\n")
}

func analysisSummaryTable(results []sim.SummaryResult) MarkdownTable {
	rows := make([][]string, 0, len(results))
	for _, result := range results {
		rows = append(rows, []string{
			strconv.Itoa(result.N),
			strconv.Itoa(result.F),
			strconv.Itoa(result.B),
			result.AttackProfile,
			result.NetworkProfile,
			strconv.Itoa(result.Trials),
			formatAnalysisFloat(result.SuccessRate),
			formatAnalysisFloat(result.MeanThroughput),
			formatAnalysisFloat(result.MeanLatencyMs),
			formatAnalysisFloat(result.P95LatencyMs),
			formatAnalysisFloat(result.MeanRoundChanges),
			strconv.Itoa(result.SafetyViolations),
			strconv.Itoa(result.LivenessFailures),
		})
	}
	return NewMarkdownTable([]string{
		"n",
		"f",
		"b",
		"attack_profile",
		"network_profile",
		"trials",
		"success_rate",
		"mean_throughput",
		"mean_latency_ms",
		"p95_latency_ms",
		"mean_round_changes",
		"safety_violations",
		"liveness_failures",
	}, rows)
}

func analysisInterpretationTable(results []sim.SummaryResult) MarkdownTable {
	rows := make([][]string, 0, len(results))
	for _, result := range results {
		rows = append(rows, []string{
			strconv.Itoa(result.N),
			strconv.Itoa(result.B),
			guaranteeBoundaryLabel(result),
			robustnessSummary(result),
		})
	}
	return NewMarkdownTable([]string{"n", "b", "boundary", "interpretation"}, rows)
}

func guaranteeBoundaryLabel(result sim.SummaryResult) string {
	if result.B <= result.F {
		return "within bound (b <= f)"
	}
	if result.B == result.F+1 {
		return "beyond bound (b = f + 1)"
	}
	return "beyond bound"
}

func robustnessSummary(result sim.SummaryResult) string {
	success := "Success rate staying high"
	if result.SuccessRate < 0.95 {
		success = "Success rate dropping"
	}
	coordination := "Coordination overhead limited"
	if result.MeanRoundChanges >= 1 || result.LivenessFailures > 0 {
		coordination = "Coordination overhead elevated"
	}
	latency := "Latency tail controlled"
	if result.MeanLatencyMs > 0 && result.P95LatencyMs > result.MeanLatencyMs*1.5 {
		latency = "Latency rising"
	}
	return success + ", " + coordination + ", " + latency
}

func markdownColumnWidths(headers []string, rows [][]string) []int {
	maxColumns := len(headers)
	for _, row := range rows {
		if len(row) > maxColumns {
			maxColumns = len(row)
		}
	}
	if maxColumns == 0 {
		return nil
	}

	widths := make([]int, maxColumns)
	for i, header := range headers {
		widths[i] = len(header)
	}
	for _, row := range rows {
		for i, cell := range row {
			if len(cell) > widths[i] {
				widths[i] = len(cell)
			}
		}
	}
	for i := range widths {
		if widths[i] < 3 {
			widths[i] = 3
		}
	}
	return widths
}

func markdownTableRow(row []string, widths []int) string {
	cells := make([]string, len(widths))
	for i := range widths {
		cell := ""
		if i < len(row) {
			cell = row[i]
		}
		cells[i] = " " + padMarkdownCell(cell, widths[i]) + " "
	}
	return "|" + strings.Join(cells, "|") + "|"
}

func markdownSeparatorRow(widths []int) string {
	cells := make([]string, len(widths))
	for i, width := range widths {
		cells[i] = " " + strings.Repeat("-", width) + " "
	}
	return "|" + strings.Join(cells, "|") + "|"
}

func padMarkdownCell(cell string, width int) string {
	cell = sanitizeMarkdownCell(cell)
	if len(cell) >= width {
		return cell
	}
	return cell + strings.Repeat(" ", width-len(cell))
}

func sanitizeMarkdownCell(cell string) string {
	cell = strings.ReplaceAll(cell, "\r\n", " ")
	cell = strings.ReplaceAll(cell, "\n", " ")
	cell = strings.ReplaceAll(cell, "\r", " ")
	cell = strings.ReplaceAll(cell, "|", "\\|")
	return cell
}

func formatAnalysisFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', 2, 64)
}
