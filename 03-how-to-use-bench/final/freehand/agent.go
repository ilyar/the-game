package freehand

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type Call struct {
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}
type Reply struct {
	Text          string
	Calls         []Call
	Input, Output int
}
type Model func(context.Context, []Message) (Reply, error)

// Bash is for a disposable Linux workspace. It does not isolate a shell.
func Bash(ctx context.Context, dir string, call Call) string {
	if call.Timeout < 1 || call.Timeout > 86400 {
		return "invalid timeout"
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(call.Timeout)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", call.Command)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	data, err := cmd.CombinedOutput()
	status := "exit 0"
	if ctx.Err() != nil {
		status = "timeout"
	} else if err != nil {
		status = err.Error()
	}
	const half = 8192
	if len(data) > 2*half {
		data = append(append(data[:half:half], "\n...\n"...), data[len(data)-half:]...)
	}
	return status + "\n" + string(data)
}

func Load(path string) ([]Message, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var history []Message
	if err = json.Unmarshal(data, &history); err != nil {
		return nil, err
	}
	if history == nil {
		return nil, fmt.Errorf("expected a JSON array")
	}
	for _, m := range history {
		if m.Role != "user" && m.Role != "assistant" {
			return nil, fmt.Errorf("unexpected role %q", m.Role)
		}
	}
	return history, nil
}

func save(path string, messages []Message) error {
	data, err := json.Marshal(messages)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func Run(ctx context.Context, dir, task string, model Model) (string, error) {
	path := filepath.Join(dir, "history.json")
	history := []Message{{"user", task}}
	if err := save(path, history); err != nil {
		return "", err
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		return "", fmt.Errorf("set a task deadline")
	}
	in, out := 0, 0
	for turn := 1; turn <= 50; turn++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		prompt := fmt.Sprintf("Use bash. Choose timeout in seconds. You may edit history.json (array of user or assistant messages with string content). Reply without tools to finish. %.1fs left, total input %d, output %d.", time.Until(deadline).Seconds(), in, out)
		messages := append([]Message{{"system", prompt}}, history...)
		reply, err := model(ctx, messages)
		if err != nil {
			return "", err
		}
		in += reply.Input
		out += reply.Output
		if len(reply.Calls) == 0 {
			return reply.Text, nil
		}
		for _, call := range reply.Calls {
			result := Bash(ctx, dir, call)
			edited, err := Load(path)
			if err == nil {
				history = edited
			} else {
				result += "\nRejected edit: " + err.Error()
			}
			args, _ := json.Marshal(call)
			history = append(history, Message{"assistant", strings.TrimSpace(reply.Text + "\nbash " + string(args))}, Message{"user", result})
			if err := save(path, history); err != nil {
				return "", err
			}
		}
	}
	return "", fmt.Errorf("reached 50 turns")
}
