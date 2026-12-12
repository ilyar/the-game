package main

import (
	"crypto/rand"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"workshop/bench"
)

func main() {
	task := flag.String("task", "", "path to sound-change-cascade")
	jobs := flag.String("jobs", "jobs/run-1", "new directory for one repetition")
	seconds := flag.Int("seconds", 120, "agent execution limit")
	only := flag.String("agent", "", "run only this agent")
	ollama := flag.Bool("ollama", false, "use qwen3.5:4b on local Ollama")
	bin := flag.String("bin", "", "directory with prepared binaries and adapters")
	standard := flag.Bool("standard", false, "use the workshop OpenAI reasoning and output limits")
	flag.Parse()
	if filepath.Base(*task) != "sound-change-cascade" || *seconds < 1 || *seconds > 28800 {
		log.Fatal("expected -task path/to/sound-change-cascade and 1..28800 seconds")
	}
	if _, err := os.Stat(filepath.Join(*task, "task.toml")); err != nil {
		log.Fatal(err)
	}
	model, key, base := os.Getenv("OPENAI_MODEL"), os.Getenv("OPENAI_API_KEY"), os.Getenv("OPENAI_BASE_URL")
	if err := os.Unsetenv("OPENAI_API_KEY"); err != nil {
		log.Fatal(err)
	}
	if base == "" {
		base = bench.OpenAIBase
	}
	if *standard && (*ollama || base != bench.OpenAIBase) {
		log.Fatal("-standard requires the OpenAI API")
	}
	if *ollama {
		model, key, base = "qwen3.5:4b", "ollama", "http://127.0.0.1:11434/v1"
	}
	if key == "" || model == "" {
		log.Fatal("set OPENAI_API_KEY and OPENAI_MODEL or use -ollama")
	}
	for name, path := range map[string]string{
		"opencode": os.Getenv("OPENCODE_BINARY"), "google": os.Getenv("OPENCODE_BINARY"),
		"local-harness": filepath.Join(*bin, "terminal-agent"), "local-freehand": filepath.Join(*bin, "freehand-agent"),
	} {
		if *only != "" && *only != name {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
			log.Fatalf("%s: check OPENCODE_BINARY and run bash build.sh before starting", name)
		}
	}
	bridge, err := exec.Command("docker", "network", "inspect", "bridge", "--format", "{{(index .IPAM.Config 0).Gateway}}").Output()
	if err != nil {
		log.Fatal(err)
	}
	host := strings.TrimSpace(string(bridge))
	if !net.ParseIP(host).IsPrivate() {
		log.Fatal("expected a private Docker bridge address")
	}
	adapters := *bin
	if adapters == "" {
		adapters = "../../integrations/harbor"
	} else {
		if err := os.Setenv("WORKSHOP_BIN_DIR", *bin); err != nil {
			log.Fatal(err)
		}
	}
	plugin, err := filepath.Abs(adapters)
	if err != nil {
		log.Fatal(err)
	}
	ran := false
	for _, a := range bench.Agents {
		if *only != "" && *only != a.Name {
			continue
		}
		ran = true
		if _, err := os.Stat(filepath.Join(*jobs, a.Name)); !os.IsNotExist(err) {
			log.Fatal("choose a fresh directory for ", a.Name)
		}
		if err := os.MkdirAll(*jobs, 0700); err != nil {
			log.Fatal(err)
		}
		meter := &bench.Meter{Model: model, Key: key, Upstream: base, Token: rand.Text(), Agent: a.Name, Trial: filepath.Base(*jobs), File: filepath.Join(*jobs, "metrics.jsonl"), Ollama: *ollama, Standard: *standard}
		if err := run(meter, host, plugin, *jobs, *task, a.Adapter, *seconds); err != nil {
			log.Fatal(err)
		}
	}
	if !ran {
		log.Fatal("unknown agent")
	}
}
func run(m *bench.Meter, host, plugin, jobs, task, adapter string, seconds int) error {
	listener, err := net.Listen("tcp", host+":0")
	if err != nil {
		return err
	}
	server := http.Server{Handler: m}
	go server.Serve(listener)
	defer server.Close()
	base := "http://" + listener.Addr().String() + "/v1"
	args := []string{"run", "-p", task, "-a", adapter, "-m", "openai/" + m.Model, "--jobs-dir", jobs, "--job-name", m.Agent, "--agent-timeout-multiplier", strconv.FormatFloat(float64(seconds)/28800, 'g', -1, 64)}
	if m.Agent == "microsoft" {
		// Harbor reserves reasoning_effort. The meter sets it on the actual API request.
		if m.Standard && m.Model == bench.OpenAIModel {
			args = append(args, "--ak", `pricing_per_token={"input":7.5e-7,"cached_input":7.5e-8,"output":4.5e-6}`)
		}
		args = append(args, "--ak", "provider=openai-chat", "--ak", "api_base="+base, "--ae", "OPENAI_API_KEY=${OPENAI_API_KEY}")
	}
	cmd := exec.Command("harbor", args...)
	cmd.Env = append(os.Environ(), "LITELLM_LOCAL_MODEL_COST_MAP=True", "PYTHONPATH="+plugin, "OPENAI_API_KEY="+m.Token, "OPENAI_BASE_URL="+base, "OPENAI_MODEL="+m.Model, fmt.Sprintf("WORKSHOP_SECONDS=%d", seconds))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
