package bench

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jibbex/jig/internal/embed"
	"github.com/jibbex/jig/internal/qdrant"
)

func TestParseEmbedParams(t *testing.T) {
	p, err := parseEmbedParams(map[string]any{"model": "bge"})
	if err != nil {
		t.Fatalf("parseEmbedParams: %v", err)
	}
	if p.Model != "bge" || p.CorpusSize != defaultEmbedCorpusSize {
		t.Errorf("params = %+v", p)
	}
}

func TestParseEmbedParamsRequiresModel(t *testing.T) {
	if _, err := parseEmbedParams(map[string]any{}); err == nil {
		t.Error("missing model should error")
	}
}

func TestParseRAGParamsDefaults(t *testing.T) {
	p, err := parseRAGParams(map[string]any{})
	if err != nil {
		t.Fatalf("parseRAGParams: %v", err)
	}
	if p.CorpusDocs != defaultRAGCorpusDocs || p.Queries != defaultRAGQueries {
		t.Errorf("params = %+v", p)
	}
}

func TestGenerateCorpus(t *testing.T) {
	c := generateCorpus(5, 10)
	if len(c) != 5 {
		t.Fatalf("len = %d, want 5", len(c))
	}
	if c[0] != generateCorpus(5, 10)[0] {
		t.Error("corpus is not deterministic")
	}
}

func TestGenerateQueries(t *testing.T) {
	if q := generateQueries(3); len(q) != 3 {
		t.Fatalf("len = %d, want 3", len(q))
	}
}

// newBenchEmbed returns a fake embedding server URL and client.
func newBenchEmbed(t *testing.T, dim int) (string, *embed.Client) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)

		data := make([]map[string]any, 0, len(req.Input))
		for i := range req.Input {
			vec := make([]float32, dim)
			vec[0] = float32(i + 1)
			data = append(data, map[string]any{"embedding": vec, "index": i})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(srv.Close)
	return srv.URL, embed.New(srv.URL)
}

// newBenchQdrant returns a fake Qdrant URL and client that accepts the
// collection/points/search calls the RAG runner makes.
func newBenchQdrant(t *testing.T) (string, *qdrant.Client) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		path := r.URL.Path
		switch {
		case r.Method == http.MethodPut && !strings.Contains(path, "/points"):
			_, _ = w.Write([]byte(`{"result":true,"status":"ok"}`))
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"result":{"status":"green"},"status":"ok"}`))
		case r.Method == http.MethodPut && strings.Contains(path, "/points"):
			_, _ = w.Write([]byte(`{"result":{"status":"completed"},"status":"ok"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(path, "/search"):
			_ = json.NewEncoder(w).Encode(map[string]any{"result": []map[string]any{}, "status": "ok"})
		case r.Method == http.MethodDelete:
			_, _ = w.Write([]byte(`{"result":true,"status":"ok"}`))
		default:
			_, _ = w.Write([]byte(`{"result":true,"status":"ok"}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, qdrant.New(srv.URL)
}

func TestEmbedRunnerEndToEnd(t *testing.T) {
	embedURL, _ := newBenchEmbed(t, 3)

	r := NewEmbedRunner(embedURL)
	run, err := r.Run(Suite{
		Name: "embed", Kind: KindEmbed,
		Params: map[string]any{
			"model": "bge", "corpus_size": 20, "batch_size": 8,
			"repetitions": 2, "words_per_doc": 4,
		},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if run.Status != StatusOK {
		t.Fatalf("status = %s (%s)", run.Status, run.Error)
	}

	res, err := run.EmbedResult()
	if err != nil {
		t.Fatalf("EmbedResult: %v", err)
	}
	if res.Model != "bge" || res.CorpusSize != 20 {
		t.Errorf("result = %+v", res)
	}
	if res.ThroughputTextsPerSec <= 0 {
		t.Errorf("throughput = %f, want > 0", res.ThroughputTextsPerSec)
	}
	if res.AvgBatchLatencyMS < 0 {
		t.Errorf("latency = %f, want >= 0", res.AvgBatchLatencyMS)
	}
}

func TestRAGRunnerEndToEnd(t *testing.T) {
	embedURL, _ := newBenchEmbed(t, 3)
	qdrantURL, _ := newBenchQdrant(t)

	r := NewRAGRunner(embedURL, qdrantURL)
	run, err := r.Run(Suite{
		Name: "rag", Kind: KindRAG,
		Params: map[string]any{
			"corpus_docs": 10, "words_per_doc": 8, "queries": 3, "limit": 2,
		},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if run.Status != StatusOK {
		t.Fatalf("status = %s (%s)", run.Status, run.Error)
	}

	res, err := run.RAGResult()
	if err != nil {
		t.Fatalf("RAGResult: %v", err)
	}
	if res.CorpusDocs != 10 || res.Queries != 3 {
		t.Errorf("result = %+v", res)
	}
	if res.Chunks <= 0 {
		t.Errorf("chunks = %d, want > 0", res.Chunks)
	}
	if res.IndexChunksPerSec <= 0 || res.QueriesPerSec <= 0 {
		t.Errorf("throughput metrics non-positive: %+v", res)
	}
}
