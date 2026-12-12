package main

import (
	"debug/elf"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"workshop/bench"
)

const (
	taskPath  = "tasks/sound-change-cascade"
	revision  = "452bf305c6daa62fc59061d22133a7cbc7c1572e" // Terminal-Bench v4.0.0
	google    = "git+https://github.com/google-research/harness2@6868817518876de8fd170c6a8354daca273b6191"
	microsoft = "git+https://github.com/microsoft/FreeHand@67a968330f376e5b3791e2778caf27cd908c5781"
)

type config struct {
	Model    string
	Seconds  int
	Checksum string
}

func command(stdout io.Writer, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

func run(name string, args ...string) error {
	return command(os.Stdout, name, args...)
}

func copyFile(src, dst string, mode os.FileMode) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, f); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func build(bin, opencode string) error {
	for _, name := range []string{"workshop_agents.py", "upstream.py"} {
		if err := copyFile("../../integrations/harbor/"+name, filepath.Join(bin, name), 0600); err != nil {
			return err
		}
	}
	if err := copyFile(opencode, filepath.Join(bin, "opencode"), 0700); err != nil {
		return err
	}
	// Swap only the demo entry point, without editing the second workshop.
	src, err := filepath.Abs("../../02-how_to_build_a_recursive_agent/final")
	if err != nil {
		return err
	}
	entry, err := filepath.Abs("_harness/terminal.go")
	if err != nil {
		return err
	}
	overlay := filepath.Join(bin, "overlay.json")
	data, err := json.Marshal(map[string]any{"Replace": map[string]string{filepath.Join(src, "main.go"): entry}})
	if err != nil {
		return err
	}
	if err := os.WriteFile(overlay, data, 0600); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"test", "./..."},
		{"-C", src, "test", "."},
		{"build", "-buildvcs=false", "-o", bin, "./cmd/bench", "./cmd/report"},
		{"build", "-buildvcs=false", "-o", filepath.Join(bin, "freehand-agent"), "./cmd/freehand"},
		{"-C", src, "build", "-buildvcs=false", "-overlay", overlay, "-o", filepath.Join(bin, "terminal-agent"), "."},
	} {
		cmd := exec.Command("go", args...)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("go %v: %w", args, err)
		}
	}
	return nil
}

func control(dir, task, agent string, want float64) (string, error) {
	if err := run("harbor", "run", "-p", task, "-a", agent, "--jobs-dir", dir, "--job-name", agent); err != nil {
		return "", err
	}
	paths, err := filepath.Glob(filepath.Join(dir, agent, "sound-change-cascade__*", "result.json"))
	if err != nil || len(paths) != 1 {
		return "", fmt.Errorf("expected one trial in %s/%s", dir, agent)
	}
	data, err := os.ReadFile(paths[0])
	if err != nil {
		return "", err
	}
	var t bench.Trial
	if err := json.Unmarshal(data, &t); err != nil {
		return "", err
	}
	r := t.Verifier.Rewards.Reward
	if t.Task == "" || t.Error.Kind != "" || r == nil || *r != want {
		return "", fmt.Errorf("%s: expected reward %.0f, see %s", agent, want, paths[0])
	}
	fmt.Printf("%s reward=%.0f\n", agent, *r)
	return t.Task, nil
}

func prepare(dir string, cfg config) error {
	opencode := os.Getenv("OPENCODE_BINARY")
	if opencode == "" {
		path, err := exec.LookPath("opencode")
		if err != nil {
			return fmt.Errorf("set OPENCODE_BINARY to the Linux executable: %w", err)
		}
		opencode = path
	}
	binary, err := elf.Open(opencode)
	if err != nil {
		return fmt.Errorf("expected OpenCode Linux ELF, set OPENCODE_BINARY: %w", err)
	}
	binary.Close()
	if err := run("docker", "compose", "version"); err != nil {
		return err
	}
	var host strings.Builder
	if err := command(&host, "docker", "network", "inspect", "bridge", "--format", "{{(index .IPAM.Config 0).Gateway}}"); err != nil {
		return err
	}
	if !net.ParseIP(strings.TrimSpace(host.String())).IsPrivate() {
		return fmt.Errorf("expected a private Docker bridge")
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return fmt.Errorf("choose a new -series: %w", err)
	}
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		return err
	}
	if err := build(bin, opencode); err != nil {
		return err
	}
	venv, repo := filepath.Join(dir, "venv"), filepath.Join(dir, "terminal-bench")
	python := filepath.Join(venv, "bin/python")
	if err := run("uv", "venv", "--python", "3.12", venv); err != nil {
		return err
	}
	if err := run("uv", "pip", "install", "--python", python, "harbor==0.28.0", google, microsoft); err != nil {
		return err
	}
	if err := run(python, "-c", "import sys; sys.path.insert(0,sys.argv[1]); import workshop_agents, upstream; from freehand.integrations.harbor import FreehandAgent", bin); err != nil {
		return err
	}
	if err := run("git", "clone", "--depth", "1", "--filter=blob:none", "--no-checkout", "--branch", "v4.0.0", "https://github.com/harbor-framework/terminal-bench.git", repo); err != nil {
		return err
	}
	if err := run("git", "-C", repo, "checkout", revision, "--", taskPath+"/environment", taskPath+"/tests", taskPath+"/instruction.md", taskPath+"/task.toml"); err != nil {
		return err
	}
	ref := filepath.Join(dir, "reference")
	if err := run("git", "-C", repo, "worktree", "add", "--detach", "--no-checkout", ref, revision); err != nil {
		return err
	}
	if err := run("git", "-C", ref, "checkout", revision, "--", taskPath); err != nil {
		return err
	}
	versions, err := os.Create(filepath.Join(dir, "versions.txt"))
	if err != nil {
		return err
	}
	defer versions.Close()
	fmt.Fprintln(versions, revision)
	if err := command(versions, filepath.Join(bin, "opencode"), "--version"); err != nil {
		return err
	}
	if err := command(versions, "uv", "pip", "freeze", "--python", python); err != nil {
		return err
	}
	cfg.Checksum, err = control(dir, filepath.Join(repo, taskPath), "nop", 0)
	if err != nil {
		return err
	}
	if _, err := control(dir, filepath.Join(ref, taskPath), "oracle", 1); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "series.json"), data, 0600)
}
