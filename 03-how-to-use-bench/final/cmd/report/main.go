package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"workshop/bench"
)

func main() {
	input := flag.Float64("input", -1, "USD per million regular input tokens")
	cached := flag.Float64("cached", -1, "USD per million cached input tokens")
	output := flag.Float64("output", -1, "USD per million output tokens")
	flag.Parse()
	if flag.NArg() == 0 {
		log.Fatal("supply one or three job directories")
	}
	w := csv.NewWriter(os.Stdout)
	w.Write([]string{"trial", "agent", "model", "limit", "seconds", "status", "reward", "requests", "usage_reports", "known_input", "known_output", "cache_hit", "usd", "task_checksum"})
	scores := map[string][]float64{}
	ids := map[string]bool{}
	var agents []string
	var reference string
	for _, dir := range flag.Args() {
		rows, err := bench.Read(dir)
		if err != nil {
			log.Fatal(err)
		}
		for _, row := range rows {
			t, s, name := row.Trial, row.Stats, row.Name
			if ids[t.ID] {
				log.Fatal("duplicate trial ", t.ID)
			}
			ids[t.ID] = true
			limit := fmt.Sprintf("%.0f", 28800*t.Config.Multiplier)
			key := t.Task + "/" + t.Config.Agent.Model + "/" + limit
			if reference != "" && reference != key {
				log.Fatal("different task, model or limit")
			}
			reference = key
			if !slices.Contains(agents, name) {
				agents = append(agents, name)
			}
			status := t.Error.Kind
			if status == "" {
				status = "verified"
			}
			reward, cost, hit, seconds := "", "", "", ""
			if r := t.Verifier.Rewards.Reward; r != nil {
				reward = fmt.Sprint(*r)
				if status == "verified" || status == "AgentTimeoutError" {
					scores[name] = append(scores[name], *r)
				}
			} else if status == "verified" {
				status = "missing"
			}
			if !t.Execution.Start.IsZero() && !t.Execution.End.IsZero() {
				seconds = fmt.Sprintf("%.2f", t.Execution.End.Sub(t.Execution.Start).Seconds())
			}
			if price, ok := s.Cost(*input, *cached, *output); ok {
				cost = fmt.Sprintf("%.6f", price)
			}
			if s.Input > 0 && s.CacheReports == s.Calls {
				hit = fmt.Sprintf("%.4f", float64(s.Cached)/float64(s.Input))
			}
			w.Write([]string{t.ID, name, t.Config.Agent.Model, limit, seconds, status, reward, strconv.Itoa(s.Calls), strconv.Itoa(s.Known), strconv.Itoa(s.Input), strconv.Itoa(s.Output), hit, cost, t.Task})
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		log.Fatal(err)
	}
	for _, name := range agents {
		if len(scores[name]) != flag.NArg() {
			fmt.Fprintln(os.Stderr, name, "incomplete")
			continue
		}
		mean, stable := bench.Score(scores[name])
		fmt.Fprintf(os.Stderr, "%s n=%d pass@1=%.3f pass^3=%s\n", name, len(scores[name]), mean, stable)
	}
}
