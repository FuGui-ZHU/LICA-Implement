package main

import (
	"fmt"
	"os"
	"path/filepath"

	"qbftsim/internal/export"
)

func main() {
	outputDir, err := filepath.Abs(filepath.Join("outputs", "experiments"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to resolve output directory: %v\n", err)
		os.Exit(1)
	}
	result, err := export.RunDefaultExperimentToDir(outputDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to run default experiment: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Experiment completed successfully. Outputs written to:\n- %s\n- %s\n- %s\n", result.RawCSVPath, result.SummaryCSVPath, result.AnalysisMarkdownPath)
}
