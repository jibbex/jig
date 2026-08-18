package index

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jibbex/jig/internal/embed"
	"github.com/jibbex/jig/internal/qdrant"
)

// fakeQdrant records the requests an Indexer/Retriever makes against it
// and returns canned search hits.
type fakeQdrant struct {
	mu         sync.Mutex
	created    map[string]uint64 // collection → dim
	upserted   map[string]int    // collection → point count
	searchHits []map[string]any
}

func newFakeQdrant(t *testing.T) (*fakeQdrant, *qdrant.Client) {
	f := &fakeQdrant{created: map[string]uint64{}, upserted: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(srv.Close)
	return f, qdrant.New(srv.URL)
}

func (f *fakeQdrant) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	f.mu.Lock()
	defer f.mu.Unlock()

	path := r.URL.Path
	switch {
	case r.Method == http.MethodPut && strings.HasPrefix(path, "/collections/") && !strings.Contains(path, "/points"):
		name := strings.TrimPrefix(path, "/collections/")
		var body struct {
			Vectors struct {
				Size uint64 `json:"size"`
			} `json:"vectors"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.created[name] = body.Vectors.Size
		_, _ = w.Write([]byte(`{"result":true,"status":"ok"}`))

	case r.Method == http.MethodGet && strings.HasPrefix(path, "/collections/"):
		name := strings.TrimPrefix(path, "/collections/")
		if _, ok := f.created[name]; !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"status":{"error":"Not found"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"result":{"status":"green"},"status":"ok"}`))

	case r.Method == http.MethodPut && strings.Contains(path, "/points"):
		name := strings.SplitN(strings.TrimPrefix(path, "/collections/"), "/", 2)[0]
		var body struct {
			Points []json.RawMessage `json:"points"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.upserted[name] += len(body.Points)
		_, _ = w.Write([]byte(`{"result":{"status":"completed"},"status":"ok"}`))

	case r.Method == http.MethodPost && strings.HasSuffix(path, "/search"):
		_ = json.NewEncoder(w).Encode(map[string]any{"result": f.searchHits, "status": "ok"})

	case r.Method == http.MethodPost && strings.HasSuffix(path, "/count"):
		name := strings.SplitN(strings.TrimPrefix(path, "/collections/"), "/", 2)[0]
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"count": f.upserted[name]}, "status": "ok"})

	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/collections/"):
		delete(f.created, strings.TrimPrefix(path, "/collections/"))
		_, _ = w.Write([]byte(`{"result":true,"status":"ok"}`))

	default:
		_, _ = w.Write([]byte(`{"result":true,"status":"ok"}`))
	}
}

// newFakeEmbed returns an embed client backed by a server that emits
// dim-dimensional vectors whose first component is the input index + 1.
func newFakeEmbed(t *testing.T, dim int) *embed.Client {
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
	return embed.New(srv.URL)
}

func TestCollectFilesSkipsBuildAndBinary(t *testing.T) {
	dir := t.TempDir()
	write := func(rel string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{
		"docs/a.md",
		"src/main.go",
		"README.md",
		"logo.png",
		"report.docx",
		"font.woff2",
		"dist/assets/app.js",
		"build/out.txt",
		"node_modules/pkg/index.js",
		"bun.lock",
	} {
		write(rel)
	}

	files, err := collectFiles([]string{dir})
	if err != nil {
		t.Fatalf("collectFiles: %v", err)
	}

	got := map[string]bool{}
	for _, f := range files {
		rel, err := filepath.Rel(dir, f)
		if err != nil {
			t.Fatal(err)
		}
		got[rel] = true
	}

	for _, want := range []string{"docs/a.md", "src/main.go", "README.md"} {
		if !got[want] {
			t.Errorf("missing %q", want)
		}
	}
	for _, skip := range []string{
		"logo.png", "report.docx", "font.woff2",
		"dist/assets/app.js", "build/out.txt", "node_modules/pkg/index.js", "bun.lock",
	} {
		if got[skip] {
			t.Errorf("should have skipped %q", skip)
		}
	}
}

func TestIndexEndToEnd(t *testing.T) {
	fq, qc := newFakeQdrant(t)
	ec := newFakeEmbed(t, 3)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "spec.md"), []byte("hello world"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	ix := &Indexer{Embed: ec, Qdrant: qc, Chunker: DefaultChunker(), Pipeline: 2}
	stats, err := ix.Index("proj", []string{dir})
	if err != nil {
		t.Fatalf("Index: %v", err)
	}

	if stats.Collection != "jig-proj-v2" {
		t.Errorf("collection = %q, want jig-proj-v2", stats.Collection)
	}
	if stats.Files != 2 {
		t.Errorf("files = %d, want 2", stats.Files)
	}
	if dim := fq.created["jig-proj-v2"]; dim != 3 {
		t.Errorf("collection dim = %d, want 3", dim)
	}
	if got, want := fq.upserted["jig-proj-v2"], stats.Chunks; got != want {
		t.Errorf("upserted %d points, want %d", got, want)
	}
}

func TestQueryEndToEnd(t *testing.T) {
	fq, qc := newFakeQdrant(t)
	ec := newFakeEmbed(t, 2)

	fq.searchHits = []map[string]any{{
		"id":    uint64(7),
		"score": float32(0.9),
		"payload": map[string]any{
			"project":   "proj",
			"path":      "docs/specs/a.md",
			"doc_type":  "spec",
			"chunk_idx": 0,
			"text":      "hello",
		},
	}}

	r := &Retriever{Embed: ec, Qdrant: qc, Pipeline: 1}
	hits, err := r.Query("proj", "hello", 5)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("len = %d, want 1", len(hits))
	}
	if hits[0].Payload.Path != "docs/specs/a.md" || hits[0].Payload.DocType != "spec" {
		t.Errorf("payload = %+v", hits[0].Payload)
	}
	if diff := hits[0].Score - 0.9; diff > 1e-6 || diff < -1e-6 {
		t.Errorf("score = %f, want ~0.9", hits[0].Score)
	}
}
