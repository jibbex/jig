package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/jibbex/jig/internal/config"
	"github.com/jibbex/jig/internal/embed"
	"github.com/jibbex/jig/internal/index"
	"github.com/jibbex/jig/internal/qdrant"
	"github.com/spf13/cobra"
)

func newIndexCommand() *cobra.Command {
	var embedURL, qdrantURL string

	cmd := &cobra.Command{
		Use:   "index",
		Short: "Index and retrieve project knowledge",
		Long: `Chunks, embeds, and stores a project's documents in Qdrant, and
retrieves the nearest chunks for a query. Retrieval always carries
provenance, so an agent can trace a fact to its source.`,
	}

	cmd.PersistentFlags().StringVar(&embedURL, "embed-url", "http://127.0.0.1:8080", "embedding server URL")
	cmd.PersistentFlags().StringVar(&qdrantURL, "qdrant-url", "http://127.0.0.1:6333", "Qdrant URL")

	cmd.AddCommand(
		newIndexAddCommand(&embedURL, &qdrantURL),
		newIndexQueryCommand(&embedURL, &qdrantURL),
		newIndexPackCommand(&embedURL, &qdrantURL),
		newIndexStatusCommand(&qdrantURL),
		newIndexDeleteCommand(&qdrantURL),
	)

	return cmd
}

func newIndexAddCommand(embedURL, qdrantURL *string) *cobra.Command {
	return &cobra.Command{
		Use:   "add <project> [paths...]",
		Short: "Index a project's documents",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project := args[0]
			paths := args[1:]
			if len(paths) == 0 {
				paths = []string{"."}
			}

			cfg, err := config.Load()
			if err != nil {
				return err
			}

			ix := &index.Indexer{
				Embed:    embed.New(*embedURL),
				Qdrant:   qdrant.New(*qdrantURL),
				Chunker:  index.DefaultChunker(),
				Pipeline: cfg.PipelineVersion,
				Progress: func(msg string) {
					if !jsonOutput {
						fmt.Fprintf(os.Stderr, "  %s\n", msg)
					}
				},
			}
			stats, err := ix.Index(project, paths)
			if err != nil {
				return err
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(stats, "", "  ")
				fmt.Println(string(out))
			} else {
				fmt.Printf("Indexed %s: %d files, %d chunks → %s\n",
					stats.Project, stats.Files, stats.Chunks, stats.Collection)
			}
			return nil
		},
	}
}

func newIndexQueryCommand(embedURL, qdrantURL *string) *cobra.Command {
	var limit int

	cmd := &cobra.Command{
		Use:   "query <project> <text>",
		Short: "Retrieve the nearest chunks for a query",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}

			r := &index.Retriever{
				Embed:    embed.New(*embedURL),
				Qdrant:   qdrant.New(*qdrantURL),
				Pipeline: cfg.PipelineVersion,
			}
			hits, err := r.Query(args[0], args[1], limit)
			if err != nil {
				return err
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(hits, "", "  ")
				fmt.Println(string(out))
			} else {
				for _, h := range hits {
					fmt.Printf("  %.3f  %s [%s]\n", h.Score, h.Payload.Path, h.Payload.DocType)
				}
			}
			return nil
		},
	}

	cmd.Flags().IntVarP(&limit, "limit", "k", 5, "number of chunks to return")
	return cmd
}

func newIndexStatusCommand(qdrantURL *string) *cobra.Command {
	return &cobra.Command{
		Use:   "status <project>",
		Short: "Report a project's index status",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			count, err := index.Status(qdrant.New(*qdrantURL), args[0], cfg.PipelineVersion)
			if err != nil {
				return err
			}

			if jsonOutput {
				fmt.Printf(`{"project":%q,"pipeline":%d,"points":%d}`+"\n", args[0], cfg.PipelineVersion, count)
			} else {
				fmt.Printf("%s: %d points (pipeline v%d)\n", args[0], count, cfg.PipelineVersion)
			}
			return nil
		},
	}
}

func newIndexDeleteCommand(qdrantURL *string) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <project>",
		Short: "Delete a project's index",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			if err := index.Delete(qdrant.New(*qdrantURL), args[0], cfg.PipelineVersion); err != nil {
				return err
			}
			if !jsonOutput {
				fmt.Printf("Deleted index for %s (pipeline v%d)\n", args[0], cfg.PipelineVersion)
			}
			return nil
		},
	}
}

func newIndexPackCommand(embedURL, qdrantURL *string) *cobra.Command {
	var limit int

	cmd := &cobra.Command{
		Use:   "pack <project> <task>",
		Short: "Build a provenance-carrying context pack",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}

			r := &index.Retriever{
				Embed:    embed.New(*embedURL),
				Qdrant:   qdrant.New(*qdrantURL),
				Pipeline: cfg.PipelineVersion,
			}
			pack, err := index.Pack(r, args[0], args[1], limit)
			if err != nil {
				return err
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(pack, "", "  ")
				fmt.Println(string(out))
			} else {
				printPack(pack)
			}
			return nil
		},
	}

	cmd.Flags().IntVarP(&limit, "limit", "k", 8, "number of chunks to retrieve")
	return cmd
}

func printPack(pack *index.ContextPack) {
	fmt.Printf("context pack for %q (%d chunks)\n", pack.Task, len(pack.Retrieval))
	for _, r := range pack.Retrieval {
		fmt.Printf("\n[%.3f] %s [%s]\n", r.Score, r.Payload.Path, r.Payload.DocType)
		text := strings.TrimSpace(r.Payload.Text)
		if len(text) > 200 {
			text = text[:200] + "..."
		}
		fmt.Printf("  %s\n", text)
	}
}
