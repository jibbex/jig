package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/jibbex/jig/internal/embed"
	"github.com/jibbex/jig/internal/index"
	"github.com/jibbex/jig/internal/qdrant"
)

// RAGResult summarises one end-to-end RAG benchmark run.
type RAGResult struct {
	CorpusDocs        int     `json:"corpus_docs"`
	Chunks            int     `json:"chunks"`
	IndexSeconds      float64 `json:"index_seconds"`
	IndexChunksPerSec float64 `json:"index_chunks_per_sec"`
	Queries           int     `json:"queries"`
	AvgQueryLatencyMS float64 `json:"avg_query_latency_ms"`
	QueriesPerSec     float64 `json:"queries_per_sec"`
}

type ragParams struct {
	CorpusDocs  int
	WordsPerDoc int
	Queries     int
	Limit       int
}

const (
	defaultRAGCorpusDocs = 50
	defaultRAGWords      = 128
	defaultRAGQueries    = 10
	defaultRAGLimit      = 5
)

func parseRAGParams(p map[string]any) (ragParams, error) {
	return ragParams{
		CorpusDocs:  getInt(p, "corpus_docs", defaultRAGCorpusDocs),
		WordsPerDoc: getInt(p, "words_per_doc", defaultRAGWords),
		Queries:     getInt(p, "queries", defaultRAGQueries),
		Limit:       getInt(p, "limit", defaultRAGLimit),
	}, nil
}

// RAGRunner indexes a synthetic corpus through the real pipeline and
// measures indexing throughput and retrieval latency end to end.
type RAGRunner struct {
	EmbedURL  string
	QdrantURL string
}

// NewRAGRunner returns a runner pointed at the embedding and Qdrant servers.
func NewRAGRunner(embedURL, qdrantURL string) *RAGRunner {
	return &RAGRunner{EmbedURL: embedURL, QdrantURL: qdrantURL}
}

func (r RAGRunner) Run(s Suite) (*Run, error) {
	params, err := parseRAGParams(s.Params)
	if err != nil {
		return nil, err
	}

	run := &Run{
		RunID:     NewRunID(),
		Suite:     s.Name,
		Kind:      KindRAG,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
		System:    CaptureSystem(),
	}

	client := embed.New(r.EmbedURL)
	qc := qdrant.New(r.QdrantURL)

	// Materialize the corpus as files so the real index pipeline runs.
	tmpDir, err := os.MkdirTemp("", "jig-rag-bench-")
	if err != nil {
		return nil, fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	for i, doc := range generateCorpus(params.CorpusDocs, params.WordsPerDoc) {
		path := filepath.Join(tmpDir, fmt.Sprintf("doc-%03d.md", i))
		if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
			return nil, err
		}
	}

	project := "bench-" + run.RunID
	const pipeline = 1
	ix := &index.Indexer{Embed: client, Qdrant: qc, Chunker: index.DefaultChunker(), Pipeline: pipeline}

	start := time.Now()
	stats, err := ix.Index(project, []string{tmpDir})
	if err != nil {
		run.Status = StatusError
		run.Error = err.Error()
		return run, err
	}
	indexSeconds := time.Since(start).Seconds()

	retriever := &index.Retriever{Embed: client, Qdrant: qc, Pipeline: pipeline}
	queries := generateQueries(params.Queries)

	start = time.Now()
	for _, q := range queries {
		if _, err := retriever.Query(project, q, params.Limit); err != nil {
			run.Status = StatusError
			run.Error = err.Error()
			return run, err
		}
	}
	querySeconds := time.Since(start).Seconds()

	_ = index.Delete(qc, project, pipeline)

	run.Status = StatusOK
	run.Results = RAGResult{
		CorpusDocs:        params.CorpusDocs,
		Chunks:            stats.Chunks,
		IndexSeconds:      indexSeconds,
		IndexChunksPerSec: float64(stats.Chunks) / indexSeconds,
		Queries:           params.Queries,
		AvgQueryLatencyMS: querySeconds / float64(params.Queries) * 1000,
		QueriesPerSec:     float64(params.Queries) / querySeconds,
	}
	return run, nil
}

// RAGResult reinterprets a loaded run's Results field as a RAG result.
func (r *Run) RAGResult() (RAGResult, error) {
	if r.Results == nil {
		return RAGResult{}, nil
	}
	data, err := json.Marshal(r.Results)
	if err != nil {
		return RAGResult{}, err
	}
	var out RAGResult
	if err := json.Unmarshal(data, &out); err != nil {
		return RAGResult{}, err
	}
	return out, nil
}
