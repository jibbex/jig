package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jibbex/jig/internal/config/xdgpath"
	"github.com/jibbex/jig/internal/model"
	"github.com/spf13/cobra"
)

func newModelCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "model",
		Short: "Manage the model registry and store",
		Long: `Models live under $XDG_DATA_HOME/jig/models/ and are referenced
by logical name everywhere else in the system. A declarative registry
in benchmarks/models.yaml names each model with its source, filename,
quantisation, expected sha256 and role.

Subcommands:
  ls       List models in the registry
  import   Adopt an existing file by hashing it in place
  pull     Download a model from its source
  verify   Check a model's hash against sidecar metadata
  rm       Remove a model from the store
  path     Print the filesystem path for a model`,
	}

	cmd.AddCommand(newModelLSCommand())
	cmd.AddCommand(newModelImportCommand())
	cmd.AddCommand(newModelVerifyCommand())
	cmd.AddCommand(newModelRmCommand())
	cmd.AddCommand(newModelPathCommand())
	cmd.AddCommand(newModelPullCommand())

	return cmd
}

// registryPath locates the model registry. An installed jig reads it
// from $XDG_CONFIG_HOME/jig/models.yaml; inside the repository the
// checked-in benchmarks/models.yaml wins so edits take effect without
// an install step. JIG_MODELS_REGISTRY overrides both.
func registryPath() (string, error) {
	if p := os.Getenv("JIG_MODELS_REGISTRY"); p != "" {
		return p, nil
	}

	if root, ok := findRepoRoot(); ok {
		repoReg := filepath.Join(root, "benchmarks", "models.yaml")
		if _, err := os.Stat(repoReg); err == nil {
			return repoReg, nil
		}
	}

	installed := xdgpath.ModelsRegistryFile()
	if _, err := os.Stat(installed); err == nil {
		return installed, nil
	}

	return "", fmt.Errorf("no model registry found — looked in %s and benchmarks/models.yaml "+
		"under the jig checkout; set JIG_MODELS_REGISTRY to override", installed)
}

func loadRegistry() (model.Registry, string, error) {
	regPath, err := registryPath()
	if err != nil {
		return model.Registry{}, "", err
	}
	reg, err := model.LoadRegistry(regPath)
	return reg, regPath, err
}

func newModelLSCommand() *cobra.Command {
	var role string

	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List models in the registry",
		RunE: func(cmd *cobra.Command, args []string) error {
			reg, _, err := loadRegistry()
			if err != nil {
				return fmt.Errorf("load registry: %w", err)
			}

			entries := reg.Entries
			if role != "" {
				entries = reg.LookupByRole(model.Role(role))
			}

			if jsonOutput {
				type modelItem struct {
					Name      string `json:"name"`
					Role      string `json:"role"`
					Quant     string `json:"quant"`
					Installed bool   `json:"installed"`
					Path      string `json:"path,omitempty"`
				}
				var items []modelItem
				for _, e := range entries {
					items = append(items, modelItem{
						Name:      e.Name,
						Role:      string(e.Role),
						Quant:     e.Quant,
						Installed: e.Exists(),
						Path:      e.ResolvePath(),
					})
				}
				out, _ := json.MarshalIndent(items, "", "  ")
				fmt.Println(string(out))
			} else {
				fmt.Printf("%-30s %-8s %-10s %-8s %s\n", "NAME", "ROLE", "QUANT", "INSTALLED", "PATH")
				for _, e := range entries {
					mark := "✗"
					if e.Exists() {
						mark = "✓"
					}
					fmt.Printf("%-30s %-8s %-10s %-8s %s\n", e.Name, e.Role, e.Quant, mark, e.ResolvePath())
				}
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&role, "role", "", "filter by role (llm|embed)")

	return cmd
}

func newModelImportCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "import <name> <path>",
		Short: "Adopt an existing file by hashing it in place",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			reg, _, err := loadRegistry()
			if err != nil {
				return fmt.Errorf("load registry: %w", err)
			}

			entry, ok := reg.Lookup(args[0])
			if !ok {
				return fmt.Errorf("model %q not found in registry", args[0])
			}

			srcPath := args[1]
			if _, err := os.Stat(srcPath); err != nil {
				return fmt.Errorf("source file: %w", err)
			}

			meta, err := model.Import(entry, srcPath)
			if err != nil {
				return fmt.Errorf("import: %w", err)
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(meta, "", "  ")
				fmt.Println(string(out))
			} else {
				fmt.Printf("Imported %s\n", entry.Name)
				fmt.Printf("  sha256: %s\n", meta.SHA256)
				fmt.Printf("  size:   %d bytes\n", meta.Size)
				fmt.Printf("  path:   %s\n", entry.ResolvePath())
			}

			return nil
		},
	}

	return cmd
}

func newModelPullCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pull <name>",
		Short: "Download a model from its source",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			reg, _, err := loadRegistry()
			if err != nil {
				return fmt.Errorf("load registry: %w", err)
			}

			entry, ok := reg.Lookup(args[0])
			if !ok {
				return fmt.Errorf("model %q not found in registry", args[0])
			}

			if jsonOutput {
				meta, err := model.Pull(entry, nil)
				if err != nil {
					return fmt.Errorf("pull: %w", err)
				}
				out, _ := json.MarshalIndent(meta, "", "  ")
				fmt.Println(string(out))
			} else {
				fmt.Printf("Pulling %s...\n", entry.Name)
				meta, err := model.Pull(entry, os.Stderr)
				if err != nil {
					return fmt.Errorf("pull: %w", err)
				}
				fmt.Printf("Pulled %s\n", entry.Name)
				fmt.Printf("  sha256: %s\n", meta.SHA256)
				fmt.Printf("  size:   %d bytes\n", meta.Size)
				fmt.Printf("  path:   %s\n", entry.ResolvePath())
			}

			return nil
		},
	}

	return cmd
}

func newModelVerifyCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "verify [name]",
		Short: "Check a model's hash against sidecar metadata",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			reg, _, err := loadRegistry()
			if err != nil {
				return fmt.Errorf("load registry: %w", err)
			}

			var entries []model.Entry
			if len(args) == 1 {
				e, ok := reg.Lookup(args[0])
				if !ok {
					return fmt.Errorf("model %q not found in registry", args[0])
				}
				entries = []model.Entry{e}
			} else {
				entries = reg.Entries
			}

			type result struct {
				Name  string `json:"name"`
				OK    bool   `json:"ok"`
				Hash  string `json:"hash"`
				Error string `json:"error,omitempty"`
			}
			var results []result
			allOK := true

			for _, e := range entries {
				if !e.Exists() {
					results = append(results, result{Name: e.Name, OK: false, Error: "not installed"})
					allOK = false
					continue
				}
				ok, hash, err := model.Verify(e)
				r := result{Name: e.Name, OK: ok, Hash: hash}
				if err != nil {
					r.Error = err.Error()
					allOK = false
				}
				if !ok {
					allOK = false
				}
				results = append(results, r)
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(results, "", "  ")
				fmt.Println(string(out))
			} else {
				for _, r := range results {
					symbol := "✓"
					if !r.OK {
						symbol = "✗"
					}
					fmt.Printf("  %s %-30s %s\n", symbol, r.Name, r.Hash)
					if r.Error != "" {
						fmt.Printf("      error: %s\n", r.Error)
					}
				}
			}

			if !allOK {
				return &ExitError{Code: 1}
			}
			return nil
		},
	}

	return cmd
}

func newModelRmCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rm <name>",
		Short: "Remove a model from the store",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			reg, _, err := loadRegistry()
			if err != nil {
				return fmt.Errorf("load registry: %w", err)
			}

			entry, ok := reg.Lookup(args[0])
			if !ok {
				return fmt.Errorf("model %q not found in registry", args[0])
			}

			path := entry.ResolvePath()
			if _, err := os.Stat(path); err != nil {
				return fmt.Errorf("model not installed: %s", path)
			}

			if err := os.Remove(path); err != nil {
				return fmt.Errorf("remove model: %w", err)
			}

			// Remove sidecar meta
			metaPath := entry.MetaPath()
			os.Remove(metaPath)

			if jsonOutput {
				fmt.Printf(`{"removed":%q,"path":%q}`+"\n", entry.Name, path)
			} else {
				fmt.Printf("Removed %s (%s)\n", entry.Name, path)
			}

			return nil
		},
	}

	return cmd
}

func newModelPathCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "path <name>",
		Short: "Print the filesystem path for a model",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			reg, _, err := loadRegistry()
			if err != nil {
				return fmt.Errorf("load registry: %w", err)
			}

			entry, ok := reg.Lookup(args[0])
			if !ok {
				return fmt.Errorf("model %q not found in registry", args[0])
			}

			if jsonOutput {
				fmt.Printf(`{"name":%q,"path":%q,"exists":%t}`+"\n",
					entry.Name, entry.ResolvePath(), entry.Exists())
			} else {
				fmt.Println(entry.ResolvePath())
			}

			return nil
		},
	}

	return cmd
}
