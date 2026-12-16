// Package cli contains the quotasim command-line interface.
package cli

import (
	"github.com/spf13/cobra"
)

const rootLong = `Simulate your AI plan before you pay for it.

quotasim is a local-first CLI that simulates an AI usage workload against
subscription plans and pay-as-you-go pricing.

v0.1 covers:
  - Plans: OpenCode Go, OpenCode Go Plus, OpenCode Console (PAYG)
  - 31 Go chat models (decision/embedding models excluded)
  - Single quality source: Artificial Analysis Coding Agent Index v2.1
  - Local embedded catalog snapshot (no runtime network access)

Not answered in v0.1 (deferred to v0.2):
  - Ollama (Ollama Pro/Max, dollar pool, off-peak)
  - Annual / multi-month billing terms (年付)
  - payg overflow / fallback beyond subscription limits
  - Go Teams / seats (Go Teams 席位)
  - Multi-source quality (多源质量; BenchLM, vendor/user evidence)
  - catalog-sync / live drift updates

Quality evidence:
  - This repository does not distribute third-party quality data and
    does not ship any quality scores.
  - Supply your own local quality.yaml (default
    ~/.config/quotasim/quality.yaml or --quality FILE).
  - If it is missing, all models are unrated with a warning;
    use --allow-unrated to include unrated models.
`

// NewRootCmd builds the root cobra command for quotasim.
func NewRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "quotasim",
		Short:         "Simulate your AI plan before you pay for it.",
		Long:          rootLong,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newInitCmd())
	cmd.AddCommand(newCompareCmd(defaultCompareDeps()))
	cmd.AddCommand(newRankCmd(defaultRankDeps()))
	return cmd
}

// Execute runs the root command.
func Execute() error {
	return NewRootCmd().Execute()
}
