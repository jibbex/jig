package bench

import (
	"encoding/json"
	"testing"
)

func TestParseLLMParams(t *testing.T) {
	p, err := parseLLMParams(map[string]any{
		"models":       []any{"m1", "m2"},
		"n_prompt":     256,
		"n_gen":        64,
		"batch_size":   1024,
		"n_gpu_layers": 32,
		"repetitions":  3,
	})
	if err != nil {
		t.Fatalf("parseLLMParams: %v", err)
	}
	if len(p.Models) != 2 || p.Models[0] != "m1" {
		t.Errorf("Models = %v", p.Models)
	}
	if p.NPrompt != 256 || p.NGen != 64 || p.BatchSize != 1024 || p.NGPULayers != 32 || p.Repetitions != 3 {
		t.Errorf("params = %+v", p)
	}
}

func TestParseLLMParamsDefaults(t *testing.T) {
	p, err := parseLLMParams(map[string]any{"models": []any{"m1"}})
	if err != nil {
		t.Fatalf("parseLLMParams: %v", err)
	}
	if p.NPrompt != defaultNPrompt || p.NGen != defaultNGen || p.BatchSize != defaultBatchSize {
		t.Errorf("defaults not applied: %+v", p)
	}
}

func TestParseLLMParamsRequiresModels(t *testing.T) {
	if _, err := parseLLMParams(map[string]any{}); err == nil {
		t.Fatal("missing models should error")
	}
	if _, err := parseLLMParams(map[string]any{"models": []any{}}); err == nil {
		t.Fatal("empty models should error")
	}
}

func TestLlamaBenchArgs(t *testing.T) {
	p := llmParams{Models: []string{"m"}, NPrompt: 256, NGen: 64, BatchSize: 1024, NGPULayers: 32, Repetitions: 3}
	args := llamaBenchArgs("/path/to/m.gguf", p)

	want := []string{
		"-m", "/path/to/m.gguf",
		"-p", "256",
		"-n", "64",
		"-b", "1024",
		"-ngl", "32",
		"-r", "3",
		"-o", "jsonl",
	}
	if len(args) != len(want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Errorf("args[%d] = %q, want %q", i, args[i], want[i])
		}
	}
}

func TestParseLlamaBenchJSONL(t *testing.T) {
	in := "some banner line\n" +
		`{"model_filename":"a.gguf","model_size":1000000000,"backends":"SYCL","n_gpu_layers":99,"n_prompt":512,"n_gen":128,"test_time":"pp512","avg_ts":123.45,"stddev_ts":1.2,"build_commit":"b10217"}` + "\n" +
		`{"model_filename":"a.gguf","test_time":"tg128","avg_ts":45.6}` + "\n"

	results, err := parseLlamaBenchJSONL(in)
	if err != nil {
		t.Fatalf("parseLlamaBenchJSONL: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("len = %d, want 2", len(results))
	}
	if results[0].ModelFilename != "a.gguf" || results[0].TestTime != "pp512" {
		t.Errorf("results[0] = %+v", results[0])
	}
	if results[0].AvgTS != 123.45 || results[0].Backend != "SYCL" || results[0].NGPULayers != 99 {
		t.Errorf("results[0] fields = %+v", results[0])
	}
	if results[0].ModelSize != 1000000000 {
		t.Errorf("model_size = %d", results[0].ModelSize)
	}
	if results[1].TestTime != "tg128" || results[1].AvgTS != 45.6 {
		t.Errorf("results[1] = %+v", results[1])
	}
}

// A loaded run carries Results as untyped JSON; LLMResults must recover
// the concrete, typed values including int64 fields.
func TestLLMResultsRoundTrip(t *testing.T) {
	run := &Run{Results: []LLMResult{
		{ModelFilename: "a.gguf", TestTime: "pp512", AvgTS: 12.5, ModelSize: 1234567890123},
	}}

	data, err := json.Marshal(run)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var loaded Run
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	results, err := loaded.LLMResults()
	if err != nil {
		t.Fatalf("LLMResults: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len = %d, want 1", len(results))
	}
	if results[0].AvgTS != 12.5 || results[0].ModelSize != 1234567890123 {
		t.Errorf("round-tripped result = %+v", results[0])
	}
}

func TestGetStringList(t *testing.T) {
	if got, ok := getStringList(map[string]any{"a": "x"}, "a"); !ok || len(got) != 1 || got[0] != "x" {
		t.Errorf("single string: %v %v", got, ok)
	}
	if got, ok := getStringList(map[string]any{"a": []any{"x", "y"}}, "a"); !ok || len(got) != 2 {
		t.Errorf("list: %v %v", got, ok)
	}
	if _, ok := getStringList(map[string]any{}, "a"); ok {
		t.Error("missing key should be !ok")
	}
}

func TestGetInt(t *testing.T) {
	m := map[string]any{"a": 7, "b": int64(8), "c": float64(9)}
	if getInt(m, "a", 0) != 7 || getInt(m, "b", 0) != 8 || getInt(m, "c", 0) != 9 {
		t.Error("getInt failed to read integer-like values")
	}
	if getInt(m, "missing", 42) != 42 {
		t.Error("getInt should return the default for a missing key")
	}
}
