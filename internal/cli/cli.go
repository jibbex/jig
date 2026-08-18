// Package cli wires cobra commands. No business logic lives here.
package cli

import (
	"encoding/json"
	"fmt"

	"github.com/jibbex/jig/internal/buildinfo"
	"github.com/jibbex/jig/internal/doctor"
	"github.com/spf13/cobra"
)

var jsonOutput bool

// ExitError requests a specific process exit status without printing
// anything further. Commands that have already reported their own
// findings — doctor, model verify — return it so that cobra's error
// path stays intact and deferred cleanup still runs.
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

// NewRootCommand creates the root cobra command with all subcommands.
func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "jig",
		Short: "jig — context packs and verdicts for coding agents",
		Long: `jig serves agents; it does not act as one.

It produces context packs (structured, provenance-carrying bundles of code,
dependencies, specs and decisions relevant to one task) and verdicts
(machine-checked results from deterministic gates).

jig never calls a cloud model API. It holds no API keys and has no egress
to model providers. Claude Code and Qwen Code call it, not the reverse.
jig never edits consumer source code. Agents write code; jig reads it and
judges it.`,
		Version: buildinfo.Get().String(),
		// Errors are reported once, by main, so cobra stays quiet.
		SilenceErrors: true,
		// Cobra validates flags and arguments before this hook runs,
		// so usage is still printed for those — where it helps — but
		// suppressed for runtime failures, where the usage block only
		// buries the actual message.
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			return nil
		},
	}

	root.PersistentFlags().BoolVar(&jsonOutput, "json", false, "output as JSON for agent consumption")

	root.AddCommand(newDoctorCommand())
	root.AddCommand(newToolchainCommand())
	root.AddCommand(newLlamaCommand())
	root.AddCommand(newModelCommand())
	root.AddCommand(newServiceCommand())
	root.AddCommand(newBenchmarkCommand())
	root.AddCommand(newIndexCommand())
	root.AddCommand(newProjectCommand())
	root.AddCommand(newPromptCommand())
	root.AddCommand(newVersionCommand())

	return root
}

func newDoctorCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Run tri-state diagnostics across all planes",
		Long: `Runs diagnostic checks across host, services, and knowledge planes.

Each check returns one of: ok, warn, or fail. Use --json for machine-readable
output suitable for agent consumption.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			report := doctor.Run()

			if jsonOutput {
				out, err := json.MarshalIndent(report, "", "  ")
				if err != nil {
					return fmt.Errorf("marshal report: %w", err)
				}
				fmt.Println(string(out))
			} else {
				printHumanReport(report)
			}

			if report.Summary.Fail > 0 {
				return &ExitError{Code: 1}
			}
			return nil
		},
	}
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print jig version",
		RunE: func(cmd *cobra.Command, args []string) error {
			info := buildinfo.Get()

			if jsonOutput {
				out, err := json.MarshalIndent(struct {
					buildinfo.Info
					Platform string `json:"platform"`
				}{info, doctor.Platform()}, "", "  ")
				if err != nil {
					return err
				}
				fmt.Println(string(out))
			} else {
				fmt.Printf("jig %s (%s)\n", info, doctor.Platform())
			}
			return nil
		},
	}
}

func printHumanReport(r doctor.Report) {
	// Group by plane
	planes := make(map[string][]doctor.Check)
	for _, c := range r.Checks {
		planes[c.Plane] = append(planes[c.Plane], c)
	}

	planeOrder := []string{"host", "services", "knowledge", "evidence", "workflow"}
	for _, plane := range planeOrder {
		checks, ok := planes[plane]
		if !ok {
			continue
		}
		fmt.Printf("\n[%s]\n", plane)
		for _, c := range checks {
			symbol := "✓"
			switch c.Status {
			case doctor.StatusWarn:
				symbol = "⚠"
			case doctor.StatusFail:
				symbol = "✗"
			}
			fmt.Printf("  %s %-20s %s\n", symbol, c.Name, c.Message)
			for k, v := range c.Detail {
				fmt.Printf("      %-12s %s\n", k+":", v)
			}
		}
	}

	fmt.Printf("\n--- summary: %d ok, %d warn, %d fail ---\n",
		r.Summary.OK, r.Summary.Warn, r.Summary.Fail)
}
