package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jibbex/jig/internal/config/xdgpath"
	"github.com/jibbex/jig/internal/prompt"
	"github.com/spf13/cobra"
)

func newPromptCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "prompt",
		Short: "Render reusable workflow prompts",
		Long: `Workflow prompts encode the human-in-the-loop development
process and are reusable by external coding agents, so no prompt text is
hard-coded in Go.`,
	}

	cmd.AddCommand(newPromptListCommand())
	cmd.AddCommand(newPromptRenderCommand())

	return cmd
}

// promptsDir locates the prompt templates: the checkout's prompts/, or
// the config directory for an installed jig.
func promptsDir() (string, error) {
	if root, ok := findRepoRoot(); ok {
		p := filepath.Join(root, "prompts")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	installed := xdgpath.PromptsDir()
	if _, err := os.Stat(installed); err == nil {
		return installed, nil
	}
	return "", fmt.Errorf("no prompts found — looked in prompts/ and %s", installed)
}

func newPromptListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List available prompts",
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := promptsDir()
			if err != nil {
				return err
			}
			templates, err := prompt.Load(dir)
			if err != nil {
				return err
			}
			for _, t := range templates {
				fmt.Println(t.Name)
			}
			return nil
		},
	}
}

func newPromptRenderCommand() *cobra.Command {
	var vars []string

	cmd := &cobra.Command{
		Use:   "render <name>",
		Short: "Render a prompt to stdout",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := promptsDir()
			if err != nil {
				return err
			}
			templates, err := prompt.Load(dir)
			if err != nil {
				return err
			}

			var tpl *prompt.Template
			for i := range templates {
				if templates[i].Name == args[0] {
					tpl = &templates[i]
					break
				}
			}
			if tpl == nil {
				return fmt.Errorf("prompt %q not found — run: jig prompt list", args[0])
			}

			out, err := tpl.Render(parseVars(vars))
			if err != nil {
				return err
			}
			fmt.Print(out)
			return nil
		},
	}

	cmd.Flags().StringArrayVar(&vars, "var", nil, "template variable as key=value (repeatable)")
	return cmd
}

// parseVars turns key=value pairs into a template data map.
func parseVars(pairs []string) map[string]string {
	m := make(map[string]string)
	for _, p := range pairs {
		if k, v, ok := strings.Cut(p, "="); ok {
			m[k] = v
		}
	}
	return m
}
