// Package index implements the RAG pipeline: chunk documents, embed
// them, store them in Qdrant with provenance, and retrieve the nearest
// chunks for a query.
package index

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jibbex/jig/internal/embed"
	"github.com/jibbex/jig/internal/qdrant"
)

// Payload is the provenance plus content stored on each point, so a
// retrieved chunk can be traced to its source without re-reading files.
type Payload struct {
	Project  string `json:"project"`
	Path     string `json:"path"`
	DocType  string `json:"doc_type"`
	Commit   string `json:"commit,omitempty"`
	ChunkIdx int    `json:"chunk_idx"`
	Text     string `json:"text"`
}

// Retrieval is one retrieved chunk with its score and provenance.
type Retrieval struct {
	Score   float64 `json:"score"`
	Payload Payload `json:"payload"`
}

// IndexStats summarises an indexing run.
type IndexStats struct {
	Project    string `json:"project"`
	Collection string `json:"collection"`
	Files      int    `json:"files"`
	Chunks     int    `json:"chunks"`
}

const embedBatchSize = 32

// collectionName names a project's collection, keyed by pipeline
// version so a pipeline change produces a fresh collection rather than
// mutating the existing one.
func collectionName(project string, pipeline int) string {
	return fmt.Sprintf("jig-%s-v%d", project, pipeline)
}

// Indexer chunks, embeds, and stores a project's documents.
type Indexer struct {
	Embed    *embed.Client
	Qdrant   *qdrant.Client
	Chunker  Chunker
	Pipeline int
	// Progress, when non-nil, receives one-line reports as indexing
	// proceeds so a long run does not look frozen.
	Progress func(string)
}

func (ix *Indexer) report(msg string) {
	if ix.Progress != nil {
		ix.Progress(msg)
	}
}

// chunkRef is a chunk paired with its stable point ID and provenance.
type chunkRef struct {
	id      uint64
	text    string
	payload Payload
}

// Index walks paths, chunks every readable file, embeds the chunks, and
// upserts them into the project's collection.
func (ix *Indexer) Index(project string, paths []string) (*IndexStats, error) {
	files, err := collectFiles(paths)
	if err != nil {
		return nil, err
	}
	ix.report(fmt.Sprintf("found %d files", len(files)))

	var chunks []chunkRef
	fileCount := 0

	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue // skip unreadable files rather than fail the whole run
		}
		if bytes.IndexByte(data, 0) >= 0 {
			continue // binary content: no text to embed
		}
		text := string(data)
		if strings.TrimSpace(text) == "" {
			continue
		}
		fileCount++
		docType := docTypeFromPath(f)
		for i, c := range ix.Chunker.Split(text) {
			chunks = append(chunks, chunkRef{
				id:   pointID(c),
				text: c,
				payload: Payload{
					Project:  project,
					Path:     f,
					DocType:  string(docType),
					ChunkIdx: i,
					Text:     c,
				},
			})
		}
	}

	ix.report(fmt.Sprintf("chunked %d chunks from %d files", len(chunks), fileCount))

	if len(chunks) == 0 {
		return nil, fmt.Errorf("no readable content in %v", paths)
	}

	vectors, err := ix.embedAll(chunks)
	if err != nil {
		return nil, err
	}

	coll := collectionName(project, ix.Pipeline)
	if err := ix.ensureCollection(coll, uint64(len(vectors[0]))); err != nil {
		return nil, err
	}

	ix.report(fmt.Sprintf("upserting %d points into %s", len(chunks), coll))

	points := make([]qdrant.Point, 0, len(chunks))
	for i, c := range chunks {
		points = append(points, qdrant.Point{
			ID:      c.id,
			Vector:  vectors[i],
			Payload: payloadToMap(c.payload),
		})
	}
	if err := ix.Qdrant.Upsert(coll, points); err != nil {
		return nil, fmt.Errorf("upsert: %w", err)
	}

	return &IndexStats{
		Project:    project,
		Collection: coll,
		Files:      fileCount,
		Chunks:     len(chunks),
	}, nil
}

func (ix *Indexer) embedAll(chunks []chunkRef) ([][]float32, error) {
	total := (len(chunks) + embedBatchSize - 1) / embedBatchSize
	var vectors [][]float32
	for b := 0; b < total; b++ {
		start := b * embedBatchSize
		end := start + embedBatchSize
		if end > len(chunks) {
			end = len(chunks)
		}
		ix.report(fmt.Sprintf("embedding batch %d/%d", b+1, total))
		batch := make([]string, 0, end-start)
		for _, c := range chunks[start:end] {
			batch = append(batch, c.text)
		}
		vecs, err := ix.Embed.Embed(batch)
		if err != nil {
			return nil, fmt.Errorf("embed batch: %w", err)
		}
		vectors = append(vectors, vecs...)
	}
	return vectors, nil
}

func (ix *Indexer) ensureCollection(coll string, dim uint64) error {
	exists, err := ix.Qdrant.CollectionExists(coll)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	return ix.Qdrant.CreateCollection(coll, dim, qdrant.DistanceCosine)
}

// Retriever embeds a query and returns the nearest chunks.
type Retriever struct {
	Embed    *embed.Client
	Qdrant   *qdrant.Client
	Pipeline int
}

// Query returns the top-k chunks nearest to the query text.
func (r *Retriever) Query(project, query string, limit int) ([]Retrieval, error) {
	vecs, err := r.Embed.Embed([]string{query})
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}
	if len(vecs) != 1 {
		return nil, fmt.Errorf("embed returned %d vectors for one query", len(vecs))
	}

	hits, err := r.Qdrant.Search(collectionName(project, r.Pipeline), vecs[0], limit)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	var out []Retrieval
	for _, h := range hits {
		p, err := payloadFromMap(h.Payload)
		if err != nil {
			continue
		}
		out = append(out, Retrieval{Score: float64(h.Score), Payload: p})
	}
	return out, nil
}

// Delete removes a project's collection for the given pipeline.
func Delete(q *qdrant.Client, project string, pipeline int) error {
	return q.DeleteCollection(collectionName(project, pipeline))
}

// Status reports the point count of a project's collection.
func Status(q *qdrant.Client, project string, pipeline int) (uint64, error) {
	return q.Count(collectionName(project, pipeline))
}

// collectFiles flattens a list of paths into text files, skipping
// VCS, dependency, and build-output directories and binary files.
func collectFiles(paths []string) ([]string, error) {
	var files []string
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", p, err)
		}
		if !info.IsDir() {
			if isIndexableFile(p) {
				files = append(files, p)
			}
			continue
		}
		err = filepath.WalkDir(p, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				switch d.Name() {
				case ".git", "node_modules", "vendor", ".jig", "third_party",
					"dist", "build", "coverage", "target", "__pycache__",
					".venv", "venv", ".cache", ".next", ".nuxt", ".turbo":
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type().IsRegular() && isIndexableFile(path) {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(files)
	return files, nil
}

func payloadToMap(p Payload) map[string]any {
	b, _ := json.Marshal(p)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

func payloadFromMap(m map[string]any) (Payload, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return Payload{}, err
	}
	var p Payload
	if err := json.Unmarshal(b, &p); err != nil {
		return Payload{}, err
	}
	return p, nil
}
