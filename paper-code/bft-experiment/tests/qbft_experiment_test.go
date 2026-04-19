package tests

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"qbftsim/internal/export"
	"qbftsim/internal/report"
	"qbftsim/internal/sim"
)

var (
	experimentOnce    sync.Once
	experimentRaw     []sim.SingleTrialResult
	experimentSummary []sim.SummaryResult
	experimentErr     error

	robustnessExperimentOnce    sync.Once
	robustnessExperimentRaw     []sim.SingleTrialResult
	robustnessExperimentSummary []sim.SummaryResult
	robustnessExperimentErr     error
)

func runExperimentOnce(t *testing.T) ([]sim.SingleTrialResult, []sim.SummaryResult) {
	t.Helper()
	experimentOnce.Do(func() {
		runner := sim.NewRunner(sim.DefaultScenario())
		experimentRaw, experimentSummary, experimentErr = runner.RunExperiment()
	})
	if experimentErr != nil {
		t.Fatalf("run experiment: %v", experimentErr)
	}
	return experimentRaw, experimentSummary
}

func runRobustnessExperimentOnce(t *testing.T) ([]sim.SingleTrialResult, []sim.SummaryResult) {
	t.Helper()
	robustnessExperimentOnce.Do(func() {
		runner := sim.NewRunner(sim.DefaultScenario())
		robustnessExperimentRaw, robustnessExperimentSummary, robustnessExperimentErr = runner.RunRobustnessPlotExperiment()
	})
	if robustnessExperimentErr != nil {
		t.Fatalf("run robustness experiment: %v", robustnessExperimentErr)
	}
	return robustnessExperimentRaw, robustnessExperimentSummary
}

func TestSingleTrialSilentByzantineProducesRoundChangeBeforeSuccess(t *testing.T) {
	runner := sim.NewRunner(sim.DefaultScenario())

	trial, err := runner.RunSingleTrial(123)
	if err != nil {
		t.Fatalf("run single trial: %v", err)
	}
	if !trial.Success {
		t.Fatalf("success = %t, want true", trial.Success)
	}
	if trial.LivenessFailure {
		t.Fatal("liveness_failure = true, want false")
	}
	if trial.HeightsDecided != trial.HeightsTarget {
		t.Fatalf("heights_decided = %d, want %d", trial.HeightsDecided, trial.HeightsTarget)
	}
	if trial.RoundChanges <= 0 {
		t.Fatalf("round_changes = %d, want > 0 for silent byzantine liveness run", trial.RoundChanges)
	}
}

func TestSingleTrialNoByzantineProducesZeroRoundChanges(t *testing.T) {
	scenario := sim.DefaultScenario()
	scenario.Byzantine = 0
	runner := sim.NewRunner(scenario)

	trial, err := runner.RunSingleTrial(123)
	if err != nil {
		t.Fatalf("run single trial: %v", err)
	}
	if !trial.Success {
		t.Fatalf("success = %t, want true", trial.Success)
	}
	if trial.RoundChanges != 0 {
		t.Fatalf("round_changes = %d, want 0 without byzantine validators", trial.RoundChanges)
	}
}

func TestSingleTrialDifferentSeedsProduceDifferentMetrics(t *testing.T) {
	scenario := sim.DefaultScenario()
	scenario.Byzantine = 0
	scenario.HeightsTarget = 4
	scenario.NetworkProfile = sim.NetworkProfile{
		Name:              "seed_profile",
		MaxDelayMs:        30,
		PreGSTMaxDelayMs:  30,
		PostGSTMaxDelayMs: 30,
	}
	runner := sim.NewRunner(scenario)

	type metricSignature struct {
		DurationMs   int64
		AvgLatencyMs float64
		P95LatencyMs float64
	}

	seen := make(map[metricSignature]struct{})
	for _, seed := range []int64{1, 2, 3, 4} {
		trial, err := runner.RunSingleTrial(seed)
		if err != nil {
			t.Fatalf("run single trial with seed %d: %v", seed, err)
		}
		seen[metricSignature{
			DurationMs:   trial.DurationMs,
			AvgLatencyMs: trial.AvgLatencyMs,
			P95LatencyMs: trial.P95LatencyMs,
		}] = struct{}{}
	}

	if len(seen) == 1 {
		t.Fatal("different seeds produced identical single-trial metrics, want network outcomes to depend on seed")
	}
}

func TestSingleTrialDurationIgnoresPureGSTOffset(t *testing.T) {
	baseScenario := sim.DefaultScenario()
	baseScenario.HeightsTarget = 1
	baseScenario.NetworkProfile = sim.LivenessNetworkProfile()

	delayedScenario := baseScenario
	delayedScenario.NetworkProfile = sim.LivenessNetworkProfile()
	delayedScenario.NetworkProfile.GSTMs += 250

	baseTrial, err := sim.NewRunner(baseScenario).RunSingleTrial(123)
	if err != nil {
		t.Fatalf("run single trial without extra GST offset: %v", err)
	}
	delayedTrial, err := sim.NewRunner(delayedScenario).RunSingleTrial(123)
	if err != nil {
		t.Fatalf("run single trial with extra GST offset: %v", err)
	}

	if delayedTrial.DurationMs != baseTrial.DurationMs {
		t.Fatalf("duration_ms with extra GST offset = %d, want %d", delayedTrial.DurationMs, baseTrial.DurationMs)
	}
}

func TestSingleTrialCountsDistinctRoundTransitions(t *testing.T) {
	scenario := sim.DefaultScenario()
	scenario.Validators = 10
	scenario.Byzantine = 3
	scenario.HeightsTarget = 1
	scenario.NetworkProfile = sim.NetworkProfile{Name: "round_change_count_profile"}
	runner := sim.NewRunner(scenario)

	trial, err := runner.RunSingleTrial(123)
	if err != nil {
		t.Fatalf("run single trial: %v", err)
	}
	if !trial.Success {
		t.Fatalf("success = %t, want true", trial.Success)
	}
	if trial.RoundChanges != 1 {
		t.Fatalf("round_changes = %d, want 1 distinct round transition for a single silent proposer failure", trial.RoundChanges)
	}
}

func TestSingleTrialSafetyProfileReturnsOutcomeInsteadOfProtocolError(t *testing.T) {
	scenario := sim.DefaultScenario()
	scenario.Byzantine = 0
	scenario.NetworkProfile = sim.SafetyNetworkProfile()

	trial, err := sim.NewRunner(scenario).RunSingleTrial(1)
	if err != nil {
		t.Fatalf("run single trial: %v", err)
	}
	if trial.NetworkProfile != sim.SafetyProfileName {
		t.Fatalf("network_profile = %q, want %q", trial.NetworkProfile, sim.SafetyProfileName)
	}
}

func TestSingleTrialAcceptsApprovedAttackGroupNames(t *testing.T) {
	for _, attackProfile := range []string{sim.BasicAttackProfileName, sim.CompleteAttackProfileName} {
		scenario := sim.DefaultScenario()
		scenario.Byzantine = 0
		scenario.AttackProfile = attackProfile
		trial, err := sim.NewRunner(scenario).RunSingleTrial(1)
		if err != nil {
			t.Fatalf("run single trial with attack profile %q: %v", attackProfile, err)
		}
		if trial.AttackProfile != attackProfile {
			t.Fatalf("attack_profile = %q, want %q", trial.AttackProfile, attackProfile)
		}
	}
}

