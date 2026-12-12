package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/joho/godotenv"
	"github.com/maximhq/bifrost/core"
	"github.com/maximhq/bifrost/core/schemas"
)

func main() {
	mode := flag.String("mode", "parallel", "recursion mode: parallel or sequential")
	k := flag.Int("k", 1, "task-level recursion budget k")
	chat := flag.Bool("chat", false, "start the interactive agent")
	demo := flag.String("demo", "fizzbuzz", "fizzbuzz or office")
	flag.Parse()
	if *chat {
		runChat()
		return
	}
	if *k < 1 || (*mode != "parallel" && *mode != "sequential") {
		fmt.Fprintln(os.Stderr, "expected positive k and mode parallel or sequential")
		os.Exit(2)
	}

	_ = godotenv.Load()
	account, err := configuredAccount()
	if err != nil {
		panic(err)
	}
	sdk, err := bifrost.Init(context.Background(), schemas.BifrostConfig{Account: account})
	if err != nil {
		panic(err)
	}
	defer sdk.Shutdown()
	client := NewAgent(sdk, account, nil, nil)
	baseH, err := InitStockHarness("stock_harness")
	if err != nil {
		panic(err)
	}

	var tasks []Task
	switch *demo {
	case "fizzbuzz":
		for _, limit := range []int{15, 30} {
			tasks = append(tasks, Task{
				ID:     fmt.Sprintf("fizzbuzz_%d", limit),
				Prompt: fmt.Sprintf("Write output/result.txt with one line per integer from 1 through %d inclusive, no heading. For multiples of 3 write Fizz, for multiples of 5 Buzz, for multiples of both FizzBuzz, otherwise the decimal number. End each line with a newline.", limit),
			})
		}
	case "office":
		tasks = []Task{
			{
				ID:        "task1_reconcile_budget",
				Prompt:    "Reconcile input/schedule.csv, input/roster.csv, and input/budget.csv. Write output/summary.csv (exact columns: department,committed,conditional,total) and output/memo.md.",
				SourceDir: "demo_tasks/task1/input",
			},
			{
				ID:        "task2_offline_wizard",
				Prompt:    "Build a standalone offline single-file HTML CSV mapping wizard at output/wizard.html with zero external network dependencies.",
				SourceDir: "",
			},
		}

	default:
		fmt.Fprintln(os.Stderr, "expected --demo fizzbuzz or office")
		os.Exit(2)
	}
	if err := os.MkdirAll("runs", 0755); err != nil {
		panic(err)
	}
	dir, err := os.MkdirTemp("runs", "session-")
	if err != nil {
		panic(err)
	}
	fmt.Println("Session:", dir)
	cfg := Harness2Config{
		ExecutorModel: account.model,
		EditorModel:   account.model,
		BudgetK:       *k,
		Mode:          *mode,
		BaseHarness:   baseH,
		LibraryDir:    "improvement_library",
		RunsDir:       dir,
	}

	if err := RunTaskStream(context.Background(), client, cfg, tasks); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
