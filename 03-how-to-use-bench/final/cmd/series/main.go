// Command series runs one controlled Terminal-Bench comparison from the workshop's final directory.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
	"workshop/bench"
)

func settings(file string) (model, key string, err error) {
	var values map[string]string
	if file != "" {
		values, err = godotenv.Read(file)
		if err != nil {
			return "", "", err
		}
	}
	get := func(name string) string {
		if v, ok := os.LookupEnv(name); ok {
			return strings.TrimSpace(v)
		}
		return strings.TrimSpace(values[name])
	}
	if base := strings.TrimRight(get("OPENAI_BASE_URL"), "/"); base != "" && base != bench.OpenAIBase {
		return "", "", fmt.Errorf("OPENAI_BASE_URL must be %s", bench.OpenAIBase)
	}
	model = get("OPENAI_MODEL")
	if model == "" || model == "<MODEL>" {
		model = bench.OpenAIModel
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`).MatchString(model) {
		return "", "", fmt.Errorf("set OPENAI_MODEL to the API model ID without a provider prefix")
	}
	return model, get("OPENAI_API_KEY"), nil
}

// Accept a prefix of the requested order. A timeout counts only when the verifier scored it.
func checkRun(dir string, cfg config) ([]bench.Row, error) {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil, nil
	}
	rows, err := bench.Read(dir)
	if err != nil {
		return nil, err
	}
	if len(rows) > len(bench.Agents) {
		return nil, fmt.Errorf("unexpected trials in %s", dir)
	}
	for i, row := range rows {
		name := bench.Agents[i].Name
		if row.Name != name {
			return nil, fmt.Errorf("missing %s in %s", name, dir)
		}
		t := row.Trial
		if t.Task != cfg.Checksum || t.Config.Agent.Model != "openai/"+cfg.Model || math.Round(t.Config.Multiplier*28800) != float64(cfg.Seconds) {
			return nil, fmt.Errorf("%s: different task, model or timeout", name)
		}
		r := t.Verifier.Rewards.Reward
		if r == nil || (*r != 0 && *r != 1) || (t.Error.Kind != "" && t.Error.Kind != "AgentTimeoutError") || row.Stats.Successful == 0 {
			return nil, fmt.Errorf("%s: incomplete (%s), inspect %s/%s and metrics.jsonl", name, t.Error.Kind, dir, name)
		}
	}
	return rows, nil
}

func display(rows []bench.Row) {
	base := rows[0]
	fmt.Printf("%-16s %6s %8s %8s %10s %s\n", "agent", "reward", "Δreward", "seconds", "usage/req", "status")
	for _, row := range rows {
		t := row.Trial
		status := t.Error.Kind
		if status == "" {
			status = "verified"
		}
		elapsed := "-"
		if !t.Execution.Start.IsZero() && !t.Execution.End.IsZero() {
			elapsed = fmt.Sprintf("%.2f", t.Execution.End.Sub(t.Execution.Start).Seconds())
		}
		r := *t.Verifier.Rewards.Reward
		fmt.Printf("%-16s %6.0f %+8.0f %8s %10s %s\n", row.Name, r, r-*base.Trial.Verifier.Rewards.Reward, elapsed, fmt.Sprintf("%d/%d", row.Stats.Known, row.Stats.Calls), status)
	}
}

func csv(dir, model, dest string, runs ...string) error {
	var args []string
	if model == bench.OpenAIModel {
		args = []string{"-input", "0.75", "-cached", "0.075", "-output", "4.50"}
	}
	var output bytes.Buffer
	if err := command(&output, filepath.Join(dir, "bin/report"), append(args, runs...)...); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, dest), output.Bytes(), 0600)
}

func measure(dir string, cfg config, key, step string, n int) error {
	runDir := filepath.Join(dir, fmt.Sprintf("run-%d", n))
	rows, err := checkRun(runDir, cfg)
	if err != nil {
		return err
	}
	if len(rows) == len(bench.Agents) {
		return fmt.Errorf("already complete: %s", runDir)
	}
	next := bench.Agents[len(rows)].Name
	if step != next && step != "all" {
		return fmt.Errorf("next step: %s", next)
	}
	if key == "" || strings.HasPrefix(key, "<") {
		return fmt.Errorf("set OPENAI_API_KEY")
	}
	bin := filepath.Join(dir, "bin")
	for _, agent := range bench.Agents[len(rows):] {
		fmt.Printf("run-%d: %s, %s, %ds\n", n, agent.Name, cfg.Model, cfg.Seconds)
		cmd := exec.Command(filepath.Join(bin, "bench"), "-standard", "-bin", bin, "-task", filepath.Join(dir, "terminal-bench", taskPath), "-jobs", runDir, "-seconds", strconv.Itoa(cfg.Seconds), "-agent", agent.Name)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		cmd.Env = append(os.Environ(), "OPENCODE_BINARY="+filepath.Join(bin, "opencode"), "OPENAI_BASE_URL="+bench.OpenAIBase, "OPENAI_MODEL="+cfg.Model, "OPENAI_API_KEY="+key)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w, see %s", agent.Name, err, runDir)
		}
		before := len(rows)
		rows, err = checkRun(runDir, cfg)
		if err != nil {
			return err
		}
		if len(rows) != before+1 {
			return fmt.Errorf("expected a single new trial for %s", agent.Name)
		}
		table := fmt.Sprintf("run-%d.csv", n)
		if err := csv(dir, cfg.Model, table, runDir); err != nil {
			return err
		}
		if agent.Name == "opencode" {
			if err := copyFile(filepath.Join(dir, table), filepath.Join(runDir, "baseline.csv"), 0600); err != nil {
				return err
			}
		}
		display(rows)
		if step != "all" {
			break
		}
	}
	return nil
}

func summary(dir string, cfg config, n int) error {
	var runs []string
	successes := make([]float64, len(bench.Agents))
	for i := 1; i <= n; i++ {
		path := filepath.Join(dir, fmt.Sprintf("run-%d", i))
		rows, err := checkRun(path, cfg)
		if err != nil {
			return err
		}
		if len(rows) != len(bench.Agents) {
			return fmt.Errorf("incomplete: %s", path)
		}
		fmt.Printf("run-%d\n", i)
		display(rows)
		for j, row := range rows {
			successes[j] += *row.Trial.Verifier.Rewards.Reward
		}
		runs = append(runs, path)
	}
	if err := csv(dir, cfg.Model, "summary.csv", runs...); err != nil {
		return err
	}
	for i, agent := range bench.Agents {
		fmt.Printf("%-16s %.0f/%d  Δpass@1=%+.1f pp\n", agent.Name, successes[i], n, 100*(successes[i]-successes[0])/float64(n))
	}
	fmt.Println(filepath.Join(dir, "summary.csv"))
	return nil
}

func main() {
	log.SetFlags(0)
	name := flag.String("series", "openai", "directory name under jobs")
	n := flag.Int("run", 1, "repetition to run, or number of repetitions to report")
	limit := flag.Int("seconds", 600, "agent timeout for prepare")
	file := flag.String("env", "", "optional dotenv file (environment takes precedence)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "go run ./cmd/series [flags] prepare|opencode|google|microsoft|local-harness|local-freehand|all|report")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 || *n < 1 || *n > 3 || *limit < 1 || *limit > 28800 || !regexp.MustCompile(`^[a-zA-Z0-9_-]+$`).MatchString(*name) {
		flag.Usage()
		os.Exit(2)
	}
	step := flag.Arg(0)
	flag.Visit(func(f *flag.Flag) {
		if (f.Name == "seconds" && step != "prepare") || (f.Name == "run" && step == "prepare") {
			log.Fatalf("-%s does not apply to %s", f.Name, step)
		}
	})
	dir, err := filepath.Abs(filepath.Join("jobs", *name))
	if err != nil {
		log.Fatal(err)
	}
	var model, key string
	if step != "report" {
		model, key, err = settings(*file)
		if err != nil {
			log.Fatal(err)
		}
	}
	// Dependency installation, Docker controls and reports never need the upstream key.
	if err := os.Unsetenv("OPENAI_API_KEY"); err != nil {
		log.Fatal(err)
	}
	if err := os.Setenv("LITELLM_LOCAL_MODEL_COST_MAP", "True"); err != nil {
		log.Fatal(err)
	}
	if err := os.Setenv("PATH", filepath.Join(dir, "venv/bin")+":"+os.Getenv("PATH")); err != nil {
		log.Fatal(err)
	}
	if step == "prepare" {
		if err := prepare(dir, config{Model: model, Seconds: *limit}); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("ready: %s, %s, %ds\n", dir, model, *limit)
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, "series.json"))
	if err != nil {
		log.Fatal("run prepare first: ", err)
	}
	var cfg config
	if err := json.Unmarshal(data, &cfg); err != nil {
		log.Fatal(err)
	}
	if step == "report" {
		err = summary(dir, cfg, *n)
	} else {
		if model != cfg.Model {
			log.Fatal("OPENAI_MODEL changed; start a new -series")
		}
		err = measure(dir, cfg, key, step, *n)
	}
	if err != nil {
		log.Fatal(err)
	}
}
