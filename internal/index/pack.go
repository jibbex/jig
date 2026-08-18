package index

// ContextPack is a context pack: the retrieved chunks for one task,
// each with provenance so an agent can trace a fact to its source.
type ContextPack struct {
	Project   string      `json:"project"`
	Task      string      `json:"task"`
	Pipeline  int         `json:"pipeline"`
	Retrieval []Retrieval `json:"retrieval"`
}

// Pack assembles a context pack for a task by retrieving the nearest
// chunks through the given retriever.
func Pack(r *Retriever, project, task string, limit int) (*ContextPack, error) {
	hits, err := r.Query(project, task, limit)
	if err != nil {
		return nil, err
	}
	return &ContextPack{
		Project:   project,
		Task:      task,
		Pipeline:  r.Pipeline,
		Retrieval: hits,
	}, nil
}
