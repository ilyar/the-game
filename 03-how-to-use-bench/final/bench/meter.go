package bench

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type Usage struct {
	Input   int `json:"prompt_tokens"`
	Output  int `json:"completion_tokens"`
	Details struct {
		Cached *int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}
type Event struct {
	ID                  int
	Agent, Trial, Model string
	Status              int
	ElapsedMS           int64
	Usage               *Usage
}
type Meter struct {
	Model, Key, Upstream, Token, Agent, Trial, File string
	Ollama, Standard                                bool
	mu                                              sync.Mutex
	count                                           int
}

func (m *Meter) record(event *Event) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if event.ID == 0 {
		m.count++
		event.ID = m.count
	}
	f, err := os.OpenFile(m.File, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err == nil {
		err = json.NewEncoder(f).Encode(event)
		f.Close()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "metrics:", err)
	}
}
func readUsage(data []byte) *Usage {
	var chunk struct{ Usage *Usage }
	if json.Unmarshal(data, &chunk) != nil {
		return nil
	}
	return chunk.Usage
}

func forward(w http.ResponseWriter, res *http.Response, event *Event) {
	contentType := res.Header.Get("Content-Type")
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(res.StatusCode)
	if !strings.Contains(contentType, "text/event-stream") {
		data, err := io.ReadAll(res.Body)
		if err == nil {
			event.Usage = readUsage(data)
			w.Write(data)
		}
		return
	}
	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(nil, 8<<20)
	for scanner.Scan() {
		line := scanner.Text()
		if data, ok := strings.CutPrefix(line, "data:"); ok {
			if u := readUsage([]byte(data)); u != nil {
				event.Usage = u
			}
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return
		}
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
}

func (m *Meter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+m.Token {
		http.Error(w, "invalid request", 403)
		return
	}
	var body map[string]any
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20))
	decoder.UseNumber()
	if decoder.Decode(&body) != nil || body["model"] != m.Model {
		http.Error(w, "invalid model or body", 400)
		return
	}
	if m.Ollama {
		for _, key := range []string{"max_completion_tokens", "temperature", "top_p", "reasoning"} {
			delete(body, key)
		}
		body["max_tokens"] = 512
		body["reasoning_effort"] = "none"
	}
	if m.Standard {
		// Normalize the OpenAI clients before forwarding both streaming and plain requests.
		for _, key := range []string{"max_tokens", "temperature", "top_p", "reasoning", "frequency_penalty", "presence_penalty"} {
			delete(body, key)
		}
		body["max_completion_tokens"] = 8192
		body["reasoning_effort"] = "medium"
	}
	if body["stream"] == true {
		body["stream_options"] = map[string]bool{"include_usage": true}
	}
	data, err := json.Marshal(body)
	if err != nil {
		http.Error(w, "invalid JSON", 400)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "POST", strings.TrimRight(m.Upstream, "/")+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		http.Error(w, "bad endpoint", 500)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+m.Key)
	event := Event{Agent: m.Agent, Trial: m.Trial, Model: m.Model}
	m.record(&event)
	start := time.Now()
	defer func() { event.ElapsedMS = time.Since(start).Milliseconds(); m.record(&event) }()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		event.Status = 502
		http.Error(w, "provider unavailable", 502)
		return
	}
	defer res.Body.Close()
	event.Status = res.StatusCode
	forward(w, res, &event)
}
