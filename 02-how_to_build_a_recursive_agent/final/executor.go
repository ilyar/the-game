// executor.go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/maximhq/bifrost/core"
	"github.com/maximhq/bifrost/core/schemas"
)

type ExecutionRecord struct {
	ID           string
	HarnessDir   string
	WorkspaceDir string
	Trajectory   string
	FinalAnswer  string
	Deliverables []string
	Steps        int
	ToolCalls    int
	ToolErrors   int
}

func RunAgentSession(
	ctx context.Context,
	client *Agent,
	model string,
	systemPrompt string,
	userPrompt string,
	tools []ToolDefinition,
	maxTurns int,
	afterTool func(toolCalls int, out string) string,
) (finalText string, trajectory string, steps, toolCalls, toolErrors int, err error) {

	session := NewAgent(client.client, client.account, nil, tools)
	requestCtx, cancel := schemas.NewBifrostContextWithCancel(ctx)
	defer cancel()
	var defs []schemas.ChatTool
	for _, t := range tools {
		defs = append(defs, schemas.ChatTool{Type: "function", Function: &schemas.ChatToolFunction{Name: t.Name, Description: &t.Description, Parameters: t.InputSchema}})
	}
	var messages []schemas.ChatMessage
	if systemPrompt != "" {
		messages = append(messages, schemas.ChatMessage{Role: "system", Content: &schemas.ChatMessageContent{ContentStr: &systemPrompt}})
	}
	messages = append(messages, schemas.ChatMessage{Role: "user", Content: &schemas.ChatMessageContent{ContentStr: &userPrompt}})
	var log strings.Builder
	fmt.Fprintln(&log, userPrompt)
	for steps = 1; steps <= maxTurns; steps++ {
		response, failure := client.client.ChatCompletionRequest(requestCtx, &schemas.BifrostChatRequest{
			Provider: client.account.provider, Model: model, Input: messages,
			Params: &schemas.ChatParameters{Tools: defs, MaxCompletionTokens: bifrost.Ptr(4096)},
		})
		if failure != nil {
			return "", log.String(), steps, toolCalls, toolErrors, fmt.Errorf("%s", failure.GetErrorString())
		}
		if len(response.Choices) == 0 || response.Choices[0].Message == nil {
			return "", log.String(), steps, toolCalls, toolErrors, fmt.Errorf("empty provider response")
		}
		msg := response.Choices[0].Message
		messages = append(messages, *msg)
		var answer strings.Builder
		if msg.Content != nil {
			if msg.Content.ContentStr != nil {
				answer.WriteString(*msg.Content.ContentStr)
			}
			for _, block := range msg.Content.ContentBlocks {
				if block.Text != nil {
					answer.WriteString(*block.Text)
				}
			}
		}
		fmt.Fprintf(&log, "TURN %d: %s\n", steps, answer.String())
		if msg.ChatAssistantMessage == nil || len(msg.ToolCalls) == 0 {
			return answer.String(), log.String(), steps, toolCalls, toolErrors, nil
		}
		for _, call := range msg.ToolCalls {
			if call.Function.Name == nil {
				return "", log.String(), steps, toolCalls, toolErrors, fmt.Errorf("missing tool name")
			}
			toolCalls++
			out, callErr := session.executeTool(*call.Function.Name, json.RawMessage(call.Function.Arguments))
			if callErr != nil {
				toolErrors++
				out = callErr.Error()
			}
			if afterTool != nil {
				out = afterTool(toolCalls, out)
			}
			fmt.Fprintf(&log, "%s(%s) error=%v: %s\n", *call.Function.Name, call.Function.Arguments, callErr != nil, truncate(out, 2000))
			messages = append(messages, schemas.ChatMessage{Role: "tool", Content: &schemas.ChatMessageContent{ContentStr: &out}, ChatToolMessage: &schemas.ChatToolMessage{ToolCallID: call.ID, IsError: bifrost.Ptr(callErr != nil)}})
		}
	}
	return "[max turns reached]", log.String(), maxTurns, toolCalls, toolErrors, nil
}

