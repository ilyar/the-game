package bench

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMeter(t *testing.T) {
	const answer = `{"usage":{"prompt_tokens":12,"completion_tokens":4}}`
	for _, example := range []struct{ kind, body string }{
		{"application/json", answer},
		{"text/event-stream", "data: {\"usage\":null}\n\ndata: " + answer + "\n\ndata: [DONE]\n\n"},
	} {
		res := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {example.kind}}, Body: io.NopCloser(strings.NewReader(example.body))}
		client := httptest.NewRecorder()
		var event Event
		forward(client, res, &event)
		if client.Body.String() != example.body || event.Usage == nil || event.Usage.Input != 12 || event.Usage.Output != 4 {
			t.Fatal(example.kind)
		}
		t.Log(example.kind, event.Usage.Input, event.Usage.Output)
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOpenAIProfile(t *testing.T) {
	previous := http.DefaultTransport
	defer func() { http.DefaultTransport = previous }()
	for _, stream := range []bool{false, true} {
		var got map[string]any
		http.DefaultTransport = transportFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer upstream" {
				t.Error("wrong upstream request")
			}
			if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
				t.Error(err)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"usage":{"prompt_tokens":12,"completion_tokens":4}}`))}, nil
		})
		m := Meter{Standard: true, Agent: "opencode", Model: OpenAIModel, Token: "trial", Key: "upstream", Upstream: OpenAIBase, File: t.TempDir() + "/metrics.jsonl"}
		body := fmt.Sprintf(`{"model":%q,"stream":%t,"temperature":0.2,"max_tokens":12,"reasoning_effort":"high","tools":[{}]}`, m.Model, stream)
		req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer trial")
		w := httptest.NewRecorder()
		m.ServeHTTP(w, req)

		if w.Code != 200 || got["model"] != OpenAIModel || got["tools"] == nil || got["reasoning_effort"] != "medium" || got["max_completion_tokens"] != float64(8192) || got["max_tokens"] != nil || got["temperature"] != nil || (got["stream_options"] != nil) != stream {
			t.Fatal(got)
		}
	}
}
