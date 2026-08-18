package bench

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/jibbex/jig/internal/embed"
)

// EmbedResult is one embedding-benchmark measurement.
type EmbedResult struct {
	Model                 string  `json:"model"`
	CorpusSize            int     `json:"corpus_size"`
	BatchSize             int     `json:"batch_size"`
	Repetitions           int     `json:"repetitions"`
	AvgBatchLatencyMS     float64 `json:"avg_batch_latency_ms"`
	ThroughputTextsPerSec float64 `json:"throughput_texts_per_sec"`
}

type embedParams struct {
	Model       string
	CorpusSize  int
	BatchSize   int
	Repetitions int
	WordsPerDoc int
}

const (
	defaultEmbedCorpusSize = 100
	defaultEmbedBatchSize  = 32
	defaultEmbedReps       = 3
	defaultEmbedWords      = 64
)

func parseEmbedParams(p map[string]any) (embedParams, error) {
	params := embedParams{
		CorpusSize:  defaultEmbedCorpusSize,
		BatchSize:   defaultEmbedBatchSize,
		Repetitions: defaultEmbedReps,
		WordsPerDoc: defaultEmbedWords,
	}

	model, ok := getString(p, "model")
	if !ok || model == "" {
		return params, fmt.Errorf("embed suite requires a params.model")
	}
	params.Model = model
	params.CorpusSize = getInt(p, "corpus_size", defaultEmbedCorpusSize)
	params.BatchSize = getInt(p, "batch_size", defaultEmbedBatchSize)
	params.Repetitions = getInt(p, "repetitions", defaultEmbedReps)
	params.WordsPerDoc = getInt(p, "words_per_doc", defaultEmbedWords)
	return params, nil
}

// EmbedRunner benchmarks an embedding server's latency and throughput
// against a synthetic, reproducible corpus.
type EmbedRunner struct {
	EmbedURL string
}

// NewEmbedRunner returns a runner pointed at the given embedding server.
func NewEmbedRunner(embedURL string) *EmbedRunner {
	return &EmbedRunner{EmbedURL: embedURL}
}

func (r EmbedRunner) Run(s Suite) (*Run, error) {
	params, err := parseEmbedParams(s.Params)
	if err != nil {
		return nil, err
	}

	run := &Run{
		RunID:     NewRunID(),
		Suite:     s.Name,
		Kind:      KindEmbed,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
		System:    CaptureSystem(),
	}

	client := embed.New(r.EmbedURL)
	corpus := generateCorpus(params.CorpusSize, params.WordsPerDoc)

	// Warm up with one batch so first-request startup cost is excluded.
	warm := params.BatchSize
	if warm > len(corpus) {
		warm = len(corpus)
	}
	if _, err := client.Embed(corpus[:warm]); err != nil {
		run.Status = StatusError
		run.Error = err.Error()
		return run, err
	}

	var total time.Duration
	var batches int
	for rep := 0; rep < params.Repetitions; rep++ {
		start := time.Now()
		for i := 0; i < len(corpus); i += params.BatchSize {
			end := i + params.BatchSize
			if end > len(corpus) {
				end = len(corpus)
			}
			if _, err := client.Embed(corpus[i:end]); err != nil {
				run.Status = StatusError
				run.Error = err.Error()
				return run, err
			}
			batches++
		}
		total += time.Since(start)
	}

	run.Status = StatusOK
	run.Results = EmbedResult{
		Model:                 params.Model,
		CorpusSize:            params.CorpusSize,
		BatchSize:             params.BatchSize,
		Repetitions:           params.Repetitions,
		AvgBatchLatencyMS:     total.Seconds() / float64(batches) * 1000,
		ThroughputTextsPerSec: float64(params.CorpusSize*params.Repetitions) / total.Seconds(),
	}
	return run, nil
}

// EmbedResult reinterprets a loaded run's Results field as an embed
// result.
func (r *Run) EmbedResult() (EmbedResult, error) {
	if r.Results == nil {
		return EmbedResult{}, nil
	}
	data, err := json.Marshal(r.Results)
	if err != nil {
		return EmbedResult{}, err
	}
	var out EmbedResult
	if err := json.Unmarshal(data, &out); err != nil {
		return EmbedResult{}, err
	}
	return out, nil
}
