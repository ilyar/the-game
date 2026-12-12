package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"
	"workshop/freehand"
)

func main() {
	task := flag.String("task", "instruction.md", "task file")
	seconds := flag.Int("seconds", 120, "wall time")
	flag.Parse()
	prompt, err := os.ReadFile(*task)
	if err != nil {
		log.Fatal(err)
	}
	for _, key := range []string{"OPENAI_MODEL", "OPENAI_API_KEY"} {
		if os.Getenv(key) == "" {
			log.Fatal("set " + key)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*seconds)*time.Second)
	defer cancel()
	answer, err := freehand.Run(ctx, ".", string(prompt), freehand.Chat)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(answer)
}
