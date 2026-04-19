package main

import (
	"fmt"
	"os"
	"path/filepath"

	"qbftsim/internal/export"
)

func main() {
	outputDir, err := filepath.Abs(filepath.Join("outputs", "experiments", "plots"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to resolve output directory: %v\n", err)
		os.Exit(1)
	}
	result, err := export.RunRobustnessPlotExperimentToDir(outputDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to run robustness plot experiment: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Robustness plot data completed successfully. Outputs written to:\n- %s\n- %s\n- %s\n- %s\n- %s\n- %s\n- %s\n", result.PlotReadyCSVPath, result.SummaryCSVPath, result.RawCSVPath, result.AnalysisMarkdownPath, result.TheoryLaTeXPath, result.PaperMetricsSummaryCSVPath, result.PaperTheorySectionLaTeXPath)
}
