package report

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"qbftsim/internal/sim"
)

func WriteRobustnessAnalysisMarkdown(w io.Writer, results []sim.SummaryResult) error {
	if w == nil {
		return fmt.Errorf("writer is nil")
	}

	ordered := SortSummaryResults(filterRobustnessPlotResults(results))
	scope := robustnessScope(ordered)
	sections := []string{
		"# QBFT Robustness Analysis",
		robustnessTheorySection(scope),
		robustnessBoundarySection(),
		robustnessPlotSection(ordered, scope),
	}
	_, err := io.WriteString(w, strings.Join(sections, "\n\n"))
	if err != nil {
		return fmt.Errorf("write robustness analysis markdown: %w", err)
	}
	return nil
}

func WriteRobustnessTheoryLaTeX(w io.Writer, results []sim.SummaryResult) error {
	if w == nil {
		return fmt.Errorf("writer is nil")
	}
	scope := robustnessScope(filterRobustnessPlotResults(results))
	lines := append([]string{
		"\\documentclass{article}",
		"\\usepackage{amsmath}",
		"\\usepackage{amssymb}",
		"\\begin{document}",
	}, robustnessTheoryLaTeXBody(scope)...)
	lines = append(lines, []string{
		"\\begin{thebibliography}{9}",
		"\\bibitem{lamport1982}",
		"Leslie Lamport, Robert Shostak, and Marshall Pease.",
		"\\newblock The Byzantine Generals Problem.",
		"\\newblock \\emph{ACM Transactions on Programming Languages and Systems}, 4(3):382--401, 1982.",
		"\\bibitem{dls1988}",
		"Cynthia Dwork, Nancy Lynch, and Larry Stockmeyer.",
		"\\newblock Consensus in the Presence of Partial Synchrony.",
		"\\newblock \\emph{Journal of the ACM}, 35(2):288--323, 1988.",
		"\\bibitem{castro1999}",
		"Miguel Castro and Barbara Liskov.",
		"\\newblock Practical Byzantine Fault Tolerance.",
		"\\newblock In \\emph{Proceedings of the Third Symposium on Operating Systems Design and Implementation (OSDI)}, pages 173--186, 1999.",
		"\\end{thebibliography}",
		"\\end{document}",
	}...)
	_, err := io.WriteString(w, strings.Join(lines, "\n\n"))
	if err != nil {
		return fmt.Errorf("write robustness theory latex: %w", err)
	}
	return nil
}

func WritePaperTheorySectionLaTeX(w io.Writer, results []sim.SummaryResult) error {
	if w == nil {
		return fmt.Errorf("writer is nil")
	}
	scope := robustnessScope(filterRobustnessPlotResults(results))
	_, err := io.WriteString(w, strings.Join(paperTheorySectionLaTeX(scope), "\n\n"))
	if err != nil {
		return fmt.Errorf("write paper theory section latex: %w", err)
	}
	return nil
}

func robustnessTheoryLaTeXBody(scope string) []string {
	return []string{
		"\\section{Why the Constraint $n \\geq 3f + 1$ Is Necessary}",
		"A standard design requirement in Byzantine fault-tolerant consensus is that the total number of replicas must satisfy $n \\geq 3f + 1$, where $n$ denotes the total number of nodes and $f$ denotes the maximum number of Byzantine faulty nodes the system is required to tolerate. This bound is fundamental because it characterizes the minimum system size needed to preserve agreement in the presence of arbitrary faults \\cite{lamport1982,dls1988,castro1999}.",
		"The theoretical intuition comes from quorum intersection. In QBFT, quorum size is typically defined as $quorum = n - f$, which under the minimal bound $n = 3f + 1$ is equivalent to $2f + 1$. Any two quorums therefore intersect in at least $(n - f) + (n - f) - n = n - 2f$ nodes.",
		"When $n \\geq 3f + 1$, that lower bound becomes $n - 2f \\geq f + 1$, so any two quorums overlap in at least $f + 1$ nodes. Because at most $f$ nodes are Byzantine, the overlap must contain at least one honest node. This honest intersection is the core reason two conflicting values cannot both gather valid quorum support, which is what protects safety.",
		fmt.Sprintf("This theory note is aligned with the active robustness slice derived from the provided results: %s under complete_attack_group with liveness_profile.", scope),
		"This bound is also consistent with the classical lower-bound results for Byzantine agreement. With fewer than $3f + 1$ replicas, Byzantine processes can equivocate in a way that prevents correct processes from distinguishing conflicting system states, making deterministic Byzantine agreement impossible in the standard model \\cite{lamport1982}.",
		"It is important to note that this condition primarily captures the safety requirement. Liveness additionally depends on the network model. In partially synchronous systems, progress can only be guaranteed after the network becomes sufficiently well behaved, as formalized in the classical partial synchrony model and reflected in practical BFT protocol designs \\cite{dls1988,castro1999}.",
	}
}

