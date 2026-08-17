package model

import (
	"encoding/json"
	"fmt"
	"os"
)

// writeMeta serialises a model's sidecar metadata next to the model
// file. The write goes to a temporary file first so an interrupted
// run cannot leave a half-written sidecar beside a valid model.
func writeMeta(path string, m *ModelMeta) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal meta: %w", err)
	}
	data = append(data, '\n')

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func loadMeta(path string) (*ModelMeta, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	m := &ModelMeta{}
	if err := json.Unmarshal(data, m); err != nil {
		return nil, fmt.Errorf("parse meta %s: %w", path, err)
	}
	return m, nil
}