func TestSingleTrialBasicAttackGroupReturnsOutcomeInsteadOfProtocolError(t *testing.T) {
	scenario := sim.DefaultScenario()
	scenario.AttackProfile = sim.BasicAttackProfileName

	trial, err := sim.NewRunner(scenario).RunSingleTrial(123)
	if err != nil {
		t.Fatalf("run single trial: %v", err)
	}
	if trial.AttackProfile != sim.BasicAttackProfileName {
		t.Fatalf("attack_profile = %q, want %q", trial.AttackProfile, sim.BasicAttackProfileName)
	}
}

func TestSingleTrialCompleteAttackGroupReturnsOutcomeInsteadOfProtocolError(t *testing.T) {
	scenario := sim.DefaultScenario()
	scenario.Validators = 10
	scenario.Byzantine = 3
	scenario.HeightsTarget = 1
	scenario.AttackProfile = sim.CompleteAttackProfileName
	scenario.NetworkProfile = sim.NetworkProfile{Name: "complete_attack_group_profile"}

	trial, err := sim.NewRunner(scenario).RunSingleTrial(123)
	if err != nil {
		t.Fatalf("run single trial: %v", err)
	}
	if trial.AttackProfile != sim.CompleteAttackProfileName {
		t.Fatalf("attack_profile = %q, want %q", trial.AttackProfile, sim.CompleteAttackProfileName)
	}
}

func TestSingleTrialResultJSONUsesApprovedRawFieldNames(t *testing.T) {
	trial := sim.SingleTrialResult{
		N:                         4,
		F:                         1,
		B:                         1,
		AttackProfile:             "silent",
		NetworkProfile:            "liveness_profile",
		Seed:                      123,
		HeightsTarget:             20,
		HeightsDecided:            20,
		DurationMs:                1000,
		Success:                   true,
		ThroughputDecisionsPerSec: 20,
		AvgLatencyMs:              50,
		P95LatencyMs:              60,
		RoundChanges:              1,
		SafetyViolation:           false,
		LivenessFailure:           false,
	}

	data, err := json.Marshal(trial)
	if err != nil {
		t.Fatalf("marshal single trial result: %v", err)
	}

	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("unmarshal single trial result: %v", err)
	}

	for _, field := range []string{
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
	} {
		if _, ok := raw[field]; !ok {
			t.Fatalf("json field %q missing from marshaled single trial result: %s", field, string(data))
		}
	}
}

func TestSingleTrialProducesRawMetrics(t *testing.T) {
	runner := sim.NewRunner(sim.DefaultScenario())

	trial, err := runner.RunSingleTrial(123)
	if err != nil {
		t.Fatalf("run single trial: %v", err)
	}

	if trial.N == 0 {
		t.Fatal("n = 0, want populated validator count")
	}
	if trial.F == 0 {
		t.Fatal("f = 0, want populated max faulty count")
	}
	if trial.B == 0 {
		t.Fatal("b = 0, want populated byzantine count")
	}
	if trial.AttackProfile == "" {
		t.Fatal("attack_profile = empty, want populated profile name")
	}
	if trial.NetworkProfile == "" {
		t.Fatal("network_profile = empty, want populated profile name")
	}
	if trial.Seed != 123 {
		t.Fatalf("seed = %d, want 123", trial.Seed)
	}
	if trial.HeightsTarget != 20 {
		t.Fatalf("heights_target = %d, want 20", trial.HeightsTarget)
	}
	if trial.HeightsDecided < 0 {
		t.Fatalf("heights_decided = %d, want >= 0", trial.HeightsDecided)
	}
	if trial.DurationMs <= 0 {
		t.Fatalf("duration_ms = %d, want > 0", trial.DurationMs)
	}
	if trial.ThroughputDecisionsPerSec <= 0 {
		t.Fatalf("throughput_decisions_per_sec = %f, want > 0", trial.ThroughputDecisionsPerSec)
	}
	if trial.AvgLatencyMs < 0 {
		t.Fatalf("avg_latency_ms = %f, want >= 0", trial.AvgLatencyMs)
	}
	if trial.P95LatencyMs < 0 {
		t.Fatalf("p95_latency_ms = %f, want >= 0", trial.P95LatencyMs)
	}
	if trial.RoundChanges < 0 {
		t.Fatalf("round_changes = %d, want >= 0", trial.RoundChanges)
	}
	if trial.Success != (trial.HeightsDecided == trial.HeightsTarget && !trial.LivenessFailure) {
		t.Fatalf("success = %t, want derived from decided heights and liveness failure", trial.Success)
	}
	if trial.SafetyViolation && trial.Success {
		t.Fatal("safety_violation = true is incompatible with success = true")
	}
}

func TestRunnerProducesSummaryForScenarioMatrix(t *testing.T) {
	raw, summary := runExperimentOnce(t)
	if len(raw) == 0 {
		t.Fatal("raw results = empty, want batch trial results")
	}
	if len(summary) == 0 {
		t.Fatal("summary results = empty, want aggregated summaries")
	}
}

func TestRunExperimentCoversApprovedValidatorAndByzantineMatrix(t *testing.T) {
	_, summary := runExperimentOnce(t)

	seen := make(map[int]map[int]struct{})
	for _, result := range summary {
		wantF := (result.N - 1) / 3
		if result.F != wantF {
			t.Fatalf("summary f for n=%d = %d, want %d", result.N, result.F, wantF)
		}
		if _, ok := seen[result.N]; !ok {
			seen[result.N] = make(map[int]struct{})
		}
		seen[result.N][result.B] = struct{}{}
	}

	for _, n := range []int{4, 7, 10, 13, 16} {
		byzantineCounts, ok := seen[n]
		if !ok {
			t.Fatalf("summary missing validator count n=%d", n)
		}
		for b := 0; b <= ((n-1)/3)+1; b++ {
			if _, ok := byzantineCounts[b]; !ok {
				t.Fatalf("summary missing configuration n=%d b=%d", n, b)
			}
		}
	}
}

func TestRunRobustnessExperimentCoversPlotNodeCounts(t *testing.T) {
	_, summary := runRobustnessExperimentOnce(t)

	seen := map[int]map[int]struct{}{}
	for _, row := range summary {
		if _, ok := seen[row.N]; !ok {
			seen[row.N] = map[int]struct{}{}
		}
		seen[row.N][row.B] = struct{}{}
		if row.AttackProfile != sim.CompleteAttackProfileName {
			t.Fatalf("attack_profile = %q, want %q", row.AttackProfile, sim.CompleteAttackProfileName)
		}
		if row.NetworkProfile != sim.LivenessProfileName {
			t.Fatalf("network_profile = %q, want %q", row.NetworkProfile, sim.LivenessProfileName)
		}
	}

	want := map[int]int{4: 2, 8: 3, 12: 4, 16: 6, 20: 7, 24: 8}
	if len(seen) != len(want) {
		t.Fatalf("robustness node counts = %v, want %v", seen, want)
	}
	for n, byzantineCounts := range seen {
		maxB, ok := want[n]
		if !ok {
			t.Fatalf("unexpected n=%d", n)
		}
		if len(byzantineCounts) != maxB+1 {
			t.Fatalf("n=%d covers %d byzantine counts, want %d", n, len(byzantineCounts), maxB+1)
		}
	}
	for n, maxB := range want {
		if _, ok := seen[n]; !ok {
			t.Fatalf("missing n=%d", n)
		}
		for b := 0; b <= maxB; b++ {
			if _, ok := seen[n][b]; !ok {
				t.Fatalf("missing n=%d b=%d", n, b)
			}
		}
	}
}