// Rollout запускает замороженного исполнителя под конкретным харнессом в чистом воркспейсе.
func Rollout(
	ctx context.Context,
	client *Agent,
	executorModel string,
	runID string,
	taskPrompt string,
	sourceDir string,
	harness *Harness,
	workDir string,
) (*ExecutionRecord, error) {
	if err := os.MkdirAll(filepath.Join(workDir, "output"), 0o755); err != nil {
		return nil, err
	}
	if sourceDir != "" {
		if err := CopyDir(sourceDir, filepath.Join(workDir, "input")); err != nil {
			return nil, err
		}
	}
	// Монтируем скрипты харнесса (C7) в воркспейс, чтобы агент мог запускать их через bash.
	_ = CopyDir(filepath.Join(harness.Dir, "scripts"), filepath.Join(workDir, "scripts"))

	sysPrompt, err := harness.BuildSystemPrompt()
	if err != nil {
		return nil, err
	}

	tools := BuildExecutorTools(ctx, client, executorModel, workDir, harness)
	finalAns, traj, steps, calls, errs, err := RunAgentSession(
		ctx, client, executorModel, sysPrompt, taskPrompt, tools, 40,
		func(n int, out string) string {
			return harness.AfterToolCall(workDir, n, out)
		},
	)
	if err != nil {
		return nil, err
	}

	var deliverables []string
	_ = filepath.WalkDir(filepath.Join(workDir, "output"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(workDir, p)
			deliverables = append(deliverables, rel)
		}
		return nil
	})

	rec := &ExecutionRecord{
		ID:           runID,
		HarnessDir:   harness.Dir,
		WorkspaceDir: workDir,
		Trajectory:   traj,
		FinalAnswer:  finalAns,
		Deliverables: deliverables,
		Steps:        steps,
		ToolCalls:    calls,
		ToolErrors:   errs,
	}
	_ = os.WriteFile(filepath.Join(workDir, "trajectory.md"), []byte(traj), 0o644)
	return rec, nil
}

func BuildFileTools(rootDir string) []ToolDefinition {
	type ReadIn struct {
		Path string `json:"path" jsonschema_description:"Relative path to file."`
	}
	type ListIn struct {
		Path string `json:"path" jsonschema_description:"Relative directory path (default '.')."`
	}
	type WriteIn struct {
		Path    string `json:"path" jsonschema_description:"Relative file path to create or overwrite."`
		Content string `json:"content" jsonschema_description:"Full file contents."`
	}
	type DeleteIn struct {
		Path string `json:"path" jsonschema_description:"Relative file path to delete."`
	}

	safePath := func(rel string) (string, error) {
		full := filepath.Clean(filepath.Join(rootDir, rel))
		absRoot, _ := filepath.Abs(rootDir)
		absFull, _ := filepath.Abs(full)
		if !filepath.IsLocal(filepath.Clean(rel)) || (absFull != absRoot && !strings.HasPrefix(absFull, absRoot+string(os.PathSeparator))) {
			return "", fmt.Errorf("path escapes sandbox: %s", rel)
		}
		return full, nil
	}

	edit := EditFileDefinition
	edit.Function = func(raw json.RawMessage) (string, error) {
		var in EditFileInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return "", err
		}
		path, err := safePath(in.Path)
		if err != nil {
			return "", err
		}
		in.Path = path
		args, err := json.Marshal(in)
		if err != nil {
			return "", err
		}
		return EditFile(args)
	}
	return []ToolDefinition{edit,
		{
			Name:        "read_file",
			Description: "Read a file relative to the working directory.",
			InputSchema: GenerateSchema[ReadIn](),
			Function: func(raw json.RawMessage) (string, error) {
				var in ReadIn
				if err := json.Unmarshal(raw, &in); err != nil {
					return "", err
				}
				p, err := safePath(in.Path)
				if err != nil {
					return "", err
				}
				b, err := os.ReadFile(p)
				return string(b), err
			},
		},
		{
			Name:        "list_files",
			Description: "List files recursively under a relative directory.",
			InputSchema: GenerateSchema[ListIn](),
			Function: func(raw json.RawMessage) (string, error) {
				var in ListIn
				_ = json.Unmarshal(raw, &in)
				if in.Path == "" {
					in.Path = "."
				}
				p, err := safePath(in.Path)
				if err != nil {
					return "", err
				}
				var files []string
				err = filepath.WalkDir(p, func(cur string, d os.DirEntry, e error) error {
					if e != nil || cur == p {
						return e
					}
					rel, _ := filepath.Rel(rootDir, cur)
					if d.IsDir() {
						rel += "/"
					}
					files = append(files, rel)
					return nil
				})
				return strings.Join(files, "\n"), err
			},
		},
		{
			Name:        "write_file",
			Description: "Create or overwrite a file relative to the working directory.",
			InputSchema: GenerateSchema[WriteIn](),
			Function: func(raw json.RawMessage) (string, error) {
				var in WriteIn
				if err := json.Unmarshal(raw, &in); err != nil {
					return "", err
				}
				p, err := safePath(in.Path)
				if err != nil {
					return "", err
				}
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					return "", err
				}
				return "ok", os.WriteFile(p, []byte(in.Content), 0o644)
			},
		},
		{
			Name:        "delete_file",
			Description: "Delete a file relative to the working directory.",
			InputSchema: GenerateSchema[DeleteIn](),
			Function: func(raw json.RawMessage) (string, error) {
				var in DeleteIn
				if err := json.Unmarshal(raw, &in); err != nil {
					return "", err
				}
				p, err := safePath(in.Path)
				if err != nil {
					return "", err
				}
				return "deleted", os.Remove(p)
			},
		},
	}
}

