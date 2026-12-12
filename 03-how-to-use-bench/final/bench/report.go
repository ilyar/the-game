package bench

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Trial struct {
	ID     string
	Task   string `json:"task_checksum"`
	Config struct {
		Agent struct {
			Model string `json:"model_name"`
		}
		Multiplier float64 `json:"agent_timeout_multiplier"`
	}
	Execution struct {
		Start time.Time `json:"started_at"`
		End   time.Time `json:"finished_at"`
	} `json:"agent_execution"`
	Verifier struct{ Rewards struct{ Reward *float64 } } `json:"verifier_result"`
	Error    struct {
		Kind string `json:"exception_type"`
	} `json:"exception_info"`
}

type Stats struct {
	Calls, Successful, Known, Input, Output, Cached, CacheReports int
}

func (s Stats) Cost(input, cached, output float64) (float64, bool) {
	if s.Calls == 0 || s.Known != s.Calls || input < 0 || cached < 0 || output < 0 || (input != cached && s.CacheReports != s.Calls) {
		return 0, false
	}
	return (float64(s.Input-s.Cached)*input + float64(s.Cached)*cached + float64(s.Output)*output) / 1e6, true
}

func Metrics(file string) (map[string]Stats, error) {
	events := map[string]map[int]Event{}
	stats := map[string]Stats{}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var ev Event
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			return nil, err
		}
		if events[ev.Agent] == nil {
			events[ev.Agent] = map[int]Event{}
		}
		events[ev.Agent][ev.ID] = ev
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	for name, requests := range events {
		s := Stats{Calls: len(requests)}
		for _, e := range requests {
			if e.Status != 200 {
				continue
			}
			s.Successful++
			if e.Usage == nil {
				continue
			}
			s.Known++
			s.Input += e.Usage.Input
			s.Output += e.Usage.Output
			if n := e.Usage.Details.Cached; n != nil {
				s.CacheReports++
				s.Cached += *n
			}
		}
		stats[name] = s
	}
	return stats, nil
}

type Row struct {
	Name  string
	Trial Trial
	Stats Stats
}

func Read(dir string) ([]Row, error) {
	metrics, err := Metrics(filepath.Join(dir, "metrics.jsonl"))
	if err != nil {
		return nil, err
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*", "sound-change-cascade__*", "result.json"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no completed trials in %s", dir)
	}
	var rows []Row
	seen := map[string]bool{}
	for _, p := range paths {
		name := filepath.Base(filepath.Dir(filepath.Dir(p)))
		if seen[name] {
			return nil, fmt.Errorf("multiple trials for %s in %s", name, dir)
		}
		seen[name] = true
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var t Trial
		if err = json.Unmarshal(data, &t); err != nil {
			return nil, err
		}
		if t.ID == "" || t.Task == "" || !strings.HasPrefix(t.Config.Agent.Model, "openai/") {
			return nil, fmt.Errorf("invalid trial %s", p)
		}
		rows = append(rows, Row{name, t, metrics[name]})
	}
	order := map[string]int{}
	for i, agent := range Agents {
		order[agent.Name] = i
	}
	slices.SortStableFunc(rows, func(a, b Row) int { return order[a.Name] - order[b.Name] })
	return rows, nil
}

func Score(scores []float64) (mean float64, stable string) {
	var sum float64
	for _, score := range scores {
		sum += score
	}
	stable = "-"
	if len(scores) == 3 {
		stable = "0"
		if sum == 3 {
			stable = "1"
		}
	}
	if len(scores) > 0 {
		mean = sum / float64(len(scores))
	}
	return
}