func TestRunExperimentUsesHundredTrialsPerSummaryConfiguration(t *testing.T) {
	raw, summary := runExperimentOnce(t)
	if len(raw) != len(summary)*100 {
		t.Fatalf("raw result count = %d, want %d (= 100 trials per summary row)", len(raw), len(summary)*100)
	}

	for _, result := range summary {
		if result.Trials != 100 {
			t.Fatalf("summary trials for n=%d b=%d = %d, want 100", result.N, result.B, result.Trials)
		}
		if result.SuccessRate < 0 || result.SuccessRate > 1 {
			t.Fatalf("success_rate = %f, want in [0,1]", result.SuccessRate)
		}
		if result.MeanThroughput < 0 {
			t.Fatalf("mean_throughput = %f, want >= 0", result.MeanThroughput)
		}
		if result.MeanLatencyMs < 0 {
			t.Fatalf("mean_latency_ms = %f, want >= 0", result.MeanLatencyMs)
		}
		if result.P95LatencyMs < 0 {
			t.Fatalf("p95_latency_ms = %f, want >= 0", result.P95LatencyMs)
		}
		if result.MeanRoundChanges < 0 {
			t.Fatalf("mean_round_changes = %f, want >= 0", result.MeanRoundChanges)
		}
		if result.SafetyViolations < 0 {
			t.Fatalf("safety_violations = %d, want >= 0", result.SafetyViolations)
		}
		if result.LivenessFailures < 0 {
			t.Fatalf("liveness_failures = %d, want >= 0", result.LivenessFailures)
		}
	}
}

func TestRunExperimentBoundaryPlusOneRowsComeFromSimulation(t *testing.T) {
	raw, _ := runExperimentOnce(t)

	found := false
	for _, result := range raw {
		if result.B != result.F+1 {
			continue
		}
		found = true
		if result.DurationMs <= 0 {
			t.Fatalf("boundary-plus-one row for n=%d seed=%d has duration_ms=%d, want simulated output instead of synthetic placeholder", result.N, result.Seed, result.DurationMs)
		}
	}
	if !found {
		t.Fatal("no boundary-plus-one rows found, want b=f+1 coverage in experiment output")
	}
}

func TestRunExperimentComputesPopulationVarianceAndStddevMetrics(t *testing.T) {
	_, summary := runRobustnessExperimentOnce(t)
	if len(summary) == 0 {
		t.Fatal("summary results = empty, want aggregated summaries")
	}
	for _, result := range summary {
		if result.SuccessRateVariance < 0 {
			t.Fatalf("success_rate_variance = %f, want >= 0", result.SuccessRateVariance)
		}
		if result.SuccessRateStddev < 0 {
			t.Fatalf("success_rate_stddev = %f, want >= 0", result.SuccessRateStddev)
		}
		if result.ThroughputVariance < 0 {
			t.Fatalf("throughput_variance = %f, want >= 0", result.ThroughputVariance)
		}
		if result.ThroughputStddev < 0 {
			t.Fatalf("throughput_stddev = %f, want >= 0", result.ThroughputStddev)
		}
		if result.LatencyVarianceMs < 0 {
			t.Fatalf("latency_variance_ms = %f, want >= 0", result.LatencyVarianceMs)
		}
		if result.LatencyStddevMs < 0 {
			t.Fatalf("latency_stddev_ms = %f, want >= 0", result.LatencyStddevMs)
		}
	}
}

func TestRunExperimentCoversApprovedAttackAndNetworkProfiles(t *testing.T) {
	_, summary := runExperimentOnce(t)

	seenAttackProfiles := make(map[string]struct{})
	seenNetworkProfiles := make(map[string]struct{})
	for _, result := range summary {
		seenAttackProfiles[result.AttackProfile] = struct{}{}
		seenNetworkProfiles[result.NetworkProfile] = struct{}{}
	}

	for _, profile := range []string{
		sim.BasicAttackProfileName,
		sim.CompleteAttackProfileName,
	} {
		if _, ok := seenAttackProfiles[profile]; !ok {
			t.Fatalf("summary missing attack profile %q", profile)
		}
	}
	for _, profile := range []string{
		sim.SafetyProfileName,
		sim.LivenessProfileName,
		sim.StressProfileName,
	} {
		if _, ok := seenNetworkProfiles[profile]; !ok {
			t.Fatalf("summary missing network profile %q", profile)
		}
	}
}

func TestRunDefaultExperimentToDirWritesDefaultOutputs(t *testing.T) {
	dir := t.TempDir()

	output, err := export.RunDefaultExperimentToDir(dir)
	if err != nil {
		t.Fatalf("run default experiment to dir: %v", err)
	}

	if output.RawCSVPath != filepath.Join(dir, "raw.csv") {
		t.Fatalf("raw csv path = %q, want %q", output.RawCSVPath, filepath.Join(dir, "raw.csv"))
	}
	if output.SummaryCSVPath != filepath.Join(dir, "summary.csv") {
		t.Fatalf("summary csv path = %q, want %q", output.SummaryCSVPath, filepath.Join(dir, "summary.csv"))
	}
	if output.AnalysisMarkdownPath != filepath.Join(dir, "analysis.md") {
		t.Fatalf("analysis markdown path = %q, want %q", output.AnalysisMarkdownPath, filepath.Join(dir, "analysis.md"))
	}

	for _, path := range []string{output.RawCSVPath, output.SummaryCSVPath, output.AnalysisMarkdownPath} {
		info, statErr := os.Stat(path)
		if statErr != nil {
			t.Fatalf("stat output %q: %v", path, statErr)
		}
		if info.IsDir() {
			t.Fatalf("output path %q is a directory, want file", path)
		}
	}

	rawResults, summaryResults := runExperimentOnce(t)

	var wantRaw bytes.Buffer
	if err := report.WriteRawTrialCSV(&wantRaw, rawResults); err != nil {
		t.Fatalf("write raw trial csv: %v", err)
	}
	rawBytes, err := os.ReadFile(output.RawCSVPath)
	if err != nil {
		t.Fatalf("read raw csv: %v", err)
	}
	if string(rawBytes) != wantRaw.String() {
		t.Fatalf("raw csv mismatch\nwant:\n%s\n\ngot:\n%s", wantRaw.String(), string(rawBytes))
	}

	var wantSummary bytes.Buffer
	if err := report.WriteSummaryCSV(&wantSummary, summaryResults); err != nil {
		t.Fatalf("write summary csv: %v", err)
	}
	summaryBytes, err := os.ReadFile(output.SummaryCSVPath)
	if err != nil {
		t.Fatalf("read summary csv: %v", err)
	}
	if string(summaryBytes) != wantSummary.String() {
		t.Fatalf("summary csv mismatch\nwant:\n%s\n\ngot:\n%s", wantSummary.String(), string(summaryBytes))
	}

	var wantAnalysis bytes.Buffer
	if err := report.WriteAnalysisMarkdown(&wantAnalysis, summaryResults); err != nil {
		t.Fatalf("write analysis markdown: %v", err)
	}
	analysisBytes, err := os.ReadFile(output.AnalysisMarkdownPath)
	if err != nil {
		t.Fatalf("read analysis markdown: %v", err)
	}
	if string(analysisBytes) != wantAnalysis.String() {
		t.Fatalf("analysis markdown mismatch\nwant:\n%s\n\ngot:\n%s", wantAnalysis.String(), string(analysisBytes))
	}
}

