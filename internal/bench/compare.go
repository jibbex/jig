package bench

import "sort"

// CompareRow is one aligned metric pair from two runs.
type CompareRow struct {
	Model    string  `json:"model"`
	Test     string  `json:"test"`
	AvgTSA   float64 `json:"avg_ts_a"`
	AvgTSB   float64 `json:"avg_ts_b"`
	DeltaPct float64 `json:"delta_pct"`
}

type llmKey struct{ model, test string }

// CompareLLM aligns two result sets by (model, test) and diffs token
// throughput. A positive delta means run B is faster than run A.
func CompareLLM(a, b []LLMResult) []CompareRow {
	am := indexLLM(a)
	bm := indexLLM(b)

	var rows []CompareRow
	for key, av := range am {
		bv, ok := bm[key]
		if !ok {
			continue
		}
		delta := 0.0
		if av.AvgTS != 0 {
			delta = (bv.AvgTS - av.AvgTS) / av.AvgTS * 100
		}
		rows = append(rows, CompareRow{
			Model:    av.ModelFilename,
			Test:     av.TestTime,
			AvgTSA:   av.AvgTS,
			AvgTSB:   bv.AvgTS,
			DeltaPct: delta,
		})
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Model != rows[j].Model {
			return rows[i].Model < rows[j].Model
		}
		return rows[i].Test < rows[j].Test
	})
	return rows
}

func indexLLM(results []LLMResult) map[llmKey]LLMResult {
	m := make(map[llmKey]LLMResult)
	for _, r := range results {
		m[llmKey{model: r.ModelFilename, test: r.TestTime}] = r
	}
	return m
}
