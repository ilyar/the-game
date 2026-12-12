package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLine15(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "output"), 0700); err != nil {
		t.Fatal(err)
	}
	prefix := "1\n2\nFizz\n4\nBuzz\nFizz\n7\n8\nFizz\nBuzz\n11\nFizz\n13\n14\n"
	for _, tc := range []struct{ last, want string }{
		{"Fizz\n", `FAIL line 15: got "Fizz", want "FizzBuzz"`},
		{"FizzBuzz", "FAIL check final newline or extra lines"},
		{"FizzBuzz\n", "PASS"},
	} {
		if err := os.WriteFile(filepath.Join(dir, "output", "result.txt"), []byte(prefix+tc.last), 0600); err != nil {
			t.Fatal(err)
		}
		got := checkFizzBuzz(dir, 15)
		t.Log(got)
		if got != tc.want {
			t.Fatal(got)
		}
	}
}

func TestRule(t *testing.T) {
	h, err := InitStockHarness(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	before, err := h.BuildSystemPrompt()
	if err != nil {
		t.Fatal(err)
	}
	rule := "Check multiples of both 3 and 5 before checking each divisor separately."
	if err = os.WriteFile(filepath.Join(h.Dir, "guardrails.md"), []byte(rule), 0600); err != nil {
		t.Fatal(err)
	}
	if err = h.Validate(); err != nil {
		t.Fatal(err)
	}
	after, err := h.BuildSystemPrompt()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(after, before) || !strings.Contains(strings.TrimPrefix(after, before), rule) {
		t.Fatal(after)
	}
	t.Log(strings.TrimPrefix(after, before))
}