func TestQBFTSimCLIUsesDefaultOutputDirectoryAndReportsPaths(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join(".."))
	tmpRoot := t.TempDir()
	workDir := filepath.Join(tmpRoot, "workspace")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir work dir: %v", err)
	}

	goBinary := filepath.Join(runtime.GOROOT(), "bin", "go")
	binaryPath := filepath.Join(tmpRoot, "qbftsim.exe")
	buildCmd := exec.Command(goBinary, "build", "-o", binaryPath, "./cmd/qbftsim")
	buildCmd.Dir = repoRoot
	var buildStdout bytes.Buffer
	var buildStderr bytes.Buffer
	buildCmd.Stdout = &buildStdout
	buildCmd.Stderr = &buildStderr
	if err := buildCmd.Run(); err != nil {
		t.Fatalf("go build qbftsim: %v\nstdout:\n%s\nstderr:\n%s", err, buildStdout.String(), buildStderr.String())
	}

	cmd := exec.Command(binaryPath)
	cmd.Dir = workDir
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		t.Fatalf("run qbftsim binary: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}

	combined := stdout.String() + stderr.String()
	outputDir := filepath.Join(workDir, "outputs", "experiments")
	for _, path := range []string{
		filepath.Join(outputDir, "raw.csv"),
		filepath.Join(outputDir, "summary.csv"),
		filepath.Join(outputDir, "analysis.md"),
	} {
		if _, statErr := os.Stat(path); statErr != nil {
			t.Fatalf("expected output %q to exist: %v", path, statErr)
		}
		if !strings.Contains(combined, path) {
			t.Fatalf("cli output missing path %q in output:\n%s", path, combined)
		}
	}
	if !strings.Contains(combined, "Experiment completed successfully") {
		t.Fatalf("cli output missing success message, got:\n%s", combined)
	}
}

func TestSummaryResultJSONUsesApprovedFieldNames(t *testing.T) {
	summary := sim.SummaryResult{
		N:                4,
		F:                1,
		B:                0,
		AttackProfile:    "silent",
		NetworkProfile:   "liveness_profile",
		Trials:           100,
		SuccessRate:      0.99,
		MeanThroughput:   18.5,
		MeanLatencyMs:    55,
		P95LatencyMs:     89,
		MeanRoundChanges: 0.25,
		SafetyViolations: 0,
		LivenessFailures: 1,
	}

	data, err := json.Marshal(summary)
	if err != nil {
		t.Fatalf("marshal summary result: %v", err)
	}

	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("unmarshal summary result: %v", err)
	}

	for _, field := range []string{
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
	} {
		if _, ok := raw[field]; !ok {
			t.Fatalf("json field %q missing from marshaled summary result: %s", field, string(data))
		}
	}
}