func paperTheorySectionLaTeX(scope string) []string {
	return []string{
		"\\section{QBFT Robustness Theory}",
		"For QBFT we use the standard Byzantine bound $f = \\lfloor (n - 1)/3 \\rfloor$, so the safety condition is $n \\geq 3f + 1$ and the quorum threshold is $quorum = n - f$.",
		"Any two quorums intersect in at least $(n - f) + (n - f) - n = n - 2f$ replicas. Under $n \\geq 3f + 1$, this gives $n - 2f \\geq f + 1$, so the overlap contains at least one honest node and conflicting values cannot both gather valid quorum support.",
		"The robustness boundary is therefore interpreted as $b <= f$ versus $b > f$. When $b <= f$, the system remains inside its designed fault-tolerance envelope. When $b > f$, the experiment is beyond the proven safety and liveness bound and should be treated as a stress case rather than a guaranteed operating point.",
		"As Byzantine pressure approaches and exceeds the boundary, throughput drops because more rounds stall or require extra coordination before commit, while latency rises because decisions wait through additional timeout and recovery behavior.",
		fmt.Sprintf("This interpretation is consistent with the empirical slice produced under complete_attack_group with liveness_profile, using the provided paper robustness configurations %s.", scope),
	}
}

func robustnessTheorySection(scope string) string {
	return strings.Join([]string{
		"## Theory: why n >= 3f + 1 matters",
		"For QBFT we use the standard Byzantine fault bound `f = floor((n - 1) / 3)` and quorum threshold `quorum = n - f`.",
		"Any two quorums intersect in at least `(n - f) + (n - f) - n = n - 2f` nodes.",
		"When `n >= 3f + 1`, that lower bound becomes `n - 2f >= f + 1`, so any two quorums overlap in at least `f + 1` nodes.",
		"Because at most `f` nodes are Byzantine, the overlap must contain at least one honest node. That honest overlap is the core reason conflicting values cannot both gather valid quorum support, which is what protects safety.",
		fmt.Sprintf("In the provided paper robustness slice, the active configurations are `%s` under `complete_attack_group` with `liveness_profile`.", scope),
		"This bound explains the minimum committee size needed to tolerate `f` Byzantine nodes, but liveness still depends on the partial synchrony assumptions represented here by `liveness_profile`, including GST and bounded post-GST delay.",
	}, "\n\n")
}

func robustnessBoundarySection() string {
	return strings.Join([]string{
		"## Boundary interpretation",
		"- `b <= f`: the experiment is still inside the protocol's designed fault-tolerance envelope.",
		"- `b > f`: the experiment is beyond the proven bound and should be interpreted as a robustness stress point rather than a guaranteed-safe operating point.",
		"- `b = f + 1`: the first beyond-boundary case marks the clearest robustness transition point.",
	}, "\n")
}

func robustnessPlotSection(results []sim.SummaryResult, scope string) string {
	lines := []string{
		fmt.Sprintf("## Plot-focused results for %s", scope),
		fmt.Sprintf("The table below is restricted to the plotting configurations with `attack_profile = complete_attack_group` and `network_profile = liveness_profile` for the paper robustness slice `%s`.", scope),
		robustnessSummaryTable(results).String(),
	}
	return strings.Join(lines, "\n\n")
}

func robustnessSummaryTable(results []sim.SummaryResult) MarkdownTable {
	rows := make([][]string, 0, len(results))
	for _, result := range results {
		rows = append(rows, []string{
			strconv.Itoa(result.N),
			strconv.Itoa(result.F),
			strconv.Itoa(result.B),
			formatAnalysisFloat(float64(result.B) / float64(result.N)),
			guaranteeBoundaryLabel(result),
			formatAnalysisFloat(result.SuccessRate),
			formatAnalysisFloat(result.MeanThroughput),
			formatAnalysisFloat(result.MeanLatencyMs),
		})
	}
	return NewMarkdownTable([]string{
		"n",
		"f",
		"b",
		"byzantine_ratio",
		"boundary",
		"success_rate",
		"mean_throughput",
		"mean_latency_ms",
	}, rows)
}

func filterRobustnessPlotResults(results []sim.SummaryResult) []sim.SummaryResult {
	filtered := make([]sim.SummaryResult, 0, len(results))
	for _, result := range results {
		if result.AttackProfile != sim.CompleteAttackProfileName {
			continue
		}
		if result.NetworkProfile != sim.LivenessProfileName {
			continue
		}
		switch result.N {
		case 4, 8, 12, 16, 20, 24:
			filtered = append(filtered, result)
		}
	}
	return filtered
}

func robustnessScope(results []sim.SummaryResult) string {
	seen := make(map[int]struct{})
	for _, result := range results {
		seen[result.N] = struct{}{}
	}
	if len(seen) == 0 {
		return "n = 4, 8, 12, 16, 20, 24"
	}
	ns := make([]int, 0, len(seen))
	for n := range seen {
		ns = append(ns, n)
	}
	sort.Ints(ns)
	parts := make([]string, 0, len(ns))
	for _, n := range ns {
		parts = append(parts, strconv.Itoa(n))
	}
	return "n = " + strings.Join(parts, ", ")
}
