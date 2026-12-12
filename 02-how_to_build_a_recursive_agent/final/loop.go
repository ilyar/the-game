package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Task struct {
	ID        string
	Prompt    string
	SourceDir string
}

type Harness2Config struct {
	ExecutorModel string
	EditorModel   string   // Может быть ТОЙ ЖЕ моделью (см. Figure 8 статьи!)
	BudgetK       int      // k=1 -> один шаг Propose-Probe-Compose; k>1 -> масштабирование
	Mode          string   // "parallel" или "sequential"
	BaseHarness   *Harness // H_0 — общий старт для каждой задачи
	LibraryDir    string   // R_t — эволюционирующая библиотека улучшений
	RunsDir       string
}

// RunTaskStream запускает внешний цикл Harnessing-Level Recursion по потоку задач.
func RunTaskStream(ctx context.Context, client *Agent, cfg Harness2Config, tasks []Task) error {
	if err := os.MkdirAll(cfg.LibraryDir, 0o755); err != nil {
		return err
	}

	for idx, task := range tasks {
		fmt.Printf("\n=== [Task %d/%d: %s] mode=%s k=%d ===\n", idx+1, len(tasks), task.ID, cfg.Mode, cfg.BudgetK)
		taskDir := filepath.Join(cfg.RunsDir, task.ID)

		var (
			adopted    *ExecutionRecord
			allRecords []*ExecutionRecord
			err        error
		)

		// Уровень 1: Task-Level Recursion (начинаем КАЖДУЮ задачу с чистого H_0!)
		if cfg.Mode == "sequential" {
			adopted, allRecords, err = runSequentialRecursion(ctx, client, cfg, task, taskDir)
		} else {
			adopted, allRecords, err = runParallelRecursion(ctx, client, cfg, task, taskDir)
		}
		if err != nil {
			return fmt.Errorf("task %s failed: %w", task.ID, err)
		}

		fmt.Printf("-> Adopted %s | deliverables=%v | steps=%d | tool_errors=%d\n",
			adopted.ID, adopted.Deliverables, adopted.Steps, adopted.ToolErrors)

		// Уровень 2: Harnessing-Level Recursion — обновляем R_t -> R_{t+1}
		fmt.Printf("-> Reflecting and updating improvement library R_%d -> R_%d...\n", idx, idx+1)
		reflectDir := filepath.Join(taskDir, "reflect")
		if err := ReflectAndUpdateLibrary(
			ctx, client, cfg.EditorModel, reflectDir, cfg.LibraryDir,
			task.ID, cfg.BaseHarness, adopted, allRecords,
		); err != nil {
			fmt.Printf("   (warning: reflection failed: %v)\n", err)
		}
		if strings.HasPrefix(task.ID, "fizzbuzz_") {
			var limit int
			if _, err := fmt.Sscanf(task.ID, "fizzbuzz_%d", &limit); err != nil {
				return err
			}
			for _, record := range allRecords {
				fmt.Printf("%-14s steps=%d errors=%d %s %s\n", record.ID, record.Steps, record.ToolErrors, checkFizzBuzz(record.WorkspaceDir, limit), record.WorkspaceDir)
			}
		}
	}
	return nil
}

// Parallel Recursion (Figure 4a):
// k базовых прогонов -> 2k параллельных Propose+Probe (k INV + k DOM) -> k независимых Compose -> BlindSelect.
func runParallelRecursion(
	ctx context.Context,
	client *Agent,
	cfg Harness2Config,
	task Task,
	taskDir string,
) (*ExecutionRecord, []*ExecutionRecord, error) {
	k := cfg.BudgetK
	if k < 1 {
		k = 1
	}

	// 1. Собираем k базовых прогонов B (отделяем системный дефект от шума 1/k).
	baseRollouts := make([]*ExecutionRecord, k)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	setErr := func(e error) {
		mu.Lock()
		if firstErr == nil {
			firstErr = e
		}
		mu.Unlock()
	}

	for i := 0; i < k; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("base_%d", i+1)
			rec, err := Rollout(ctx, client, cfg.ExecutorModel, id, task.Prompt, task.SourceDir, cfg.BaseHarness, filepath.Join(taskDir, id))
			if err != nil {
				setErr(err)
				return
			}
			baseRollouts[i] = rec
		}(i)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, nil, firstErr
	}

	// 2. Propose + Probe: k кандидатов INV и k кандидатов DOM параллельно.
	probed := make([]*ExecutionRecord, 0, 2*k)
	scopes := []EditorScope{ScopeInvariant, ScopeDomain}
	for _, scope := range scopes {
		for i := 0; i < k; i++ {
			wg.Add(1)
			go func(scope EditorScope, i int) {
				defer wg.Done()
				id := fmt.Sprintf("%s_%d", strings.ToLower(string(scope)), i+1)
				candH, _, err := ProposeCandidate(
					ctx, client, cfg.EditorModel, scope,
					filepath.Join(taskDir, "propose_"+id),
					task.Prompt, cfg.BaseHarness, baseRollouts, cfg.LibraryDir,
				)
				if err != nil {
					setErr(err)
					return
				}
				rec, err := Rollout(ctx, client, cfg.ExecutorModel, id, task.Prompt, task.SourceDir, candH, filepath.Join(taskDir, "probe_"+id))
				if err != nil {
					setErr(err)
					return
				}
				mu.Lock()
				probed = append(probed, rec)
				mu.Unlock()
			}(scope, i)
		}
	}
	wg.Wait()
	if firstErr != nil {
		return nil, nil, firstErr
	}

	// 3. Compose: k независимых композиторов видят весь пул (B, P) и исполняют H'_j.
	composed := make([]*ExecutionRecord, k)
	for j := 0; j < k; j++ {
		wg.Add(1)
		go func(j int) {
			defer wg.Done()
			id := fmt.Sprintf("composed_%d", j+1)
			compH, _, err := ComposeHarness(
				ctx, client, cfg.EditorModel,
				filepath.Join(taskDir, "compose_"+id),
				task.Prompt, cfg.BaseHarness, baseRollouts, probed,
			)
			if err != nil {
				setErr(err)
				return
			}
			rec, err := Rollout(ctx, client, cfg.ExecutorModel, id, task.Prompt, task.SourceDir, compH, filepath.Join(taskDir, "run_"+id))
			if err != nil {
				setErr(err)
				return
			}
			composed[j] = rec
		}(j)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, nil, firstErr
	}

	all := append(append([]*ExecutionRecord{}, baseRollouts...), probed...)
	all = append(all, composed...)

	// При k=1 обходим селектор и сразу возвращаем единственный composed_1 (раздел 2.2.2).
	if k == 1 {
		return composed[0], all, nil
	}

	// При k>1 слепой селектор выбирает из скомпонованных И базовых результатов!
	selectionPool := append(append([]*ExecutionRecord{}, baseRollouts...), composed...)
	winner, _, err := BlindSelect(ctx, client, cfg.EditorModel, filepath.Join(taskDir, "select"), task.Prompt, task.SourceDir, selectionPool)
	return winner, all, err
}

