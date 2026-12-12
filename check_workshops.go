// Run from the repository root with go run check_workshops.go.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type request struct {
	Tools    []struct{ Function struct{ Name string } }
	Messages []struct {
		Role    string
		Content any
		ID      string `json:"tool_call_id"`
	}
}

func reply(w http.ResponseWriter, r *http.Request, step int) {
	var req request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Fatal(err)
	}
	if len(req.Messages) == 0 {
		log.Fatal("missing messages")
	}
	last := req.Messages[len(req.Messages)-1]
	var names []string
	for _, t := range req.Tools {
		names = append(names, t.Function.Name)
	}
	name, args := "", ""
	if step == 5 {
		if last.Role == "user" && strings.Contains(strings.Join(names, ","), "run_bash") {
			limit := 30
			if strings.Contains(fmt.Sprint(last.Content), "through 15") {
				limit = 15
			}
			cycle := strings.Fields("1 2 Fizz 4 Buzz Fizz 7 8 Fizz Buzz 11 Fizz 13 14 FizzBuzz")
			var data strings.Builder
			for i := 1; i <= limit; i++ {
				line := cycle[(i-1)%15]
				if line[0] <= '9' {
					line = fmt.Sprint(i)
				}
				fmt.Fprintln(&data, line)
			}
			name = "write_file"
			encoded, _ := json.Marshal(map[string]string{"path": "output/result.txt", "content": data.String()})
			args = string(encoded)
		}
	} else if len(req.Messages) == 1 {
		count := min(step, 3)
		want := []string{"read_file", "list_files", "edit_file"}[:count]
		if strings.Join(names, ",") != strings.Join(want, ",") {
			log.Fatalf("tools %v, want %v", names, want)
		}
		if count > 0 {
			name = names[count-1]
			args = []string{`{"path":"example"}`, `{}`, `{"path":"sample","old_str":"","new_str":"written"}`}[count-1]
		}
	} else if last.Role != "tool" || last.ID != "c" || (step < 3 && !strings.Contains(fmt.Sprint(last.Content), "example")) {
		log.Fatal("unexpected tool response")
	}
	msg := map[string]any{"role": "assistant", "content": "finished"}
	reason := "stop"
	if name != "" {
		reason = "tool_calls"
		delete(msg, "content")
		msg["tool_calls"] = []any{map[string]any{"type": "function", "id": "c", "function": map[string]string{"name": name, "arguments": args}}}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"id": "1", "model": "stub", "object": "chat.completion", "choices": []any{map[string]any{"message": msg, "index": 0, "finish_reason": reason}}})
}
func check(source string, step int) error {
	dir, err := os.MkdirTemp("", "workshop-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	binary := filepath.Join(dir, "agent")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", binary, ".")
	build.Dir = source
	build.Stderr = os.Stderr
	if err = build.Run(); err != nil {
		return err
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reply(w, r, step) }))
	defer srv.Close()
	if err = os.WriteFile(filepath.Join(dir, "example"), []byte("example"), 0600); err != nil {
		return err
	}
	cmd := exec.Command(binary)
	cmd.Dir = dir
	cmd.Env = []string{"OPENAI_API_KEY=fake", "OPENAI_MODEL=stub", "OPENAI_BASE_URL=" + srv.URL + "/v1"}
	cmd.Stdin = strings.NewReader("test\n")
	text, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w", text, err)
	}
	if step == 5 {
		if strings.Count(string(text), "PASS") != 8 {
			return fmt.Errorf("expected 8 passes: %s", text)
		}
	} else if !strings.Contains(string(text), "finished") {
		return fmt.Errorf("missing reply: %s", text)
	} else if step >= 3 {
		data, err := os.ReadFile(filepath.Join(dir, "sample"))
		if err != nil || string(data) != "written" {
			return fmt.Errorf("edit failed")
		}
	}
	fmt.Println(source, "OK")
	return nil
}
func main() {
	for i, name := range []string{"step1_project", "step2_read_file", "step3_list_files", "step4_edit_file", "final"} {
		if err := check(filepath.Join("01-how-to-build-an-agent", name), i); err != nil {
			log.Fatal(err)
		}
	}
	if err := check("02-how_to_build_a_recursive_agent/final", 5); err != nil {
		log.Fatal(err)
	}
}
