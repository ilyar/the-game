package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
)

func journal(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 8<<20)
	for scanner.Scan() {
		var ev struct {
			Turn       int
			Kind, Tool string
			Exit       *int `json:"exit_code"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			return err
		}
		fmt.Print(ev.Turn, " ", ev.Kind, " ", ev.Tool)
		if ev.Exit != nil {
			fmt.Print(" exit=", *ev.Exit)
		}
		fmt.Println()
	}
	return scanner.Err()
}
