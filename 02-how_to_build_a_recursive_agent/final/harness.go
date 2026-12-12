// harness.go
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Harness представляет смонтированное дерево из 8 компонентов на диске.
type Harness struct {
	Dir string
}

// InitStockHarness создаёт базовый харнесс H_0 с плейсхолдерами,
// чтобы агент-редактор вообще знал о существовании всех 8 рычагов.
func InitStockHarness(dir string) (*Harness, error) {
	dirs := []string{
		"tool_descriptions",
		"skills",
		"scripts",
		"sub_agents",
		"plugin",
	}
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			return nil, err
		}
	}

	placeholders := map[string]string{
		"systemprompt.md":                    "You are a careful autonomous agent. Complete the task and write all requested deliverables to output/.\n",
		"guardrails.md":                      "",
		"LongTermMEMORY.md":                  "",
		"tool_descriptions/tool_guidance.md": "",
		"skills/.placeholder":                "Put on-demand workflows in skills/<name>/SKILL.md (with YAML frontmatter name & description) and name them in systemprompt.md or guardrails.md.\n",
		"scripts/.placeholder":               "Put deterministic Python helper scripts in scripts/<name>.py.\n",
		"sub_agents/.placeholder":            "Put delegated subagents in sub_agents/<name>/AGENT.md (mode: subagent).\n",
		"plugin/.placeholder":                "Put tool-loop middleware rules in plugin/watchdog.conf (e.g. warn_empty_output_after=25).\n",
	}

	for rel, content := range placeholders {
		p := filepath.Join(dir, rel)
		if _, err := os.Stat(p); os.IsNotExist(err) {
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				return nil, err
			}
		}
	}
	return &Harness{Dir: dir}, nil
}

// BuildSystemPrompt собирает always-on компоненты (C1–C4) в один system prompt.
// Заметьте: скиллы (C6) и скрипты (C7) сюда НЕ попадают — они стоят 0 токенов до вызова!
func (h *Harness) BuildSystemPrompt() (string, error) {
	alwaysOn := []struct {
		label string
		path  string
	}{
		{"SYSTEM PROMPT", "systemprompt.md"},
		{"GUARDRAILS", "guardrails.md"},
		{"LONG-TERM MEMORY", "LongTermMEMORY.md"},
		{"TOOL GUIDANCE", "tool_descriptions/tool_guidance.md"},
	}

	var sb strings.Builder
	for _, item := range alwaysOn {
		b, err := os.ReadFile(filepath.Join(h.Dir, item.path))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", err
		}
		text := strings.TrimSpace(string(b))
		if text != "" {
			sb.WriteString(fmt.Sprintf("## %s\n%s\n\n", item.label, text))
		}
	}
	return sb.String(), nil
}

var scriptRefRe = regexp.MustCompile(`scripts/([a-zA-Z0-9_\-]+\.py)`)

// Validate реализует 3 смертельных правила валидации из Harness² (Appendix D.2 / Prompt 1).
// Если хотя бы одно нарушено — всё предложение кандидата отбрасывается.
func (h *Harness) Validate() error {
	alwaysOnFiles := []string{
		"systemprompt.md",
		"guardrails.md",
		"LongTermMEMORY.md",
		"tool_descriptions/tool_guidance.md",
	}

	var alwaysOnAll strings.Builder
	var sysAndGuard strings.Builder

	for _, rel := range alwaysOnFiles {
		b, err := os.ReadFile(filepath.Join(h.Dir, rel))
		if err != nil {
			continue
		}
		s := string(b)
		// Правило 2: никаких Jinja-скобок в always-on тексте.
		if strings.Contains(s, "{{") || strings.Contains(s, "{%") {
			return fmt.Errorf("validation failed: template braces ('{{' or '{%%') forbidden in %s", rel)
		}
		alwaysOnAll.WriteString(s + "\n")
		if rel == "systemprompt.md" || rel == "guardrails.md" {
			sysAndGuard.WriteString(s + "\n")
		}
	}

	// Правило 1: у каждого skills/<name>/SKILL.md обязана быть строка-триггер
	// в systemprompt.md или guardrails.md и корректный frontmatter.
	skillsDir := filepath.Join(h.Dir, "skills")
	entries, _ := os.ReadDir(skillsDir)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		skillName := e.Name()
		skillFile := filepath.Join(skillsDir, skillName, "SKILL.md")
		b, err := os.ReadFile(skillFile)
		if err != nil {
			return fmt.Errorf("validation failed: skill dir %q missing SKILL.md", skillName)
		}
		content := string(b)
		if !strings.Contains(content, "name: "+skillName) || !strings.Contains(content, "description:") {
			return fmt.Errorf("validation failed: %s must have YAML frontmatter with 'name: %s' and 'description:'", skillFile, skillName)
		}
		if !strings.Contains(sysAndGuard.String(), skillName) {
			return fmt.Errorf("validation failed: skill %q has no trigger line in systemprompt.md or guardrails.md", skillName)
		}
		// Проверяем ссылки на скрипты внутри SKILL.md (Правило 3)
		if err := h.checkScriptRefs(content, skillName); err != nil {
			return err
		}
	}

	// Правило 3: каждый упомянутый в always-on тексте scripts/<file>.py должен существовать.
	if err := h.checkScriptRefs(alwaysOnAll.String(), ""); err != nil {
		return err
	}

	return nil
}

func (h *Harness) checkScriptRefs(text, skillName string) error {
	for _, m := range scriptRefRe.FindAllStringSubmatch(text, -1) {
		file := m[1]
		globalPath := filepath.Join(h.Dir, "scripts", file)
		skillPath := ""
		if skillName != "" {
			skillPath = filepath.Join(h.Dir, "skills", skillName, "scripts", file)
		}
		_, errG := os.Stat(globalPath)
		_, errS := os.Stat(skillPath)
		if os.IsNotExist(errG) && (skillPath == "" || os.IsNotExist(errS)) {
			return fmt.Errorf("validation failed: referenced script scripts/%s does not exist in harness", file)
		}
	}
	return nil
}

// MiddlewareHook — упрощённый аналог C8 (plugin/<name>.ts).
// «Инструкцию можно пропустить; строку в результате тула — нельзя».
func (h *Harness) AfterToolCall(workspaceDir string, toolCalls int, toolOutput string) string {
	confPath := filepath.Join(h.Dir, "plugin", "watchdog.conf")
	b, err := os.ReadFile(confPath)
	if err != nil {
		return toolOutput
	}
	var warnAfter int
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "warn_empty_output_after=") {
			fmt.Sscanf(line, "warn_empty_output_after=%d", &warnAfter)
		}
	}
	if warnAfter > 0 && toolCalls >= warnAfter {
		outEntries, _ := os.ReadDir(filepath.Join(workspaceDir, "output"))
		if len(outEntries) == 0 {
			toolOutput += fmt.Sprintf(
				"\n\n[watchdog] %d tool calls elapsed and output/ is STILL EMPTY. Stop researching and write EVERY required artifact now.",
				toolCalls,
			)
		}
	}
	return toolOutput
}

// CopyDir копирует дерево харнесса в изолированную папку кандидата.
func CopyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}
