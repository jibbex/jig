package index

// Chunker splits documents into size-bounded, overlapping chunks so a
// document larger than the embedding model's window is still indexable.
type Chunker struct {
	MaxChars int
	Overlap  int
}

// DefaultChunker returns a chunker sized for the default 512-token
// embedding model (bge-small-en-v1.5). Dense source tokenizes to ~1.5
// characters per token, so 500 characters stay well under the limit
// while remaining large enough to carry useful context.
func DefaultChunker() Chunker {
	return Chunker{MaxChars: 500, Overlap: 50}
}

// Split partitions text into chunks of at most MaxChars characters,
// each sharing Overlap characters with its successor. A fixed window is
// used: a simple, deterministic first cut rather than a semantic split.
func (c Chunker) Split(text string) []string {
	if text == "" {
		return nil
	}
	if c.MaxChars <= 0 || len(text) <= c.MaxChars {
		return []string{text}
	}

	step := c.MaxChars - c.Overlap
	if step <= 0 {
		step = c.MaxChars
	}

	var chunks []string
	for start := 0; start < len(text); start += step {
		end := start + c.MaxChars
		if end > len(text) {
			end = len(text)
		}
		chunks = append(chunks, text[start:end])
	}
	return chunks
}
