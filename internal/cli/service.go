package cli

import (
	"encoding/json"
	"fmt"

	"github.com/jibbex/jig/internal/config"
	"github.com/jibbex/jig/internal/service"
	"github.com/spf13/cobra"
)

func newServiceCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "service",
		Short: "Manage local infrastructure services",
		Long: `Starts and stops the services local-ai depends on: Qdrant for
vector storage and the llama-server embedding backend.`,
	}

	cmd.AddCommand(newServiceQdrantCommand())
	cmd.AddCommand(newServiceEmbedCommand())

	return cmd
}

func newServiceQdrantCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "qdrant",
		Short: "Manage the Qdrant vector database",
	}

	cmd.AddCommand(newServiceQdrantStartCommand())
	cmd.AddCommand(newServiceQdrantStopCommand())
	cmd.AddCommand(newServiceQdrantStatusCommand())

	return cmd
}

func newServiceQdrantStartCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "Start Qdrant",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := service.QdrantStart(); err != nil {
				return fmt.Errorf("qdrant start: %w", err)
			}
			if !jsonOutput {
				fmt.Println("Qdrant started (jig-qdrant on :6333)")
			}
			return nil
		},
	}
}

func newServiceQdrantStopCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop Qdrant",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := service.QdrantStop(); err != nil {
				return fmt.Errorf("qdrant stop: %w", err)
			}
			if !jsonOutput {
				fmt.Println("Qdrant stopped")
			}
			return nil
		},
	}
}

func newServiceQdrantStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Report Qdrant status",
		RunE: func(cmd *cobra.Command, args []string) error {
			status, err := service.QdrantStatus()
			if err != nil {
				return err
			}
			if jsonOutput {
				out, _ := json.MarshalIndent(status, "", "  ")
				fmt.Println(string(out))
			} else if status.Running {
				fmt.Printf("Qdrant: running (%s)\n", status.Detail)
			} else {
				fmt.Println("Qdrant: not running")
			}
			return nil
		},
	}
}

func newServiceEmbedCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "embed",
		Short: "Manage the embedding server",
	}

	cmd.AddCommand(newServiceEmbedStartCommand())
	cmd.AddCommand(newServiceEmbedStopCommand())
	cmd.AddCommand(newServiceEmbedStatusCommand())

	return cmd
}

func newServiceEmbedStartCommand() *cobra.Command {
	var port, ngl int
	var modelName string

	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start the embedding server",
		RunE: func(cmd *cobra.Command, args []string) error {
			if modelName == "" {
				cfg, err := config.Load()
				if err != nil {
					return err
				}
				modelName = cfg.EmbeddingModel
			}
			path, err := resolveModelPath(modelName)
			if err != nil {
				return err
			}

			st, err := service.EmbedStart(path, port, ngl)
			if err != nil {
				return err
			}

			if jsonOutput {
				out, _ := json.MarshalIndent(st, "", "  ")
				fmt.Println(string(out))
			} else {
				fmt.Printf("Embedding server started (pid %d on :%d)\n", st.PID, st.Port)
			}
			return nil
		},
	}

	cmd.Flags().IntVar(&port, "port", 8080, "port to listen on")
	cmd.Flags().IntVar(&ngl, "ngl", 99, "GPU layers to offload (0 = CPU only)")
	cmd.Flags().StringVar(&modelName, "model", "", "embedding model name (default: config embedding_model)")
	return cmd
}

func newServiceEmbedStopCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the embedding server",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := service.EmbedStop(); err != nil {
				return err
			}
			if !jsonOutput {
				fmt.Println("Embedding server stopped")
			}
			return nil
		},
	}
}

func newServiceEmbedStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Report the embedding server status",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := service.EmbedStatus()
			if err != nil {
				return err
			}
			if jsonOutput {
				out, _ := json.MarshalIndent(st, "", "  ")
				fmt.Println(string(out))
			} else if st.Running {
				state := "running"
				if st.Healthy {
					state = "healthy"
				}
				fmt.Printf("Embedding server: %s (pid %d on :%d)\n", state, st.PID, st.Port)
			} else {
				fmt.Println("Embedding server: not running")
			}
			return nil
		},
	}
}
