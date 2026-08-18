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
	var embedURL, qdrantURL string

	cmd := &cobra.Command{
		Use:   "benchmark",
		Short: "Run and compare benchmarks",
		Long: `Empirically measures models and configurations on this machine.
Results are appended as JSONL and never overwritten, so history is
preserved for comparison.`,
	}

	cmd.PersistentFlags().StringVar(&embedURL, "embed-url", "http://127.0.0.1:8080", "embedding server URL")
	cmd.PersistentFlags().StringVar(&qdrantURL, "qdrant-url", "http://127.0.0.1:6333", "Qdrant URL")

	cmd.AddCommand(newBenchmarkSystemCommand())
	cmd.AddCommand(newBenchmarkListCommand())
	cmd.AddCommand(newBenchmarkRunCommand(&embedURL, &qdrantURL))
	cmd.AddCommand(newBenchmarkResultsCommand())
	cmd.AddCommand(newBenchmarkCompareCommand())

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

func loadSuitesCLI() ([]bench.Suite, error) {
	dir, err := suitesDir()
	if err != nil {
		return nil, err
	}
	return bench.LoadSuites(dir)
}

// benchRegistry assembles the runners for every implemented kind. The
// llm runner needs the model registry, which is resolved here in cli
// and injected so the bench package stays free of cli path concerns.
func benchRegistry(embedURL, qdrantURL string) *bench.Registry {
	r := bench.NewRegistry()
	r.Register(bench.KindSystem, bench.SystemRunner{})
	r.Register(bench.KindLLM, bench.NewLlamaBenchRunner(resolveModelPath))
	r.Register(bench.KindEmbed, bench.NewEmbedRunner(embedURL))
	r.Register(bench.KindRAG, bench.NewRAGRunner(embedURL, qdrantURL))
	return r
}

// resolveModelPath maps a logical model name to its installed file.
func resolveModelPath(name string) (string, error) {
	reg, _, err := loadRegistry()
	if err != nil {
		return "", err
	}
	entry, ok := reg.Lookup(name)
	if !ok {
		return "", fmt.Errorf("model %q not in registry", name)
	}
	if !entry.Exists() {
		return "", fmt.Errorf("model %q not installed — run: jig model import %s <path>", name, name)
	}
	return entry.ResolvePath(), nil
}

func newBenchmarkRunCommand(embedURL, qdrantURL *string) *cobra.Command {
	return &cobra.Command{
		Use:   "run <suite>",
		Short: "Run a benchmark suite",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			suites, err := loadSuitesCLI()
			if err != nil {
				return err
			}

			var suite *bench.Suite
			for i := range suites {
				if suites[i].Name == args[0] {
					suite = &suites[i]
					break
				}
			}
			if suite == nil {
				return fmt.Errorf("suite %q not found — run: jig benchmark list", args[0])
			}

			runner, ok := benchRegistry(*embedURL, *qdrantURL).Runner(suite.Kind)
			if !ok {
				return fmt.Errorf("no runner registered for kind %q", suite.Kind)
			}

			run, err := runner.Run(*suite)
			if err != nil {
				return err
			}
			if err := bench.DefaultStore().Save(run); err != nil {
				return fmt.Errorf("save run: %w", err)
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(run, "", "  ")
				fmt.Println(string(out))
			} else {
				printRun(run)
			}
			return nil
		},
	}
}

func newBenchmarkResultsCommand() *cobra.Command {
	var suiteFilter string
	var limit int

	cmd := &cobra.Command{
		Use:   "results",
		Short: "List past benchmark runs",
		RunE: func(cmd *cobra.Command, args []string) error {
			runs, err := bench.DefaultStore().List()
			if err != nil {
				return err
			}

			if suiteFilter != "" {
				var filtered []bench.Run
				for _, r := range runs {
					if r.Suite == suiteFilter {
						filtered = append(filtered, r)
					}
				}
				runs = filtered
			}
			if limit > 0 && len(runs) > limit {
				runs = runs[len(runs)-limit:]
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(runs, "", "  ")
				fmt.Println(string(out))
			} else {
				for _, r := range runs {
					fmt.Printf("%-26s %-12s %-8s %-8s\n", r.RunID, r.Suite, r.Kind, r.Status)
				}
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&suiteFilter, "suite", "", "filter by suite name")
	cmd.Flags().IntVar(&limit, "limit", 0, "show only the most recent N runs")
	return cmd
}

func newBenchmarkCompareCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "compare <run-a> <run-b>",
		Short: "Compare two benchmark runs",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			store := bench.DefaultStore()
			a, err := store.Load(args[0])
			if err != nil {
				return err
			}
			b, err := store.Load(args[1])
			if err != nil {
				return err
			}
			if a.Kind != b.Kind {
				return fmt.Errorf("cannot compare %s (%s) with %s (%s)", a.RunID, a.Kind, b.RunID, b.Kind)
			}

			if a.Kind != bench.KindLLM {
				return fmt.Errorf("compare not implemented for kind %q", a.Kind)
			}

			ar, err := a.LLMResults()
			if err != nil {
				return err
			}
			br, err := b.LLMResults()
			if err != nil {
				return err
			}
			rows := bench.CompareLLM(ar, br)

			if jsonOutput {
				out, _ := json.MarshalIndent(rows, "", "  ")
				fmt.Println(string(out))
			} else {
				printCompare(rows, a.RunID, b.RunID)
			}
			return nil
		},
	}
}

func printRun(run *bench.Run) {
	fmt.Printf("run: %s (%s, %s)\n", run.RunID, run.Suite, run.Kind)
	if run.Status == bench.StatusError {
		fmt.Printf("error: %s\n", run.Error)
		return
	}

	switch run.Kind {
	case bench.KindLLM:
		results, err := run.LLMResults()
		if err != nil {
			fmt.Printf("error decoding results: %v\n", err)
			return
		}
		fmt.Printf("%-40s %-12s %12s\n", "MODEL", "TEST", "AVG T/S")
		for _, r := range results {
			fmt.Printf("%-40s %-12s %12.2f\n", r.ModelFilename, r.TestTime, r.AvgTS)
		}
	case bench.KindEmbed:
		res, err := run.EmbedResult()
		if err != nil {
			fmt.Printf("error decoding results: %v\n", err)
			return
		}
		fmt.Printf("model=%s avg_batch_latency=%.2fms throughput=%.1f texts/s\n",
			res.Model, res.AvgBatchLatencyMS, res.ThroughputTextsPerSec)
	case bench.KindRAG:
		res, err := run.RAGResult()
		if err != nil {
			fmt.Printf("error decoding results: %v\n", err)
			return
		}
		fmt.Printf("chunks=%d index=%.2fs (%.1f chunks/s) avg_query=%.2fms (%.1f q/s)\n",
			res.Chunks, res.IndexSeconds, res.IndexChunksPerSec, res.AvgQueryLatencyMS, res.QueriesPerSec)
	default:
		fmt.Printf("captured: %s\n", run.System.CapturedAt)
	}
}

func printCompare(rows []bench.CompareRow, a, b string) {
	fmt.Printf("comparing %s → %s\n", a, b)
	if len(rows) == 0 {
		fmt.Println("no aligned results")
		return
	}
	fmt.Printf("%-40s %-12s %12s %12s %10s\n", "MODEL", "TEST", "A T/S", "B T/S", "DELTA")
	for _, r := range rows {
		fmt.Printf("%-40s %-12s %12.2f %12.2f %+9.1f%%\n", r.Model, r.Test, r.AvgTSA, r.AvgTSB, r.DeltaPct)
	}
}
