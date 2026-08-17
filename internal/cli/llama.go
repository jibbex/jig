package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jibbex/jig/internal/llamacpp"
	"github.com/spf13/cobra"
)

func newLlamaCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "llama",
		Short: "Manage the llama.cpp submodule and SYCL build",
		Long: `third_party/llama.cpp is a git submodule at a pinned revision.
The repository does not fork or vendor the source. Builds are
configured with -DGGML_SYCL=ON -DCMAKE_C_COMPILER=icx
-DCMAKE_CXX_COMPILER=icpx under a captured oneAPI environment.

Subcommands:
  build   Configure and build with SYCL under captured oneAPI env
  update  Update the submodule to a new pinned revision
  info    Show build manifest and SYCL link status`,
	}

	cmd.AddCommand(newLlamaBuildCommand())
	cmd.AddCommand(newLlamaUpdateCommand())
	cmd.AddCommand(newLlamaInfoCommand())

	return cmd
}

func newLlamaBuildCommand() *cobra.Command {
	var jobs int
	var fresh bool

	cmd := &cobra.Command{
		Use:   "build",
		Short: "Configure and build llama.cpp with SYCL",
		RunE: func(cmd *cobra.Command, args []string) error {
			sourceDir := filepath.Join(repoRoot(), "third_party", "llama.cpp")
			if _, err := os.Stat(sourceDir); err != nil {
				return fmt.Errorf("llama.cpp submodule not found — run: git submodule update --init")
			}

			cfg := llamacpp.DefaultBuildConfig(sourceDir)
			if fresh {
				os.RemoveAll(cfg.BuildDir)
			}

			fmt.Printf("Building llama.cpp with SYCL in %s\n", cfg.BuildDir)
			manifest, err := llamacpp.Build(cfg)
			if err != nil {
				return fmt.Errorf("build: %w", err)
			}

			// GPU assertion
			if err := llamacpp.AssertSYCL(cfg.BuildDir); err != nil {
				fmt.Fprintf(os.Stderr, "WARNING: %v\n", err)
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(manifest, "", "  ")
				fmt.Println(string(out))
			} else {
				fmt.Printf("\nBuild complete.\n")
				fmt.Printf("  revision:  %s\n", manifest.LlamaCppTag)
				fmt.Printf("  output:    %s\n", manifest.OutputDir)
				fmt.Printf("  manifest:  %s\n", llamacpp.ManifestPath())
			}

			return nil
		},
	}

	cmd.Flags().IntVarP(&jobs, "jobs", "j", 0, "number of parallel jobs (0 = auto)")
	cmd.Flags().BoolVar(&fresh, "fresh", false, "remove build directory before building")

	return cmd
}

func newLlamaUpdateCommand() *cobra.Command {
	var revision string

	cmd := &cobra.Command{
		Use:   "update [revision]",
		Short: "Update the llama.cpp submodule to a new pinned revision",
		RunE: func(cmd *cobra.Command, args []string) error {
			sourceDir := filepath.Join(repoRoot(), "third_party", "llama.cpp")

			if len(args) > 0 {
				revision = args[0]
			}
			if revision == "" {
				return fmt.Errorf("specify a revision (tag or commit hash)")
			}

			fmt.Printf("Updating llama.cpp submodule to %s\n", revision)

			if err := runGit(sourceDir, "fetch", "--tags", "origin"); err != nil {
				return fmt.Errorf("git fetch: %w", err)
			}
			if err := runGit(sourceDir, "checkout", revision); err != nil {
				return fmt.Errorf("git checkout %s: %w", revision, err)
			}

			// Stage the submodule pointer in the parent repo
			if err := runGit(repoRoot(), "add", "third_party/llama.cpp"); err != nil {
				return fmt.Errorf("git add submodule: %w", err)
			}

			fmt.Printf("Updated. Commit the change to pin the new revision.\n")
			return nil
		},
	}

	return cmd
}

func newLlamaInfoCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "info",
		Short: "Show build manifest and SYCL link status",
		RunE: func(cmd *cobra.Command, args []string) error {
			info := llamacpp.GatherInfo()

			if jsonOutput {
				out, _ := json.MarshalIndent(info, "", "  ")
				fmt.Println(string(out))
			} else {
				if info.Manifest == nil {
					if info.ManifestError != "" {
						fmt.Printf("Build manifest at %s is unreadable:\n  %s\n", info.ManifestPath, info.ManifestError)
						fmt.Println("Re-run: jig llama build")
					} else {
						fmt.Println("No build manifest found — run: jig llama build")
						fmt.Printf("Expected at: %s\n", info.ManifestPath)
					}
				} else {
					m := info.Manifest
					fmt.Printf("llama.cpp build\n")
					fmt.Printf("  tag:       %s\n", m.LlamaCppTag)
					fmt.Printf("  revision:  %s\n", m.LlamaCppRev)
					fmt.Printf("  compiler:  %s\n", m.CompilerVer)
					fmt.Printf("  built:     %s\n", m.BuildTime)
					fmt.Printf("  output:    %s\n", m.OutputDir)
					fmt.Printf("  manifest:  %s\n", info.ManifestPath)
					fmt.Printf("  built by:  jig %s\n", m.Jig)

					if info.Stale {
						fmt.Println()
						if m.Jig.SameRevision(info.Jig) {
							// Same commit, but a dirty tree on one side
							// or the other means the commit does not
							// pin what was actually compiled.
							fmt.Printf("  ⚠ built from a modified working tree — cannot confirm it matches\n")
							fmt.Printf("    your current source. Re-run if in doubt: jig llama build\n")
						} else {
							fmt.Printf("  ⚠ this build was produced by jig %s, but you are running jig %s.\n",
								m.Jig, info.Jig)
							fmt.Printf("    The build on disk does not reflect the current source — re-run: jig llama build\n")
						}
					}
				}

				fmt.Println()
				if info.SYCLLinked {
					fmt.Println("  SYCL:      ✓ linked (libggml-sycl.so found)")
				} else {
					fmt.Println("  SYCL:      ✗ not found")
				}
				if info.ServerExists {
					fmt.Println("  server:    ✓ present")
				} else {
					fmt.Println("  server:    ✗ not built")
				}
			}

			return nil
		},
	}

	return cmd
}

// findRepoRoot walks up from the working directory looking for the
// jig checkout, identified by a go.mod alongside third_party/. It
// reports false when jig is running outside its own repository —
// the normal case for an installed binary.
func findRepoRoot() (string, bool) {
	dir, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "third_party")); err == nil {
				return dir, true
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// repoRoot returns the jig checkout root, falling back to the working
// directory so callers that only build paths for error messages still
// produce something readable.
func repoRoot() string {
	if root, ok := findRepoRoot(); ok {
		return root
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
}

func runGit(dir string, args ...string) error {
	return runGitDir(dir, args...)
}