func BuildExecutorTools(
	ctx context.Context,
	client *Agent,
	model string,
	workDir string,
	harness *Harness,
) []ToolDefinition {
	tools := BuildFileTools(workDir)

	// C6: On-demand Skill loader — скилл не тратит ни одного токена, пока модель его не вызовет!
	type SkillIn struct {
		Name string `json:"name" jsonschema_description:"Directory name of the skill under skills/."`
	}
	tools = append(tools, ToolDefinition{
		Name:        "load_skill",
		Description: "Load a specialist SKILL.md workflow on demand by name.",
		InputSchema: GenerateSchema[SkillIn](),
		Function: func(raw json.RawMessage) (string, error) {
			var in SkillIn
			if err := json.Unmarshal(raw, &in); err != nil {
				return "", err
			}
			b, err := os.ReadFile(filepath.Join(harness.Dir, "skills", in.Name, "SKILL.md"))
			return string(b), err
		},
	})

	// C7: Bash-инструмент для запуска детерминированных скриптов из scripts/.
	type BashIn struct {
		Command string `json:"command" jsonschema_description:"Shell command executed inside the workspace."`
	}
	tools = append(tools, ToolDefinition{
		Name:        "run_bash",
		Description: "Run a shell command (e.g. python3 scripts/verify_outputs.py) inside the workspace.",
		InputSchema: GenerateSchema[BashIn](),
		Function: func(raw json.RawMessage) (string, error) {
			var in BashIn
			if err := json.Unmarshal(raw, &in); err != nil {
				return "", err
			}
			cmd := exec.CommandContext(ctx, "bash", "-c", in.Command)
			cmd.Dir = workDir
			out, err := cmd.CombinedOutput()
			if err != nil {
				return string(out), fmt.Errorf("exit error: %v\n%s", err, string(out))
			}
			return string(out), nil
		},
	})

	// C5: Subagent — единственная компонента, создающая НОВОЕ окно контекста!
	type SubagentIn struct {
		Name   string `json:"name" jsonschema_description:"Subagent name under sub_agents/."`
		Prompt string `json:"prompt" jsonschema_description:"Bounded task for the subagent."`
	}
	tools = append(tools, ToolDefinition{
		Name:        "run_subagent",
		Description: "Delegate a bounded sub-task (large input -> small answer) to a subagent in its own context window.",
		InputSchema: GenerateSchema[SubagentIn](),
		Function: func(raw json.RawMessage) (string, error) {
			var in SubagentIn
			if err := json.Unmarshal(raw, &in); err != nil {
				return "", err
			}
			spec, err := os.ReadFile(filepath.Join(harness.Dir, "sub_agents", in.Name, "AGENT.md"))
			if err != nil {
				return "", err
			}
			// Субагент видит только свой AGENT.md и переданный запрос — никогда не видит главный чат.
			ans, _, _, _, _, err := RunAgentSession(
				ctx, client, model, string(spec), in.Prompt, BuildFileTools(workDir), 15, nil,
			)
			return ans, err
		},
	})

	return tools
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "\n...[truncated]"
}
