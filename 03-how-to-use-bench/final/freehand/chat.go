package freehand

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
)

const tools = `[{"type":"function","function":{"name":"bash","description":"Execute Bash in the task directory.","parameters":{"type":"object","properties":{"command":{"type":"string"},"timeout":{"type":"integer","minimum":1,"maximum":86400}},"required":["command","timeout"]}}}]`

func Chat(ctx context.Context, messages []Message) (Reply, error) {
	var r Reply
	base := strings.TrimRight(os.Getenv("OPENAI_BASE_URL"), "/")
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	body, err := json.Marshal(map[string]any{"model": os.Getenv("OPENAI_MODEL"), "messages": messages, "tools": json.RawMessage(tools)})
	if err != nil {
		return r, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return r, err
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("OPENAI_API_KEY"))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return r, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return r, fmt.Errorf("chat: %s", res.Status)
	}
	var answer struct {
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct {
				Content string
				Calls   []struct {
					Function struct{ Name, Arguments string }
				} `json:"tool_calls"`
			}
		}
		Usage struct {
			Input  int `json:"prompt_tokens"`
			Output int `json:"completion_tokens"`
		}
	}
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
		return r, err
	}
	if len(answer.Choices) == 0 {
		return r, fmt.Errorf("no choices")
	}
	choice := answer.Choices[0]
	r.Text, r.Input, r.Output = choice.Message.Content, answer.Usage.Input, answer.Usage.Output
	for _, c := range choice.Message.Calls {
		var call Call
		if c.Function.Name != "bash" {
			return r, fmt.Errorf("unexpected tool")
		}
		if err := json.Unmarshal([]byte(c.Function.Arguments), &call); err != nil {
			return r, err
		}
		r.Calls = append(r.Calls, call)
	}
	if len(r.Calls) == 0 && choice.Finish != "stop" {
		return r, fmt.Errorf("stopped: %s", choice.Finish)
	}
	return r, nil
}
