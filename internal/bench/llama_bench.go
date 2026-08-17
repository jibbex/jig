package bench

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jibbex/jig/internal/config/xdgpath"
	"github.com/jibbex/jig/internal/llamacpp"
	"github.com/jibbex/jig/internal/toolchain"
)

// LLMResult is one llama-bench test line. The field names mirror the
// JSONL schema emitted by `llama-bench -o jsonl` at the pinned revision.
type LLMResult struct {
	ModelFilename string  `json:"model_filename"`
	ModelType     string  `json:"model_type"`
	ModelSize     int64   `json:"model_size"`
	ModelNParams  int64   `json:"model_n_params"`
	Backend       string  `json:"backends"`
	NGPULayers    int     `json:"n_gpu_layers"`
	NPrompt       int     `json:"n_prompt"`
	NGen          int     `json:"n_gen"`
	TestTime      string  `json:"test_time"`
	AvgTS         float64 `json:"avg_ts"`
	StdDevTS      float64 `json:"stddev_ts"`
	BuildCommit   string  `json:"build_commit"`
	CPUInfo       string  `json:"cpu_info"`
	GPUInfo       string  `json:"gpu_info"`
}

// llmParams is the typed view of an llm suite's params.
type llmParams struct {
	Models      []string
	NPrompt     int
	NGen        int
	BatchSize   int
	NGPULayers  int
	Repetitions int
}

// Defaults match llama-bench's own at the pinned revision.
const (
	defaultNPrompt     = 512
	defaultNGen        = 128
	defaultBatchSize   = 2048
	defaultNGPULayers  = 99
	defaultRepetitions = 5
)

func parseLLMParams(p map[string]any) (llmParams, error) {
	params := llmParams{
		NPrompt:     defaultNPrompt,
		NGen:        defaultNGen,
		BatchSize:   defaultBatchSize,
		NGPULayers:  defaultNGPULayers,
		Repetitions: defaultRepetitions,
	}

	models, ok := getStringList(p, "models")
	if !ok || len(models) == 0 {
		return params, fmt.Errorf("llm suite requires a non-empty params.models list")
	}
	params.Models = models
	params.NPrompt = getInt(p, "n_prompt", defaultNPrompt)
	params.NGen = getInt(p, "n_gen", defaultNGen)
	params.BatchSize = getInt(p, "batch_size", defaultBatchSize)
	params.NGPULayers = getInt(p, "n_gpu_layers", defaultNGPULayers)
	params.Repetitions = getInt(p, "repetitions", defaultRepetitions)
	return params, nil
}

// LlamaBenchRunner benchmarks generative LLMs via the real llama-bench
// binary produced by `jig llama build`, never a fake wrapper.
type LlamaBenchRunner struct {
	Binary       string
	Env          []string
	ResolveModel func(name string) (string, error)
}

// NewLlamaBenchRunner returns a runner pointed at the SYCL build's
// llama-bench binary and the given model-name resolver.
func NewLlamaBenchRunner(resolve func(string) (string, error)) *LlamaBenchRunner {
	return &LlamaBenchRunner{
		Binary:       filepath.Join(xdgpath.Build(), "bin", "llama-bench"),
		ResolveModel: resolve,
	}
}

func (r LlamaBenchRunner) Run(s Suite) (*Run, error) {
	params, err := parseLLMParams(s.Params)
	if err != nil {
		return nil, err
	}

	run := &Run{
		RunID:     NewRunID(),
		Suite:     s.Name,
		Kind:      KindLLM,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
		System:    CaptureSystem(),
	}

	// A GPU-intended benchmark must not silently fall back to CPU.
	if params.NGPULayers > 0 {
		if err := llamacpp.AssertSYCL(xdgpath.Build()); err != nil {
			return nil, err
		}
	}

	var results []LLMResult
	for _, name := range params.Models {
		path, err := r.ResolveModel(name)
		if err != nil {
			run.Status = StatusError
			run.Error = err.Error()
			return run, err
		}

		out, err := r.exec(llamaBenchArgs(path, params))
		if err != nil {
			run.Status = StatusError
			run.Error = err.Error()
			return run, err
		}

		parsed, err := parseLlamaBenchJSONL(string(out))
		if err != nil {
			run.Status = StatusError
			run.Error = err.Error()
			return run, err
		}
		results = append(results, parsed...)
	}

	run.Status = StatusOK
	run.Results = results
	return run, nil
}

// exec runs llama-bench under the captured oneAPI environment. When
// Env is set (tests), it is used instead of capturing setvars.sh.
func (r LlamaBenchRunner) exec(args []string) ([]byte, error) {
	bin := r.Binary
	if bin == "" {
		bin = filepath.Join(xdgpath.Build(), "bin", "llama-bench")
	}
	if _, err := os.Stat(bin); err != nil {
		return nil, fmt.Errorf("llama-bench not found at %s — run: jig llama build", bin)
	}

	env := r.Env
	if env == nil {
		capture, err := toolchain.CaptureEnv()
		if err != nil {
			return nil, fmt.Errorf("capture oneAPI env: %w", err)
		}
		env = capture.AsEnviron()
	}

	cmd := exec.Command(bin, args...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("llama-bench: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// llamaBenchArgs builds the llama-bench argument list for one model.
func llamaBenchArgs(modelPath string, p llmParams) []string {
	return []string{
		"-m", modelPath,
		"-p", strconv.Itoa(p.NPrompt),
		"-n", strconv.Itoa(p.NGen),
		"-b", strconv.Itoa(p.BatchSize),
		"-ngl", strconv.Itoa(p.NGPULayers),
		"-r", strconv.Itoa(p.Repetitions),
		"-o", "jsonl",
	}
}

// parseLlamaBenchJSONL decodes `llama-bench -o jsonl` output, skipping
// any non-JSON lines a runtime banner might emit.
func parseLlamaBenchJSONL(out string) ([]LLMResult, error) {
	var results []LLMResult
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var r LLMResult
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("parse llama-bench output: %w", err)
		}
		results = append(results, r)
	}
	return results, nil
}

// LLMResults reinterprets a loaded run's Results field as LLM results.
// A loaded run carries Results as untyped JSON, so this round-trips it
// through the concrete type.
func (r *Run) LLMResults() ([]LLMResult, error) {
	if r.Results == nil {
		return nil, nil
	}
	data, err := json.Marshal(r.Results)
	if err != nil {
		return nil, fmt.Errorf("marshal results: %w", err)
	}
	var out []LLMResult
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("decode llm results: %w", err)
	}
	return out, nil
}
