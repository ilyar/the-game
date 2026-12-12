package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workshop/bench"
)

func TestSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(file, []byte("OPENAI_MODEL=\"<MODEL>\"\nOPENAI_API_KEY=test-key\nOPENAI_BASE_URL=https://api.openai.com/v1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"OPENAI_MODEL", "OPENAI_API_KEY", "OPENAI_BASE_URL"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	model, key, err := settings(file)
	if err != nil || model != bench.OpenAIModel || key != "test-key" {
		t.Fatal("did not read dotenv or resolve default model")
	}
	t.Setenv("OPENAI_MODEL", "custom")
	model, _, err = settings(file)
	if err != nil || model != "custom" {
		t.Fatal("environment should override the file")
	}
	t.Setenv("OPENAI_BASE_URL", "http://example.invalid/v1")
	if _, _, err := settings(file); err == nil {
		t.Fatal("unexpected upstream accepted")
	}
}

func TestPilotOrderAndChecks(t *testing.T) {
	const pilot = "../../testdata/pilot"
	rows, err := bench.Read(pilot)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config{"qwen3.5:4b", 60, rows[0].Trial.Task}
	ordered, err := checkRun(pilot, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range ordered {
		names = append(names, r.Name)
	}
	if strings.Join(names, ",") != "opencode,google,microsoft,local-harness,local-freehand" {
		t.Fatal(names)
	}
	cfg.Seconds++
	if _, err := checkRun(pilot, cfg); err == nil {
		t.Fatal("different time limits accepted")
	}
}

func TestRejectInvalidTrial(t *testing.T) {
	const pilot = "../../testdata/pilot"
	paths, err := filepath.Glob(pilot + "/opencode/*/result.json")
	if err != nil || len(paths) != 1 {
		t.Fatal(paths, err)
	}
	data, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	rows, err := bench.Read(pilot)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config{"qwen3.5:4b", 60, rows[0].Trial.Task}
	dir := t.TempDir()
	path := filepath.Join(dir, "opencode", "sound-change-cascade__example")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		status, replace, with string
		valid                 bool
	}{
		{"200", "", "", true},
		{"401", "", "", false},
		{"200", "AgentTimeoutError", "RuntimeError", false},
		{"200", "\"reward\": 0.0", "\"reward\": null", false},
	} {
		if err := os.WriteFile(filepath.Join(dir, "metrics.jsonl"), []byte(`{"Agent":"opencode","ID":1,"Status":`+tc.status+"}\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "result.json"), []byte(strings.Replace(string(data), tc.replace, tc.with, 1)), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := checkRun(dir, cfg); (err == nil) != tc.valid {
			t.Fatal(tc, err)
		}
	}
}

func TestStepOrder(t *testing.T) {
	dir := t.TempDir()
	if err := measure(dir, config{}, "", "google", 1); err == nil || !strings.Contains(err.Error(), "opencode") {
		t.Fatal(err)
	}
	if err := measure(dir, config{}, "", "all", 1); err == nil || !strings.Contains(err.Error(), "OPENAI_API_KEY") {
		t.Fatal(err)
	}
	if err := summary(dir, config{}, 1); err == nil {
		t.Fatal("missing trials accepted")
	}
}
