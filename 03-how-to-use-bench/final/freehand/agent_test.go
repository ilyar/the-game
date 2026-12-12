package freehand

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBash(t *testing.T) {
	d := t.TempDir()
	result := Bash(t.Context(), d, Call{"printf 'FizzBuzz\\n' > result.txt", 2})
	if result != "exit 0\n" {
		t.Fatal(result)
	}
	result = Bash(t.Context(), d, Call{"cat result.txt", 2})
	if result != "exit 0\nFizzBuzz\n" {
		t.Fatal(result)
	}
	t.Log(result)
}
func TestSearch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(path, []byte("13\n14\nFizzBuzz\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got := Bash(t.Context(), dir, Call{"grep -n '^FizzBuzz$' sample.txt", 2})
	if got != "exit 0\n3:FizzBuzz\n" {
		t.Fatal(got)
	}
	t.Log(got)
}
func TestLimits(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if got := Bash(ctx, t.TempDir(), Call{"sleep 10", 30}); got != "timeout\n" {
		t.Fatal(got)
	}
	if got := Bash(t.Context(), t.TempDir(), Call{"printf '%020000d' 1", 2}); !strings.Contains(got, "\n...\n") || len(got) > 16400 {
		t.Fatal(len(got))
	}
}
func TestHistory(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	count := 0
	_, err := Run(ctx, dir, "task", func(_ context.Context, m []Message) (Reply, error) {
		count++
		switch count {
		case 1:
			return Reply{Calls: []Call{{"echo '{}' > history.json", 1}}}, nil
		case 2:
			if m[1].Content != "task" || !strings.Contains(m[3].Content, "Rejected edit") {
				t.Fatal(m)
			}
			return Reply{Calls: []Call{{`echo '[{"role":"user","content":"short"}]' > history.json`, 1}}}, nil
		default:
			if len(m) != 4 || m[1].Content != "short" {
				t.Fatal(m)
			}
			return Reply{Text: "done"}, nil
		}
	})
	if err != nil || count != 3 {
		t.Fatal(count, err)
	}
}
