package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/jibbex/jig/internal/config/xdgpath"
	"github.com/jibbex/jig/internal/toolchain"
)

const defaultEmbedPort = 8080

// embedState records a running embedding server so stop/status can find it.
type embedState struct {
	PID       int    `json:"pid"`
	Port      int    `json:"port"`
	Model     string `json:"model"`
	StartedAt string `json:"started_at"`
}

// EmbedState describes the embedding server's current state.
type EmbedState struct {
	Running bool   `json:"running"`
	Healthy bool   `json:"healthy"`
	PID     int    `json:"pid,omitempty"`
	Port    int    `json:"port,omitempty"`
	Model   string `json:"model,omitempty"`
}

// EmbedStart launches llama-server in embedding mode as a background
// process under the captured oneAPI environment, and records its state.
func EmbedStart(modelPath string, port, ngl int) (*embedState, error) {
	// Refuse to start a second server: the port already answering means
	// one is running, tracked or not. Starting anyway would bind-fail and
	// overwrite the state file with a dead pid.
	if embedHealthy(port) {
		return nil, fmt.Errorf("an embedding server is already running on :%d — run: jig service embed stop first", port)
	}

	server := filepath.Join(xdgpath.Build(), "bin", "llama-server")
	if _, err := os.Stat(server); err != nil {
		return nil, fmt.Errorf("llama-server not found at %s — run: jig llama build", server)
	}

	env, err := toolchain.CaptureEnv()
	if err != nil {
		return nil, fmt.Errorf("capture oneAPI env: %w", err)
	}

	if err := os.MkdirAll(xdgpath.LogsDir(), 0o755); err != nil {
		return nil, fmt.Errorf("create log dir: %w", err)
	}
	logFile, err := os.Create(xdgpath.EmbedLogFile())
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}

	args := embedServerArgs(modelPath, port, ngl)
	cmd := exec.Command(server, args...)
	cmd.Env = env.AsEnviron()
	cmd.Stdout = logFile
	cmd.Stderr = logFile

	if err := cmd.Start(); err != nil {
		logFile.Close()
		return nil, fmt.Errorf("start llama-server: %w", err)
	}
	// The child owns the log file now; close our copy.
	logFile.Close()

	st := &embedState{
		PID:       cmd.Process.Pid,
		Port:      port,
		Model:     modelPath,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := writeEmbedState(st); err != nil {
		return nil, err
	}
	return st, nil
}

// EmbedStop signals the tracked server to exit and removes its state.
func EmbedStop() error {
	st, err := readEmbedState()
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("embedding server is not running")
		}
		return err
	}

	if proc, err := os.FindProcess(st.PID); err == nil {
		_ = proc.Signal(syscall.SIGTERM)
	}
	removeEmbedState()
	return nil
}

// EmbedStatus reports whether the tracked server is alive and healthy.
func EmbedStatus() (EmbedState, error) {
	st, err := readEmbedState()
	if err != nil {
		if os.IsNotExist(err) {
			return EmbedState{}, nil
		}
		return EmbedState{}, err
	}

	status := EmbedState{PID: st.PID, Port: st.Port, Model: st.Model}
	if status.Running = processAlive(st.PID); status.Running {
		status.Healthy = embedHealthy(st.Port)
	}
	return status, nil
}

// embedServerArgs builds the llama-server argument list for embedding
// mode. It mirrors the args of the long-running standalone server:
// -c 512 -b 512 -ub 512 keep the physical batch equal to the context
// (a ubatch larger than the context crashes the SYCL backend), and
// --pooling mean is what bge models require for correct embeddings.
func embedServerArgs(modelPath string, port, ngl int) []string {
	return []string{
		"-m", modelPath,
		"--embedding",
		"--host", "127.0.0.1",
		"--port", strconv.Itoa(port),
		"-ngl", strconv.Itoa(ngl),
		"-c", "512",
		"--pooling", "mean",
		"-b", "512",
		"-ub", "512",
	}
}

func writeEmbedState(st *embedState) error {
	path := xdgpath.EmbedStateFile()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create run dir: %w", err)
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	return os.WriteFile(path, data, 0o644)
}

func readEmbedState() (*embedState, error) {
	data, err := os.ReadFile(xdgpath.EmbedStateFile())
	if err != nil {
		return nil, err
	}
	var st embedState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("parse state: %w", err)
	}
	return &st, nil
}

func removeEmbedState() {
	_ = os.Remove(xdgpath.EmbedStateFile())
}

// processAlive reports whether a PID exists without signaling it.
func processAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return proc.Signal(syscall.Signal(0)) == nil
}

// embedHealthy reports whether the server's health endpoint responds.
func embedHealthy(port int) bool {
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