// Sequential Recursion (Figure 4b):
// Цепочка из k контрастных шагов, где шаг r строит H^(r) поверх H^(r-1) и накопленной истории.
func runSequentialRecursion(
	ctx context.Context,
	client *Agent,
	cfg Harness2Config,
	task Task,
	taskDir string,
) (*ExecutionRecord, []*ExecutionRecord, error) {
	baseRec, err := Rollout(ctx, client, cfg.ExecutorModel, "base_1", task.Prompt, task.SourceDir, cfg.BaseHarness, filepath.Join(taskDir, "base_1"))
	if err != nil {
		return nil, nil, err
	}

	currentH := cfg.BaseHarness
	history := []*ExecutionRecord{baseRec}
	checkpoints := []*ExecutionRecord{baseRec}

	for r := 1; r <= cfg.BudgetK; r++ {
		roundDir := filepath.Join(taskDir, fmt.Sprintf("round_%d", r))
		var probed []*ExecutionRecord

		for _, scope := range []EditorScope{ScopeInvariant, ScopeDomain} {
			id := fmt.Sprintf("r%d_%s", r, strings.ToLower(string(scope)))
			candH, _, err := ProposeCandidate(
				ctx, client, cfg.EditorModel, scope,
				filepath.Join(roundDir, "propose_"+id),
				task.Prompt, currentH, history, cfg.LibraryDir,
			)
			if err != nil {
				return nil, nil, err
			}
			rec, err := Rollout(ctx, client, cfg.ExecutorModel, id, task.Prompt, task.SourceDir, candH, filepath.Join(roundDir, "probe_"+id))
			if err != nil {
				return nil, nil, err
			}
			probed = append(probed, rec)
		}

		compH, _, err := ComposeHarness(
			ctx, client, cfg.EditorModel,
			filepath.Join(roundDir, "compose"),
			task.Prompt, currentH, history, probed,
		)
		if err != nil {
			return nil, nil, err
		}
		cpID := fmt.Sprintf("checkpoint_%d", r)
		cpRec, err := Rollout(ctx, client, cfg.ExecutorModel, cpID, task.Prompt, task.SourceDir, compH, filepath.Join(roundDir, cpID))
		if err != nil {
			return nil, nil, err
		}

		currentH = compH
		history = append(history, probed...)
		history = append(history, cpRec)
		checkpoints = append(checkpoints, cpRec)
	}

	if cfg.BudgetK == 1 {
		return checkpoints[1], history, nil
	}
	winner, _, err := BlindSelect(ctx, client, cfg.EditorModel, filepath.Join(taskDir, "select"), task.Prompt, task.SourceDir, checkpoints)
	return winner, history, err
}

// The workshop check runs after selection and reflection.
func checkFizzBuzz(dir string, limit int) string {
	data, err := os.ReadFile(filepath.Join(dir, "output", "result.txt"))
	if err != nil {
		return "FAIL " + err.Error()
	}
	lines := strings.Split(string(data), "\n")
	for n := 1; n <= limit; n++ {
		want := ""
		if n%3 == 0 {
			want += "Fizz"
		}
		if n%5 == 0 {
			want += "Buzz"
		}
		if want == "" {
			want = fmt.Sprint(n)
		}
		if len(lines) < n {
			return fmt.Sprintf("FAIL missing line %d", n)
		}
		if lines[n-1] != want {
			return fmt.Sprintf("FAIL line %d: got %q, want %q", n, lines[n-1], want)
		}
	}
	if len(lines) != limit+1 || lines[limit] != "" {
		return "FAIL check final newline or extra lines"
	}
	return "PASS"
}
