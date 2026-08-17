package bench

import "testing"

func TestCompareLLM(t *testing.T) {
	a := []LLMResult{
		{ModelFilename: "m.gguf", TestTime: "pp512", AvgTS: 100},
		{ModelFilename: "m.gguf", TestTime: "tg128", AvgTS: 50},
	}
	b := []LLMResult{
		{ModelFilename: "m.gguf", TestTime: "pp512", AvgTS: 120},
		{ModelFilename: "m.gguf", TestTime: "tg128", AvgTS: 40},
		{ModelFilename: "other.gguf", TestTime: "pp512", AvgTS: 999}, // absent from a
	}

	rows := CompareLLM(a, b)
	if len(rows) != 2 {
		t.Fatalf("len = %d, want 2 (only aligned pairs)", len(rows))
	}

	byTest := map[string]CompareRow{}
	for _, r := range rows {
		byTest[r.Test] = r
	}

	pp := byTest["pp512"]
	if pp.AvgTSA != 100 || pp.AvgTSB != 120 || pp.DeltaPct != 20 {
		t.Errorf("pp512 = %+v, want delta +20%%", pp)
	}
	tg := byTest["tg128"]
	if tg.AvgTSA != 50 || tg.AvgTSB != 40 || tg.DeltaPct != -20 {
		t.Errorf("tg128 = %+v, want delta -20%%", tg)
	}
}

func TestCompareLLMZeroBaseline(t *testing.T) {
	a := []LLMResult{{ModelFilename: "m", TestTime: "tg128", AvgTS: 0}}
	b := []LLMResult{{ModelFilename: "m", TestTime: "tg128", AvgTS: 10}}
	rows := CompareLLM(a, b)
	if len(rows) != 1 || rows[0].DeltaPct != 0 {
		t.Errorf("zero baseline should yield 0 delta, got %+v", rows)
	}
}
