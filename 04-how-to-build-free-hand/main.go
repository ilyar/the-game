package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"workshop/freehand"
)

func replay(commands []string, items int) error {
	dir, err := os.MkdirTemp("", "fizzbuzz-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	requests, last := 0, 0
	model := func(ctx context.Context, messages []freehand.Message) (freehand.Reply, error) {
		last = len(messages) - 1
		if requests > 0 && !strings.HasPrefix(messages[last].Content, "exit 0") {
			return freehand.Reply{}, fmt.Errorf("command failed: %s", messages[last].Content)
		}
		requests++
		if requests > len(commands) {
			return freehand.Reply{Text: "done"}, nil
		}
		call := freehand.Call{Command: commands[requests-1], Timeout: 2}
		return freehand.Reply{Calls: []freehand.Call{call}}, nil
	}
	if _, err := freehand.Run(ctx, dir, "Save FizzBuzz for 15", model); err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(dir, "result.txt"))
	if err != nil {
		return err
	}
	if string(data) != "FizzBuzz\n" {
		return fmt.Errorf("line 15: got %q", data)
	}
	if requests != len(commands)+1 || last != items {
		return fmt.Errorf("requests=%d history=%d", requests, last)
	}
	fmt.Println(len(commands), requests, last)
	return nil
}

func main() {
	if len(os.Args) == 2 {
		if err := journal(os.Args[1]); err != nil {
			log.Fatal(err)
		}
		return
	}
	const write = `printf 'FizzBuzz\n' > result.txt`
	const read = "cat result.txt"
	const prune = `printf '%s' '[{"role":"user","content":"Saved FizzBuzz; checked once."}]' > history.json`
	fmt.Println("case       bash requests history")
	cases := []struct {
		name     string
		commands []string
		items    int
	}{
		{"write", []string{write}, 3},
		{"read", []string{write, read}, 5},
		{"recheck", []string{write, read, read}, 7},
		{"prune", []string{write, read, prune}, 3},
	}
	for _, c := range cases {
		fmt.Printf("%-11s", c.name)
		if err := replay(c.commands, c.items); err != nil {
			log.Fatal(err)
		}
	}
}
