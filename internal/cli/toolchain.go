package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/jibbex/jig/internal/toolchain"
	"github.com/spf13/cobra"
)

func newToolchainCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "toolchain",
		Short: "Manage the oneAPI toolchain lockfile",
		Long: `oneAPI cannot be a git submodule — it is 8.7 GB of proprietary
prebuilt APT packages. What a submodule provides (pinned version, declared
in-repo, reproducible from checkout) is achieved here through a committed
lockfile and a provision command.

Subcommands:
  lock     Capture the current installed package set into toolchain.lock
  verify    Compare installed packages against the lockfile
  install   Provision the pinned package set from Intel's APT repo
  info      Show the lockfile and current diff`,
	}

	cmd.AddCommand(newToolchainLockCommand())
	cmd.AddCommand(newToolchainVerifyCommand())
	cmd.AddCommand(newToolchainInstallCommand())
	cmd.AddCommand(newToolchainInfoCommand())

	return cmd
}

func newToolchainLockCommand() *cobra.Command {
	var outputPath string

	cmd := &cobra.Command{
		Use:   "lock",
		Short: "Capture installed oneAPI packages into toolchain.lock",
		RunE: func(cmd *cobra.Command, args []string) error {
			lf, err := toolchain.CaptureLockfile()
			if err != nil {
				return fmt.Errorf("capture lockfile: %w", err)
			}

			if outputPath == "" {
				outputPath = "toolchain.lock"
			}

			if err := toolchain.WriteLockfile(outputPath, lf); err != nil {
				return fmt.Errorf("write lockfile: %w", err)
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(map[string]any{
					"path":     outputPath,
					"repo":     lf.OneAPI.Repo,
					"packages": lf.OneAPI.Packages,
					"count":    len(lf.OneAPI.Packages),
				}, "", "  ")
				fmt.Println(string(out))
			} else {
				fmt.Printf("Wrote %s (%d packages)\n", outputPath, len(lf.OneAPI.Packages))
				rendered, err := toolchain.MarshalLockfile(lf)
				if err != nil {
					return err
				}
				fmt.Println(string(rendered))
			}

			return nil
		},
	}

	cmd.Flags().StringVarP(&outputPath, "output", "o", "", "output path (default: toolchain.lock)")

	return cmd
}

func newToolchainVerifyCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Compare installed packages against the lockfile",
		RunE: func(cmd *cobra.Command, args []string) error {
			diff, lf, err := toolchain.Verify()
			if err != nil {
				return fmt.Errorf("verify: %w", err)
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(map[string]any{
					"lockfile": lf,
					"diff":     diff,
					"ok":       diff.OK(),
				}, "", "  ")
				fmt.Println(string(out))
			} else {
				printDiff(diff)
			}

			if !diff.OK() {
				os.Exit(1)
			}
			return nil
		},
	}

	return cmd
}

func newToolchainInstallCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Provision the pinned package set from Intel's APT repo",
		RunE: func(cmd *cobra.Command, args []string) error {
			path := toolchain.LockfilePath()
			lf, err := toolchain.ReadLockfile(path)
			if err != nil {
				return fmt.Errorf("read lockfile: %w", err)
			}

			result, err := toolchain.Install(lf)
			if err != nil {
				return fmt.Errorf("install: %w", err)
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(result, "", "  ")
				fmt.Println(string(out))
			} else {
				fmt.Printf("Installed %d, upgraded %d, skipped %d\n",
					len(result.Installed), len(result.Upgraded), len(result.Skipped))
				if len(result.Errors) > 0 {
					fmt.Println("\nErrors:")
					for _, e := range result.Errors {
						fmt.Printf("  %s\n", e)
					}
				}
			}

			return nil
		},
	}

	return cmd
}

func newToolchainInfoCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "info",
		Short: "Show the lockfile and current diff",
		RunE: func(cmd *cobra.Command, args []string) error {
			path := toolchain.LockfilePath()
			lf, err := toolchain.ReadLockfile(path)
			if err != nil {
				if os.IsNotExist(err) {
					return fmt.Errorf("no toolchain.lock found — run: jig toolchain lock")
				}
				return err
			}

			installed, err := toolchain.InstalledMap()
			if err != nil {
				return fmt.Errorf("query installed: %w", err)
			}

			diff := toolchain.Diff(lf, installed)

			if jsonOutput {
				out, _ := json.MarshalIndent(map[string]any{
					"lockfile_path": path,
					"lockfile":      lf,
					"diff":          diff,
					"ok":            diff.OK(),
					"summary":       diff.Summary(),
				}, "", "  ")
				fmt.Println(string(out))
			} else {
				fmt.Printf("Lockfile: %s\n", path)
				fmt.Printf("Repo: %s\n", lf.OneAPI.Repo)
				fmt.Printf("Packages: %d\n\n", len(lf.OneAPI.Packages))
				printDiff(diff)
			}

			return nil
		},
	}

	return cmd
}

func printDiff(diff toolchain.PackageDiff) {
	if len(diff.Matched) > 0 {
		fmt.Printf("matched (%d):\n", len(diff.Matched))
		for _, m := range diff.Matched {
			fmt.Printf("  ✓ %-50s %s\n", m.Name, m.Version)
		}
	}

	if len(diff.Missing) > 0 {
		fmt.Printf("\nmissing (%d):\n", len(diff.Missing))
		for _, m := range diff.Missing {
			fmt.Printf("  ✗ %-50s %s (not installed)\n", m.Name, m.Version)
		}
	}

	if len(diff.Drifted) > 0 {
		fmt.Printf("\ndrifted (%d):\n", len(diff.Drifted))
		for _, d := range diff.Drifted {
			fmt.Printf("  ⚠ %-50s locked=%s installed=%s\n", d.Name, d.Locked, d.Installed)
		}
	}

	if len(diff.Extra) > 0 {
		fmt.Printf("\nextra (%d):\n", len(diff.Extra))
		for _, e := range diff.Extra {
			fmt.Printf("  + %-50s %s\n", e.Name, e.Version)
		}
	}

	fmt.Printf("\n%s\n", diff.Summary())
	if diff.OK() {
		fmt.Println("Status: OK")
	} else {
		fmt.Println("Status: DRIFT")
	}
}