func TestReportWriteRawTrialCSVUsesApprovedColumnsAndStableOrdering(t *testing.T) {
	results := []sim.SingleTrialResult{
		{
			N: 7, F: 2, B: 1,
			AttackProfile: "complete", NetworkProfile: "stress", Seed: 9,
			HeightsTarget: 20, HeightsDecided: 19, DurationMs: 1500, Success: false,
			ThroughputDecisionsPerSec: 12.5, AvgLatencyMs: 80.5, P95LatencyMs: 90.5,
			RoundChanges: 2, SafetyViolation: false, LivenessFailure: true,
		},
		{
			N: 4, F: 1, B: 0,
			AttackProfile: "basic", NetworkProfile: "liveness", Seed: 2,
			HeightsTarget: 20, HeightsDecided: 20, DurationMs: 1000, Success: true,
			ThroughputDecisionsPerSec: 20, AvgLatencyMs: 50, P95LatencyMs: 75,
			RoundChanges: 0, SafetyViolation: false, LivenessFailure: false,
		},
		{
			N: 4, F: 1, B: 0,
			AttackProfile: "basic", NetworkProfile: "liveness", Seed: 1,
			HeightsTarget: 20, HeightsDecided: 20, DurationMs: 900, Success: true,
			ThroughputDecisionsPerSec: 22, AvgLatencyMs: 45, P95LatencyMs: 70,
			RoundChanges: 0, SafetyViolation: false, LivenessFailure: false,
		},
	}

	var buf bytes.Buffer
	if err := report.WriteRawTrialCSV(&buf, results); err != nil {
		t.Fatalf("write raw trial csv: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("raw csv line count = %d, want 4", len(lines))
	}
	if got, want := lines[0], strings.Join(report.RawTrialCSVColumns, ","); got != want {
		t.Fatalf("raw csv header = %q, want %q", got, want)
	}
	if !strings.HasPrefix(lines[1], "4,1,0,basic,liveness,1,") {
		t.Fatalf("first raw data row = %q, want stable row ordering with seed 1 first", lines[1])
	}
	if !strings.HasPrefix(lines[2], "4,1,0,basic,liveness,2,") {
		t.Fatalf("second raw data row = %q, want stable row ordering with seed 2 second", lines[2])
	}
	if !strings.HasPrefix(lines[3], "7,2,1,complete,stress,9,") {
		t.Fatalf("third raw data row = %q, want n=7 row last", lines[3])
	}
}

func TestReportWriteSummaryCSVUsesApprovedColumnsAndStableOrdering(t *testing.T) {
	results := []sim.SummaryResult{
		{
			N: 7, F: 2, B: 1,
			AttackProfile: "complete", NetworkProfile: "stress", Trials: 100,
			SuccessRate: 0.75, MeanThroughput: 13.5, MeanLatencyMs: 82, P95LatencyMs: 110,
			MeanRoundChanges: 1.5, SafetyViolations: 0, LivenessFailures: 25,
		},
		{
			N: 4, F: 1, B: 1,
			AttackProfile: "basic", NetworkProfile: "stress", Trials: 100,
			SuccessRate: 0.9, MeanThroughput: 18, MeanLatencyMs: 60, P95LatencyMs: 90,
			MeanRoundChanges: 0.5, SafetyViolations: 0, LivenessFailures: 10,
		},
		{
			N: 4, F: 1, B: 0,
			AttackProfile: "basic", NetworkProfile: "liveness", Trials: 100,
			SuccessRate: 0.99, MeanThroughput: 20, MeanLatencyMs: 50, P95LatencyMs: 75,
			MeanRoundChanges: 0, SafetyViolations: 0, LivenessFailures: 1,
		},
	}

	var buf bytes.Buffer
	if err := report.WriteSummaryCSV(&buf, results); err != nil {
		t.Fatalf("write summary csv: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("summary csv line count = %d, want 4", len(lines))
	}
	if got, want := lines[0], strings.Join(report.SummaryCSVColumns, ","); got != want {
		t.Fatalf("summary csv header = %q, want %q", got, want)
	}
	for _, wantColumn := range []string{
		"success_rate_variance",
		"success_rate_stddev",
		"throughput_variance",
		"throughput_stddev",
		"latency_variance_ms",
		"latency_stddev_ms",
	} {
		if !strings.Contains(lines[0], wantColumn) {
			t.Fatalf("summary csv header missing %q in %q", wantColumn, lines[0])
		}
	}
	if !strings.HasPrefix(lines[1], "4,1,0,basic,liveness,100,") {
		t.Fatalf("first summary data row = %q, want b=0 row first", lines[1])
	}
	if !strings.HasPrefix(lines[2], "4,1,1,basic,stress,100,") {
		t.Fatalf("second summary data row = %q, want b=1 row second", lines[2])
	}
	if !strings.HasPrefix(lines[3], "7,2,1,complete,stress,100,") {
		t.Fatalf("third summary data row = %q, want n=7 row last", lines[3])
	}
}

func TestWriteRobustnessPlotReadyCSVUsesApprovedColumns(t *testing.T) {
	rows := []sim.SummaryResult{{
		N: 8, F: 2, B: 1,
		AttackProfile: sim.CompleteAttackProfileName,
		NetworkProfile: sim.LivenessProfileName,
		Trials: 100,
		SuccessRate: 0.95,
		MeanThroughput: 12.5,
		MeanLatencyMs: 88,
		P95LatencyMs: 120,
		MeanRoundChanges: 0.8,
		SafetyViolations: 0,
		LivenessFailures: 5,
	}}

	var buf bytes.Buffer
	if err := report.WriteRobustnessPlotReadyCSV(&buf, rows); err != nil {
		t.Fatalf("write plot-ready csv: %v", err)
	}

	got := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if !strings.Contains(got[0], "byzantine_ratio") || !strings.Contains(got[0], "threshold_ratio") || !strings.Contains(got[0], "within_bound") {
		t.Fatalf("missing plot-ready columns: %s", got[0])
	}
	if !strings.Contains(got[1], ",0.125,") {
		t.Fatalf("missing byzantine_ratio 1/8 in row: %s", got[1])
	}
}

func TestWritePaperMetricsSummaryCSV(t *testing.T) {
	rows := []sim.SummaryResult{
		{
			N: 10, F: 3, B: 2,
			AttackProfile: sim.CompleteAttackProfileName,
			NetworkProfile: sim.LivenessProfileName,
			Trials: 100,
			SuccessRate: 0.91,
			SuccessRateVariance: 0.02,
			SuccessRateStddev: 0.1414213562,
			MeanThroughput: 11.5,
			ThroughputVariance: 1.25,
			ThroughputStddev: 1.1180339887,
			MeanLatencyMs: 87,
			LatencyVarianceMs: 16,
			LatencyStddevMs: 4,
		},
		{
			N: 4, F: 1, B: 0,
			AttackProfile: sim.CompleteAttackProfileName,
			NetworkProfile: sim.LivenessProfileName,
			Trials: 100,
			SuccessRate: 1,
			SuccessRateVariance: 0,
			SuccessRateStddev: 0,
			MeanThroughput: 20,
			ThroughputVariance: 0.5,
			ThroughputStddev: 0.7071067812,
			MeanLatencyMs: 50,
			LatencyVarianceMs: 9,
			LatencyStddevMs: 3,
		},
		{
			N: 20, F: 6, B: 6,
			AttackProfile: sim.CompleteAttackProfileName,
			NetworkProfile: sim.LivenessProfileName,
			Trials: 100,
			SuccessRate: 0.78,
			SuccessRateVariance: 0.04,
			SuccessRateStddev: 0.2,
			MeanThroughput: 8.5,
			ThroughputVariance: 2.25,
			ThroughputStddev: 1.5,
			MeanLatencyMs: 130,
			LatencyVarianceMs: 25,
			LatencyStddevMs: 5,
		},
		{
			N: 4, F: 1, B: 1,
			AttackProfile: sim.BasicAttackProfileName,
			NetworkProfile: sim.LivenessProfileName,
			Trials: 100,
			SuccessRate: 0.85,
		},
		{
			N: 7, F: 2, B: 0,
			AttackProfile: sim.CompleteAttackProfileName,
			NetworkProfile: sim.StressProfileName,
			Trials: 100,
			SuccessRate: 0.8,
		},
		{
			N: 7, F: 2, B: 3,
			AttackProfile: sim.CompleteAttackProfileName,
			NetworkProfile: sim.LivenessProfileName,
			Trials: 100,
			SuccessRate: 0,
			SuccessRateVariance: 0,
			SuccessRateStddev: 0,
			MeanThroughput: 0,
			ThroughputVariance: 0,
			ThroughputStddev: 0,
			MeanLatencyMs: 0,
			LatencyVarianceMs: 0,
			LatencyStddevMs: 0,
		},
	}

	var buf bytes.Buffer
	if err := report.WritePaperMetricsSummaryCSV(&buf, rows); err != nil {
		t.Fatalf("write paper metrics summary csv: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("paper metrics summary csv line count = %d, want 3", len(lines))
	}
	if got, want := lines[0], strings.Join(report.PaperMetricsSummaryCSVColumns, ","); got != want {
		t.Fatalf("paper metrics summary csv header = %q, want %q", got, want)
	}
	wantRows := []string{
		"4,1,0,100,1,0,0,20,0.5,0.7071067812,50,9,3",
		"20,6,6,100,0.78,0.04,0.2,8.5,2.25,1.5,130,25,5",
	}
	for i, want := range wantRows {
		if got := lines[i+1]; got != want {
			t.Fatalf("paper metrics summary csv row %d = %q, want %q", i+1, got, want)
		}
	}
}

func TestReportSortHelpersDoNotMutateInputAndReturnDeterministicOrder(t *testing.T) {
	raw := []sim.SingleTrialResult{
		{N: 7, F: 2, B: 1, AttackProfile: "complete", NetworkProfile: "stress", Seed: 9},
		{N: 4, F: 1, B: 0, AttackProfile: "basic", NetworkProfile: "liveness", Seed: 2},
		{N: 4, F: 1, B: 0, AttackProfile: "basic", NetworkProfile: "liveness", Seed: 1},
	}
	rawOriginal := append([]sim.SingleTrialResult(nil), raw...)
	sortedRaw := report.SortRawTrialResults(raw)
	if reflect.DeepEqual(sortedRaw, rawOriginal) {
		t.Fatal("sorted raw results equal original order, want deterministic reordered copy")
	}
	if !reflect.DeepEqual(raw, rawOriginal) {
		t.Fatal("SortRawTrialResults mutated input slice")
	}
	if gotSeeds := []int64{sortedRaw[0].Seed, sortedRaw[1].Seed, sortedRaw[2].Seed}; !reflect.DeepEqual(gotSeeds, []int64{1, 2, 9}) {
		t.Fatalf("sorted raw seeds = %v, want [1 2 9]", gotSeeds)
	}

	summary := []sim.SummaryResult{
		{N: 7, F: 2, B: 1, AttackProfile: "complete", NetworkProfile: "stress"},
		{N: 4, F: 1, B: 1, AttackProfile: "basic", NetworkProfile: "stress"},
		{N: 4, F: 1, B: 0, AttackProfile: "basic", NetworkProfile: "liveness"},
	}
	summaryOriginal := append([]sim.SummaryResult(nil), summary...)
	sortedSummary := report.SortSummaryResults(summary)
	if reflect.DeepEqual(sortedSummary, summaryOriginal) {
		t.Fatal("sorted summary results equal original order, want deterministic reordered copy")
	}
	if !reflect.DeepEqual(summary, summaryOriginal) {
		t.Fatal("SortSummaryResults mutated input slice")
	}
	if gotPairs := [][2]int{{sortedSummary[0].N, sortedSummary[0].B}, {sortedSummary[1].N, sortedSummary[1].B}, {sortedSummary[2].N, sortedSummary[2].B}}; !reflect.DeepEqual(gotPairs, [][2]int{{4, 0}, {4, 1}, {7, 1}}) {
		t.Fatalf("sorted summary pairs = %v, want [[4 0] [4 1] [7 1]]", gotPairs)
	}
}

func TestMarkdownTableStringUsesStableReusableFormatting(t *testing.T) {
	table := report.NewMarkdownTable(
		[]string{"profile", "success_rate"},
		[][]string{{"basic", "0.99"}, {"complete", "0.75"}},
	)

	got := table.String()
	want := strings.Join([]string{
		"| profile  | success_rate |",
		"| -------- | ------------ |",
		"| basic    | 0.99         |",
		"| complete | 0.75         |",
	}, "\n")
	if got != want {
		t.Fatalf("markdown table = %q, want %q", got, want)
	}
}

func TestMarkdownTableEscapesCellContentForReusableOutput(t *testing.T) {
	table := report.NewMarkdownTable(
		[]string{"profile", "notes"},
		[][]string{{"basic|group", "line1\nline2"}},
	)

	got := table.String()
	if strings.Contains(got, "basic|group") {
		t.Fatalf("markdown table = %q, want pipe characters escaped in cell content", got)
	}
	if strings.Contains(got, "line1\nline2") {
		t.Fatalf("markdown table = %q, want newline characters normalized in cell content", got)
	}
}

func TestWriteAnalysisMarkdownIncludesTheoryBoundaryAndInterpretation(t *testing.T) {
	results := []sim.SummaryResult{
		{
			N: 4, F: 1, B: 0,
			AttackProfile: "basic", NetworkProfile: "liveness", Trials: 100,
			SuccessRate: 1.0, MeanThroughput: 22.5, MeanLatencyMs: 40, P95LatencyMs: 60,
			MeanRoundChanges: 0.1, SafetyViolations: 0, LivenessFailures: 0,
		},
		{
			N: 4, F: 1, B: 1,
			AttackProfile: "basic", NetworkProfile: "liveness", Trials: 100,
			SuccessRate: 0.92, MeanThroughput: 17.0, MeanLatencyMs: 55, P95LatencyMs: 85,
			MeanRoundChanges: 0.8, SafetyViolations: 0, LivenessFailures: 8,
		},
		{
			N: 4, F: 1, B: 2,
			AttackProfile: "basic", NetworkProfile: "liveness", Trials: 100,
			SuccessRate: 0.25, MeanThroughput: 4.5, MeanLatencyMs: 130, P95LatencyMs: 200,
			MeanRoundChanges: 3.4, SafetyViolations: 2, LivenessFailures: 75,
		},
	}

	var buf bytes.Buffer
	if err := report.WriteAnalysisMarkdown(&buf, results); err != nil {
		t.Fatalf("write analysis markdown: %v", err)
	}

	got := buf.String()
	for _, want := range []string{
		"# QBFT Analysis",
		"n >= 3f + 1",
		"b <= f",
		"b = f + 1",
		"Success rate staying high",
		"Throughput falling",
		"Latency rising",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("analysis markdown missing %q in output:\n%s", want, got)
		}
	}
}

func TestWriteAnalysisMarkdownUsesRowLocalHealthyInterpretation(t *testing.T) {
	results := []sim.SummaryResult{
		{
			N: 4, F: 1, B: 0,
			AttackProfile: "basic", NetworkProfile: "liveness", Trials: 100,
			SuccessRate: 0.99, MeanThroughput: 22.5, MeanLatencyMs: 40, P95LatencyMs: 60,
			MeanRoundChanges: 0.1, SafetyViolations: 0, LivenessFailures: 0,
		},
	}

	var buf bytes.Buffer
	if err := report.WriteAnalysisMarkdown(&buf, results); err != nil {
		t.Fatalf("write analysis markdown: %v", err)
	}

	got := buf.String()
	want := "Success rate staying high, Coordination overhead limited, Latency tail controlled"
	if !strings.Contains(got, want) {
		t.Fatalf("analysis markdown missing %q in output:\n%s", want, got)
	}
}

func TestWriteAnalysisMarkdownEmbedsPlotReadySummaryTables(t *testing.T) {
	results := []sim.SummaryResult{
		{
			N: 7, F: 2, B: 1,
			AttackProfile: "basic", NetworkProfile: "liveness", Trials: 100,
			SuccessRate: 0.95, MeanThroughput: 18.25, MeanLatencyMs: 51.5, P95LatencyMs: 79.75,
			MeanRoundChanges: 0.5, SafetyViolations: 0, LivenessFailures: 5,
		},
		{
			N: 4, F: 1, B: 0,
			AttackProfile: "basic", NetworkProfile: "stress", Trials: 100,
			SuccessRate: 0.88, MeanThroughput: 12.5, MeanLatencyMs: 85.25, P95LatencyMs: 140.5,
			MeanRoundChanges: 1.25, SafetyViolations: 0, LivenessFailures: 12,
		},
	}

	var buf bytes.Buffer
	if err := report.WriteAnalysisMarkdown(&buf, results); err != nil {
		t.Fatalf("write analysis markdown: %v", err)
	}

	got := buf.String()
	for _, want := range []string{
		"## Plot-ready summary tables",
		"### Summary by configuration",
		"attack_profile",
		"network_profile",
		"mean_round_changes",
		"liveness_failures",
		"| 4   | 1   | 0   | basic          | stress          | 100    | 0.88         | 12.50           | 85.25           | 140.50         | 1.25               | 0                 | 12                |",
		"| 7   | 2   | 1   | basic          | liveness        | 100    | 0.95         | 18.25           | 51.50           | 79.75          | 0.50               | 0                 | 5                 |",
		"within bound (b <= f)",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("analysis markdown missing %q in output:\n%s", want, got)
		}
	}
}

func TestWriteRobustnessAnalysisMarkdownIncludesTheoryAndBoundary(t *testing.T) {
	rows := []sim.SummaryResult{
		{
			N: 20, F: 6, B: 6,
			AttackProfile: sim.CompleteAttackProfileName,
			NetworkProfile: sim.LivenessProfileName,
			Trials: 100,
			SuccessRate: 0.84,
			MeanThroughput: 4.8,
			MeanLatencyMs: 210,
		},
		{
			N: 24, F: 7, B: 8,
			AttackProfile: sim.CompleteAttackProfileName,
			NetworkProfile: sim.LivenessProfileName,
			Trials: 100,
			SuccessRate: 0.11,
			MeanThroughput: 1.2,
			MeanLatencyMs: 480,
		},
		{
			N: 16, F: 5, B: 5,
			AttackProfile: sim.CompleteAttackProfileName,
			NetworkProfile: sim.SafetyProfileName,
			Trials: 100,
			SuccessRate: 0.99,
			MeanThroughput: 9.9,
			MeanLatencyMs: 90,
		},
		{
			N: 12, F: 3, B: 3,
			AttackProfile: sim.BasicAttackProfileName,
			NetworkProfile: sim.LivenessProfileName,
			Trials: 100,
			SuccessRate: 0.91,
			MeanThroughput: 8.5,
			MeanLatencyMs: 130,
		},
	}

	var buf bytes.Buffer
	if err := report.WriteRobustnessAnalysisMarkdown(&buf, rows); err != nil {
		t.Fatalf("write robustness markdown: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		"n >= 3f + 1",
		"quorum = n - f",
		"b <= f",
		"b = f + 1",
		"n = 20, 24",
		"| 20  | 6   | 6   | 0.30            | within bound (b <= f)    | 0.84         | 4.80            | 210.00          |",
		"| 24  | 7   | 8   | 0.33            | beyond bound (b = f + 1) | 0.11         | 1.20            | 480.00          |",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in output:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{
		"| 16 | 5 | 5 |",
		"| 12 | 3 | 3 |",
	} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("unexpected filtered-out row %q in output:\n%s", unwanted, out)
		}
	}
}

func TestWriteRobustnessTheoryLaTeXIncludesStandaloneEnglishTheory(t *testing.T) {
	rows := []sim.SummaryResult{
		{
			N: 20, F: 6, B: 6,
			AttackProfile: sim.CompleteAttackProfileName,
			NetworkProfile: sim.LivenessProfileName,
			Trials: 100,
			SuccessRate: 0.84,
			MeanThroughput: 4.8,
			MeanLatencyMs: 210,
		},
		{
			N: 24, F: 7, B: 8,
			AttackProfile: sim.CompleteAttackProfileName,
			NetworkProfile: sim.LivenessProfileName,
			Trials: 100,
			SuccessRate: 0.11,
			MeanThroughput: 1.2,
			MeanLatencyMs: 480,
		},
	}

	var buf bytes.Buffer
	if err := report.WriteRobustnessTheoryLaTeX(&buf, rows); err != nil {
		t.Fatalf("write robustness theory latex: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		"\\documentclass",
		"\\begin{document}",
		"n \\geq 3f + 1",
		"quorum = n - f",
		"n = 20, 24",
		"complete_attack_group",
		"liveness_profile",
		"\\begin{thebibliography}",
		"The Byzantine Generals Problem",
		"Consensus in the Presence of Partial Synchrony",
		"Practical Byzantine Fault Tolerance",
		"\\end{document}",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in output:\n%s", want, out)
		}
	}
}

func TestWritePaperTheorySectionLaTeX(t *testing.T) {
	rows := []sim.SummaryResult{
		{
			N: 20, F: 6, B: 6,
			AttackProfile: sim.CompleteAttackProfileName,
			NetworkProfile: sim.LivenessProfileName,
			Trials: 100,
			SuccessRate: 0.84,
			MeanThroughput: 4.8,
			MeanLatencyMs: 210,
		},
		{
			N: 24, F: 7, B: 8,
			AttackProfile: sim.CompleteAttackProfileName,
			NetworkProfile: sim.LivenessProfileName,
			Trials: 100,
			SuccessRate: 0.11,
			MeanThroughput: 1.2,
			MeanLatencyMs: 480,
		},
		{
			N: 16, F: 5, B: 5,
			AttackProfile: sim.CompleteAttackProfileName,
			NetworkProfile: sim.SafetyProfileName,
			Trials: 100,
			SuccessRate: 0.99,
			MeanThroughput: 9.9,
			MeanLatencyMs: 90,
		},
	}

	var buf bytes.Buffer
	if err := report.WritePaperTheorySectionLaTeX(&buf, rows); err != nil {
		t.Fatalf("write paper theory section latex: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		"\\section{QBFT Robustness Theory}",
		"f = \\lfloor (n - 1)/3 \\rfloor",
		"n \\geq 3f + 1",
		"quorum = n - f",
		"b <= f",
		"b > f",
		"throughput drops",
		"latency rises",
		"complete_attack_group",
		"liveness_profile",
		"n = 20, 24",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in output:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"\\documentclass", "\\begin{document}", "\\end{document}", "n = 16"} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("unexpected %q in fragment output:\n%s", unwanted, out)
		}
	}
}

