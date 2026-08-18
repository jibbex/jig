package index

import "testing"

func TestPack(t *testing.T) {
	fq, qc := newFakeQdrant(t)
	ec := newFakeEmbed(t, 2)

	fq.searchHits = []map[string]any{{
		"id":    uint64(1),
		"score": float32(0.8),
		"payload": map[string]any{
			"project":   "proj",
			"path":      "docs/specs/a.md",
			"doc_type":  "spec",
			"chunk_idx": 0,
			"text":      "chunk text",
		},
	}}

	r := &Retriever{Embed: ec, Qdrant: qc, Pipeline: 3}
	pack, err := Pack(r, "proj", "the task", 5)
	if err != nil {
		t.Fatalf("Pack: %v", err)
	}
	if pack.Project != "proj" || pack.Task != "the task" || pack.Pipeline != 3 {
		t.Errorf("pack = %+v", pack)
	}
	if len(pack.Retrieval) != 1 || pack.Retrieval[0].Payload.Path != "docs/specs/a.md" {
		t.Errorf("retrieval = %+v", pack.Retrieval)
	}
}
