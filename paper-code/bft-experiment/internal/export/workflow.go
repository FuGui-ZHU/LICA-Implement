package export

import (
	"fmt"
	"os"
	"path/filepath"

	"qbftsim/internal/report"
	"qbftsim/internal/sim"
)

type ExperimentOutput struct {
	OutputDir            string
	RawCSVPath           string
	SummaryCSVPath       string
	AnalysisMarkdownPath string
}

type RobustnessPlotExperimentOutput struct {
	OutputDir                  string
	PlotReadyCSVPath           string
	SummaryCSVPath             string
	RawCSVPath                 string
	AnalysisMarkdownPath       string
	TheoryLaTeXPath            string
	PaperMetricsSummaryCSVPath string
	PaperTheorySectionLaTeXPath string
}

func RunDefaultExperimentToDir(dir string) (ExperimentOutput, error) {
	if dir == "" {
		return ExperimentOutput{}, fmt.Errorf("output directory is empty")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ExperimentOutput{}, fmt.Errorf("create output directory: %w", err)
	}

	rawResults, summaryResults, err := sim.NewRunner(sim.DefaultScenario()).RunExperiment()
	if err != nil {
		return ExperimentOutput{}, fmt.Errorf("run default experiment: %w", err)
	}

	output := ExperimentOutput{
		OutputDir:            dir,
		RawCSVPath:           filepath.Join(dir, "raw.csv"),
		SummaryCSVPath:       filepath.Join(dir, "summary.csv"),
		AnalysisMarkdownPath: filepath.Join(dir, "analysis.md"),
	}
	if err := writeOutputFile(output.RawCSVPath, func(file *os.File) error {
		return report.WriteRawTrialCSV(file, rawResults)
	}); err != nil {
		return ExperimentOutput{}, err
	}
	if err := writeOutputFile(output.SummaryCSVPath, func(file *os.File) error {
		return report.WriteSummaryCSV(file, summaryResults)
	}); err != nil {
		return ExperimentOutput{}, err
	}
	if err := writeOutputFile(output.AnalysisMarkdownPath, func(file *os.File) error {
		return report.WriteAnalysisMarkdown(file, summaryResults)
	}); err != nil {
		return ExperimentOutput{}, err
	}
	return output, nil
}

func RunRobustnessPlotExperimentToDir(dir string) (RobustnessPlotExperimentOutput, error) {
	if dir == "" {
		return RobustnessPlotExperimentOutput{}, fmt.Errorf("output directory is empty")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return RobustnessPlotExperimentOutput{}, fmt.Errorf("create output directory: %w", err)
	}

	rawResults, summaryResults, err := sim.NewRunner(sim.DefaultScenario()).RunRobustnessPlotExperiment()
	if err != nil {
		return RobustnessPlotExperimentOutput{}, fmt.Errorf("run robustness plot experiment: %w", err)
	}

	output := RobustnessPlotExperimentOutput{
		OutputDir:                   dir,
		PlotReadyCSVPath:            filepath.Join(dir, "robustness_plot_ready.csv"),
		SummaryCSVPath:              filepath.Join(dir, "robustness_summary.csv"),
		RawCSVPath:                  filepath.Join(dir, "robustness_raw.csv"),
		AnalysisMarkdownPath:        filepath.Join(dir, "robustness_analysis.md"),
		TheoryLaTeXPath:             filepath.Join(dir, "robustness_theory.tex"),
		PaperMetricsSummaryCSVPath:  filepath.Join(dir, "paper_metrics_summary.csv"),
		PaperTheorySectionLaTeXPath: filepath.Join(dir, "paper_theory_section.tex"),
	}
	if err := writeOutputFile(output.PlotReadyCSVPath, func(file *os.File) error {
		return report.WriteRobustnessPlotReadyCSV(file, summaryResults)
	}); err != nil {
		return RobustnessPlotExperimentOutput{}, err
	}
	if err := writeOutputFile(output.SummaryCSVPath, func(file *os.File) error {
		return report.WriteSummaryCSV(file, summaryResults)
	}); err != nil {
		return RobustnessPlotExperimentOutput{}, err
	}
	if err := writeOutputFile(output.RawCSVPath, func(file *os.File) error {
		return report.WriteRawTrialCSV(file, rawResults)
	}); err != nil {
		return RobustnessPlotExperimentOutput{}, err
	}
	if err := writeOutputFile(output.AnalysisMarkdownPath, func(file *os.File) error {
		return report.WriteRobustnessAnalysisMarkdown(file, summaryResults)
	}); err != nil {
		return RobustnessPlotExperimentOutput{}, err
	}
	if err := writeOutputFile(output.TheoryLaTeXPath, func(file *os.File) error {
		return report.WriteRobustnessTheoryLaTeX(file, summaryResults)
	}); err != nil {
		return RobustnessPlotExperimentOutput{}, err
	}
	if err := writeOutputFile(output.PaperMetricsSummaryCSVPath, func(file *os.File) error {
		return report.WritePaperMetricsSummaryCSV(file, summaryResults)
	}); err != nil {
		return RobustnessPlotExperimentOutput{}, err
	}
	if err := writeOutputFile(output.PaperTheorySectionLaTeXPath, func(file *os.File) error {
		return report.WritePaperTheorySectionLaTeX(file, summaryResults)
	}); err != nil {
		return RobustnessPlotExperimentOutput{}, err
	}
	return output, nil
}

func writeOutputFile(path string, write func(*os.File) error) (err error) {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create output file %q: %w", path, err)
	}
	defer func() {
		if closeErr := file.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close output file %q: %w", path, closeErr)
		}
	}()
	if err := write(file); err != nil {
		return err
	}
	return nil
}
