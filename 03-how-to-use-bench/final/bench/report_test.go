package bench

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestScore(t *testing.T) {
	for _, test := range []struct {
		scores []float64
		mean   float64
		stable string
	}{
		{[]float64{1}, 1, "-"},
		{[]float64{1, 0, 1}, 2.0 / 3, "0"},
		{[]float64{1, 1, 1}, 1, "1"},
	} {
		mean, stable := Score(test.scores)
		t.Logf("%v pass@1=%.3f pass^3=%s", test.scores, mean, stable)
		if mean != test.mean || stable != test.stable {
			t.Fatal(test.scores)
		}
	}
}

func TestPrice(t *testing.T) {
	s := Stats{Calls: 1, Known: 1, Input: 1000, Output: 100, Cached: 600, CacheReports: 1}
	price, ok := s.Cost(2, .5, 8)
	if !ok || price != .0019 {
		t.Fatal(price)
	}
	t.Logf("cost=$%.4f", price)
	s.Calls++
	if _, ok := s.Cost(2, .5, 8); ok {
		t.Fatal("missing reply was counted as free")
	}
}
func TestMetrics(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics.jsonl")
	data := `{"Agent":"a","ID":1}
{"Agent":"a","ID":1,"Status":200,"Usage":{"prompt_tokens":12,"completion_tokens":4}}
{"Agent":"a","ID":2}
{"Agent":"b","ID":1,"Status":200,"Usage":{"prompt_tokens":99}}
`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	rows, err := Metrics(path)
	if err != nil {
		t.Fatal(err)
	}
	a := rows["a"]
	if a.Calls != 2 || a.Known != 1 || a.Input != 12 || a.Output != 4 {
		t.Fatal(a)
	}
	t.Log(fmt.Sprintf("requests=%d usage=%d", a.Calls, a.Known))
}

func TestPilot(t *testing.T) {
	rows, err := Read("../testdata/pilot")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 {
		t.Fatal("expected five participants")
	}
	for _, row := range rows {
		trial := row.Trial
		reward := trial.Verifier.Rewards.Reward
		if trial.Task != rows[0].Trial.Task || trial.Error.Kind != "AgentTimeoutError" || reward == nil || *reward != 0 {
			t.Fatal(row.Name, "unexpected verification result")
		}
		if row.Stats.Calls != 2 || row.Stats.Known != 1 {
			t.Fatal(row.Name, row.Stats)
		}
	}
}