func TestRunRobustnessPlotExperimentToDirWritesDedicatedOutputs(t *testing.T) {
	dir := t.TempDir()
	output, err := export.RunRobustnessPlotExperimentToDir(dir)
	if err != nil {
		t.Fatalf("run robustness export: %v", err)
	}

	if output.PlotReadyCSVPath != filepath.Join(dir, "robustness_plot_ready.csv") {
		t.Fatalf("plot-ready csv path = %q, want %q", output.PlotReadyCSVPath, filepath.Join(dir, "robustness_plot_ready.csv"))
	}
	if output.SummaryCSVPath != filepath.Join(dir, "robustness_summary.csv") {
		t.Fatalf("summary csv path = %q, want %q", output.SummaryCSVPath, filepath.Join(dir, "robustness_summary.csv"))
	}
	if output.RawCSVPath != filepath.Join(dir, "robustness_raw.csv") {
		t.Fatalf("raw csv path = %q, want %q", output.RawCSVPath, filepath.Join(dir, "robustness_raw.csv"))
	}
	if output.AnalysisMarkdownPath != filepath.Join(dir, "robustness_analysis.md") {
		t.Fatalf("analysis markdown path = %q, want %q", output.AnalysisMarkdownPath, filepath.Join(dir, "robustness_analysis.md"))
	}
	if output.TheoryLaTeXPath != filepath.Join(dir, "robustness_theory.tex") {
		t.Fatalf("theory latex path = %q, want %q", output.TheoryLaTeXPath, filepath.Join(dir, "robustness_theory.tex"))
	}
	if output.PaperMetricsSummaryCSVPath != filepath.Join(dir, "paper_metrics_summary.csv") {
		t.Fatalf("paper metrics summary csv path = %q, want %q", output.PaperMetricsSummaryCSVPath, filepath.Join(dir, "paper_metrics_summary.csv"))
	}
	if output.PaperTheorySectionLaTeXPath != filepath.Join(dir, "paper_theory_section.tex") {
		t.Fatalf("paper theory section latex path = %q, want %q", output.PaperTheorySectionLaTeXPath, filepath.Join(dir, "paper_theory_section.tex"))
	}

	for _, path := range []string{
		output.PlotReadyCSVPath,
		output.SummaryCSVPath,
		output.RawCSVPath,
		output.AnalysisMarkdownPath,
		output.TheoryLaTeXPath,
		output.PaperMetricsSummaryCSVPath,
		output.PaperTheorySectionLaTeXPath,
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing output %q: %v", path, err)
		}
	}

	_, summaryResults := runRobustnessExperimentOnce(t)

	var wantPaperMetrics bytes.Buffer
	if err := report.WritePaperMetricsSummaryCSV(&wantPaperMetrics, summaryResults); err != nil {
		t.Fatalf("write paper metrics summary csv: %v", err)
	}
	paperMetricsBytes, err := os.ReadFile(output.PaperMetricsSummaryCSVPath)
	if err != nil {
		t.Fatalf("read paper metrics summary csv: %v", err)
	}
	if string(paperMetricsBytes) != wantPaperMetrics.String() {
		t.Fatalf("paper metrics summary csv mismatch\nwant:\n%s\n\ngot:\n%s", wantPaperMetrics.String(), string(paperMetricsBytes))
	}

	var wantPaperTheory bytes.Buffer
	if err := report.WritePaperTheorySectionLaTeX(&wantPaperTheory, summaryResults); err != nil {
		t.Fatalf("write paper theory section latex: %v", err)
	}
	paperTheoryBytes, err := os.ReadFile(output.PaperTheorySectionLaTeXPath)
	if err != nil {
		t.Fatalf("read paper theory section latex: %v", err)
	}
	if string(paperTheoryBytes) != wantPaperTheory.String() {
		t.Fatalf("paper theory section latex mismatch\nwant:\n%s\n\ngot:\n%s", wantPaperTheory.String(), string(paperTheoryBytes))
	}
}

