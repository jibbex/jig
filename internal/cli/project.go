package cli

import (
	"encoding/json"
	"fmt"

	"github.com/jibbex/jig/internal/project"
	"github.com/spf13/cobra"
)

func newProjectCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Manage consumer projects",
		Long: `Prepares a consumer project to use jig by writing a minimal
.jig/project.yaml and registering it, without copying models, llama.cpp,
Qdrant data, or benchmark infrastructure into the project.`,
	}

	cmd.AddCommand(newProjectInitCommand())
	cmd.AddCommand(newProjectListCommand())
	cmd.AddCommand(newProjectShowCommand())
	cmd.AddCommand(newProjectUnregisterCommand())

	return cmd
}

func newProjectInitCommand() *cobra.Command {
	var slug, name string

	cmd := &cobra.Command{
		Use:   "init <dir>",
		Short: "Prepare a project to use jig",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			entry, err := project.Init(args[0], slug, name)
			if err != nil {
				return err
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(entry, "", "  ")
				fmt.Println(string(out))
			} else {
				fmt.Printf("Initialized %s (%s)\n", entry.Name, entry.Slug)
				fmt.Printf("  wrote %s/.jig/project.yaml\n", entry.Path)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&slug, "slug", "", "project slug (default: directory name)")
	cmd.Flags().StringVar(&name, "name", "", "project name (default: slug)")
	return cmd
}

func newProjectListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List registered projects",
		RunE: func(cmd *cobra.Command, args []string) error {
			reg, err := project.LoadRegistry()
			if err != nil {
				return err
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(reg.Projects, "", "  ")
				fmt.Println(string(out))
			} else {
				for _, e := range reg.Projects {
					fmt.Printf("%-24s %s\n", e.Slug, e.Path)
				}
			}
			return nil
		},
	}
}

func newProjectShowCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "show <slug>",
		Short: "Show a registered project",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			reg, err := project.LoadRegistry()
			if err != nil {
				return err
			}
			entry, ok := reg.Lookup(args[0])
			if !ok {
				return fmt.Errorf("project %q not registered", args[0])
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(entry, "", "  ")
				fmt.Println(string(out))
			} else {
				fmt.Printf("slug:  %s\n", entry.Slug)
				fmt.Printf("name:  %s\n", entry.Name)
				fmt.Printf("path:  %s\n", entry.Path)
				fmt.Printf("added: %s\n", entry.AddedAt)
			}
			return nil
		},
	}
}

func newProjectUnregisterCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "unregister <slug>",
		Short: "Remove a project from the registry",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			reg, err := project.LoadRegistry()
			if err != nil {
				return err
			}
			if err := reg.Remove(args[0]); err != nil {
				return err
			}
			if !jsonOutput {
				fmt.Printf("Unregistered %s\n", args[0])
			}
			return nil
		},
	}
}
