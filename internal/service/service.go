// Package service manages the local infrastructure services jig
// depends on: Qdrant via Docker Compose and, later, the llama-server
// embedding backend. It shells out to docker because Docker is the
// compose runtime, not a hidden application dependency.
package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/jibbex/jig/internal/config/xdgpath"
)

const projectName = "jig"

// ComposePath returns the Qdrant compose file: the checkout's
// docker/compose.yaml when run from the repository, otherwise the copy
// installed into the config directory for an installed binary.
func ComposePath() string {
	dir, err := os.Getwd()
	if err != nil {
		return filepath.Join(xdgpath.Config(), "docker-compose.yaml")
	}
	if p := repoComposePath(dir); p != "" {
		return p
	}
	return filepath.Join(xdgpath.Config(), "docker-compose.yaml")
}

// repoComposePath walks up from startDir looking for docker/compose.yaml.
func repoComposePath(startDir string) string {
	dir := startDir
	for {
		p := filepath.Join(dir, "docker", "compose.yaml")
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// QdrantState describes the Qdrant container's running state.
type QdrantState struct {
	Running bool   `json:"running"`
	Detail  string `json:"detail,omitempty"`
}

// QdrantStart starts Qdrant via Docker Compose, binding its storage
// volume to the XDG data directory so vectors persist outside the repo.
func QdrantStart() error {
	return compose("up", "-d")
}

// QdrantStop stops and removes the Qdrant container.
func QdrantStop() error {
	return compose("down")
}

// QdrantStatus reports whether the jig-qdrant container is running.
func QdrantStatus() (QdrantState, error) {
	out, err := exec.Command("docker", "ps", "--filter", "name=jig-qdrant",
		"--format", "{{.Names}}\t{{.Status}}").Output()
	if err != nil {
		return QdrantState{}, fmt.Errorf("query docker: %w", err)
	}
	return parseQdrantStatus(string(out)), nil
}

// parseQdrantStatus interprets `docker ps` output: no line means the
// container is not running.
func parseQdrantStatus(out string) QdrantState {
	line := strings.TrimSpace(out)
	if line == "" {
		return QdrantState{Running: false}
	}
	return QdrantState{Running: true, Detail: line}
}

// compose runs `docker compose` against the Qdrant compose file with a
// stable project name and the data volume bound to the XDG path.
func compose(args ...string) error {
	composePath := ComposePath()
	if _, err := os.Stat(composePath); err != nil {
		return fmt.Errorf("compose file not found at %s", composePath)
	}

	full := append([]string{"compose", "--project-name", projectName, "-f", composePath}, args...)
	cmd := exec.Command("docker", full...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "JIG_QDRANT_DATA="+xdgpath.QdrantData())
	return cmd.Run()
}