func TestDefaultRunExperimentStillCoversOriginalValidatorMatrix(t *testing.T) {
	_, summary := runExperimentOnce(t)
	seenN := map[int]struct{}{}
	for _, row := range summary {
		seenN[row.N] = struct{}{}
	}
	want := []int{4, 7, 10, 13, 16}
	if len(seenN) != len(want) {
		t.Fatalf("default matrix changed: %v", seenN)
	}
	for _, n := range want {
		if _, ok := seenN[n]; !ok {
			t.Fatalf("missing default n=%d", n)
		}
	}
}

func TestQBFTPlotDataCLIUsesDefaultPlotsDirectory(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join(".."))
	tmpRoot := t.TempDir()
	workDir := filepath.Join(tmpRoot, "workspace")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir work dir: %v", err)
	}

	goBinary := filepath.Join(runtime.GOROOT(), "bin", "go")
	binaryPath := filepath.Join(tmpRoot, "qbftplotdata.exe")
	buildCmd := exec.Command(goBinary, "build", "-o", binaryPath, "./cmd/qbftplotdata")
	buildCmd.Dir = repoRoot
	var buildStdout bytes.Buffer
	var buildStderr bytes.Buffer
	buildCmd.Stdout = &buildStdout
	buildCmd.Stderr = &buildStderr
	if err := buildCmd.Run(); err != nil {
		t.Fatalf("go build qbftplotdata: %v\nstdout:\n%s\nstderr:\n%s", err, buildStdout.String(), buildStderr.String())
	}

	cmd := exec.Command(binaryPath)
	cmd.Dir = workDir
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		t.Fatalf("run qbftplotdata binary: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}

	combined := stdout.String() + stderr.String()
	outputDir := filepath.Join(workDir, "outputs", "experiments", "plots")
	for _, path := range []string{
		filepath.Join(outputDir, "robustness_plot_ready.csv"),
		filepath.Join(outputDir, "robustness_summary.csv"),
		filepath.Join(outputDir, "robustness_raw.csv"),
		filepath.Join(outputDir, "robustness_analysis.md"),
		filepath.Join(outputDir, "robustness_theory.tex"),
		filepath.Join(outputDir, "paper_metrics_summary.csv"),
		filepath.Join(outputDir, "paper_theory_section.tex"),
	} {
		if _, statErr := os.Stat(path); statErr != nil {
			t.Fatalf("expected output %q to exist: %v", path, statErr)
		}
		if !strings.Contains(combined, path) {
			t.Fatalf("cli output missing path %q in output:\n%s", path, combined)
		}
	}
	if !strings.Contains(combined, "Robustness plot data completed successfully") {
		t.Fatalf("cli output missing success message, got:\n%s", combined)
	}
}

