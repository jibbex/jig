package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jibbex/jig/internal/bench"
	"github.com/jibbex/jig/internal/config/xdgpath"
	"github.com/spf13/cobra"
)

func newBenchmarkCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "benchmark",
		Short: "Run and compare benchmarks",
		Long: `Empirically measures models and configurations on this machine.
Results are appended as JSONL and never overwritten, so history is
preserved for comparison.`,
	}

	cmd.AddCommand(newBenchmarkSystemCommand())
	cmd.AddCommand(newBenchmarkListCommand())

	return cmd
}

// suitesDir locates the benchmark suite definitions: the checkout's
// benchmarks/suites, or the config directory for an installed jig.
func suitesDir() (string, error) {
	if root, ok := findRepoRoot(); ok {
		p := filepath.Join(root, "benchmarks", "suites")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	installed := xdgpath.SuitesDir()
	if _, err := os.Stat(installed); err == nil {
		return installed, nil
	}
	return "", fmt.Errorf("no benchmark suites found — looked in benchmarks/suites and %s", installed)
}

func newBenchmarkSystemCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "system",
		Short: "Capture the system fingerprint",
		RunE: func(cmd *cobra.Command, args []string) error {
			fp := bench.CaptureSystem()
			if jsonOutput {
				out, _ := json.MarshalIndent(fp, "", "  ")
				fmt.Println(string(out))
			} else {
				printSystem(fp)
			}
			return nil
		},
	}
}

func newBenchmarkListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List available benchmark suites",
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := suitesDir()
			if err != nil {
				return err
			}
			suites, err := bench.LoadSuites(dir)
			if err != nil {
				return err
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(suites, "", "  ")
				fmt.Println(string(out))
			} else {
				for _, s := range suites {
					fmt.Printf("%-12s %-6s %s\n", s.Name, s.Kind, s.Summary)
				}
			}
			return nil
		},
	}
}

func printSystem(fp bench.SystemFingerprint) {
	fmt.Printf("os:        %s\n", fp.OS)
	fmt.Printf("cpu:       %s\n", fp.CPU)
	fmt.Printf("gpu:       %s\n", fp.GPU)
	if len(fp.Devices) > 0 {
		fmt.Println("devices:")
		for _, d := range fp.Devices {
			fmt.Printf("  %s\n", d)
		}
	}
	fmt.Printf("llama.cpp: %s (%s)\n", fp.LlamaCppTag, fp.LlamaCppRev)
	fmt.Printf("compiler:  %s\n", fp.Compiler)
	fmt.Printf("jig:       %s\n", fp.Jig)
}