func TestPaperPackageContract(t *testing.T) {
	_, summaryResults := runRobustnessExperimentOnce(t)

	allowedN := map[int]struct{}{4: {}, 8: {}, 12: {}, 16: {}, 20: {}, 24: {}}
	paperRows := 0
	hasN20 := false
	for _, result := range summaryResults {
		if result.Trials != 100 {
			t.Fatalf("summary row trials = %d for n=%d b=%d, want 100", result.Trials, result.N, result.B)
		}
		if result.N == 20 {
			hasN20 = true
		}
		if result.AttackProfile != sim.CompleteAttackProfileName || result.NetworkProfile != sim.LivenessProfileName {
			t.Fatalf("unexpected paper slice profile for n=%d b=%d: attack=%q network=%q", result.N, result.B, result.AttackProfile, result.NetworkProfile)
		}
		if _, ok := allowedN[result.N]; !ok {
			t.Fatalf("unexpected paper slice n=%d", result.N)
		}
		paperRows++
	}
	if !hasN20 {
		t.Fatal("paper slice missing n=20")
	}
	if paperRows != 36 {
		t.Fatalf("paper slice row count = %d, want 36", paperRows)
	}

	dir := t.TempDir()
	output, err := export.RunRobustnessPlotExperimentToDir(dir)
	if err != nil {
		t.Fatalf("run robustness export: %v", err)
	}

	paperMetricsBytes, err := os.ReadFile(output.PaperMetricsSummaryCSVPath)
	if err != nil {
		t.Fatalf("read paper metrics summary csv: %v", err)
	}
	paperMetricsLines := strings.Split(strings.TrimSpace(string(paperMetricsBytes)), "\n")
	if len(paperMetricsLines) != 37 {
		t.Fatalf("paper metrics summary line count = %d, want 37", len(paperMetricsLines))
	}
	if got, want := paperMetricsLines[0], strings.Join(report.PaperMetricsSummaryCSVColumns, ","); got != want {
		t.Fatalf("paper metrics summary header = %q, want %q", got, want)
	}
	for i, line := range paperMetricsLines[1:] {
		fields := strings.Split(line, ",")
		if len(fields) != len(report.PaperMetricsSummaryCSVColumns) {
			t.Fatalf("paper metrics row %d column count = %d, want %d", i+1, len(fields), len(report.PaperMetricsSummaryCSVColumns))
		}
		if fields[3] != "100" {
			t.Fatalf("paper metrics row %d trials = %q, want 100", i+1, fields[3])
		}
		n, err := strconv.Atoi(fields[0])
		if err != nil {
			t.Fatalf("parse paper metrics row %d n %q: %v", i+1, fields[0], err)
		}
		if _, ok := allowedN[n]; !ok {
			t.Fatalf("paper metrics row %d unexpected n=%q", i+1, fields[0])
		}
	}
	if !strings.Contains(string(paperMetricsBytes), "\n20,") {
		t.Fatalf("paper metrics summary missing n=20 rows:\n%s", string(paperMetricsBytes))
	}

	for _, fileCheck := range []struct {
		name        string
		path        string
		mustContain []string
	}{
		{
			name:        "robustness summary",
			path:        output.SummaryCSVPath,
			mustContain: []string{"n,f,b,attack_profile,network_profile,trials", "\n20,"},
		},
		{
			name:        "robustness raw",
			path:        output.RawCSVPath,
			mustContain: []string{"n,f,b,attack_profile,network_profile,seed", "\n20,"},
		},
		{
			name:        "robustness plot-ready",
			path:        output.PlotReadyCSVPath,
			mustContain: []string{"byzantine_ratio", "\n20,"},
		},
		{
			name:        "robustness analysis",
			path:        output.AnalysisMarkdownPath,
			mustContain: []string{"n = 4, 8, 12, 16, 20, 24", "| 20  |"},
		},
		{
			name:        "standalone theory",
			path:        output.TheoryLaTeXPath,
			mustContain: []string{"\\documentclass", "n = 4, 8, 12, 16, 20, 24"},
		},
	} {
		contents, err := os.ReadFile(fileCheck.path)
		if err != nil {
			t.Fatalf("read %s output: %v", fileCheck.name, err)
		}
		for _, want := range fileCheck.mustContain {
			if !strings.Contains(string(contents), want) {
				t.Fatalf("%s output missing %q:\n%s", fileCheck.name, want, string(contents))
			}
		}
	}
}
