package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/invopop/jsonschema"
	"github.com/joho/godotenv"
	"github.com/maximhq/bifrost/core"
	"github.com/maximhq/bifrost/core/schemas"
)

type providerAccount struct {
	provider            schemas.ModelProvider
	model, key, baseURL string
}

func configuredAccount() (*providerAccount, error) {
	type providerEnv struct {
		provider       schemas.ModelProvider
		prefix, urlVar string
	}
	var selected *providerEnv
	var key string
	for _, cfg := range []providerEnv{
		{schemas.OpenAI, "OPENAI", "OPENAI_BASE_URL"},
		{schemas.Anthropic, "ANTHROPIC", "ANTHROPIC_BASE_URL"},
		{schemas.Gemini, "GOOGLE", "GOOGLE_GEMINI_BASE_URL"},
	} {
		value := strings.TrimSpace(os.Getenv(cfg.prefix + "_API_KEY"))
		if value == "" {
			continue
		}
		if selected != nil {
			return nil, fmt.Errorf("both %s_API_KEY and %s_API_KEY are set; configure one provider", selected.prefix, cfg.prefix)
		}
		selected = &cfg
		key = value
	}
	if selected == nil {
		return nil, fmt.Errorf("set one provider key: OPENAI_API_KEY, ANTHROPIC_API_KEY or GOOGLE_API_KEY")
	}
	cfg := selected
	model := strings.TrimSpace(os.Getenv(cfg.prefix + "_MODEL"))
	if model == "" {
		return nil, fmt.Errorf("%s_API_KEY is set; set %s_MODEL", cfg.prefix, cfg.prefix)
	}
	url := strings.TrimRight(strings.TrimSpace(os.Getenv(cfg.urlVar)), "/")
	// Bifrost appends /v1/chat/completions for OpenAI and /models/... for Gemini.
	switch cfg.provider {
	case schemas.OpenAI:
		url = strings.TrimSuffix(url, "/v1")
	case schemas.Gemini:
		if url != "" && !strings.HasSuffix(url, "/v1beta") && !strings.HasSuffix(url, "/v1") {
			url += "/v1beta"
		}
	}
	return &providerAccount{cfg.provider, model, key, url}, nil
}

func (a *providerAccount) GetConfiguredProviders() ([]schemas.ModelProvider, error) {
	return []schemas.ModelProvider{a.provider}, nil
}
func (a *providerAccount) GetKeysForProvider(_ context.Context, provider schemas.ModelProvider) ([]schemas.Key, error) {
	if provider != a.provider {
		return nil, fmt.Errorf("unconfigured provider %s", provider)
	}
	return []schemas.Key{{ID: string(provider), Value: *schemas.NewSecretVar(a.key), Weight: 1, Models: schemas.WhiteList{a.model}}}, nil
}
func (a *providerAccount) GetConfigForProvider(provider schemas.ModelProvider) (*schemas.ProviderConfig, error) {
	if provider != a.provider {
		return nil, fmt.Errorf("unconfigured provider %s", provider)
	}
	return &schemas.ProviderConfig{NetworkConfig: schemas.NetworkConfig{BaseURL: a.baseURL}}, nil
}

type ToolDefinition struct {
	Name        string                          `json:"name"`
	Description string                          `json:"description"`
	InputSchema *schemas.ToolFunctionParameters `json:"input_schema"`
	Function    func(input json.RawMessage) (string, error)
}

func GenerateSchema[T any]() *schemas.ToolFunctionParameters {
	reflector := jsonschema.Reflector{
		AllowAdditionalProperties: false,
		DoNotReference:            true,
	}
	var v T

	schema := reflector.Reflect(v)

	schema.Required = nil
	data, err := json.Marshal(schema)
	if err != nil {
		panic(err)
	}
	var params schemas.ToolFunctionParameters
	if err := json.Unmarshal(data, &params); err != nil {
		panic(err)
	}
	return &params
}

func decodeTool[T any](fn func(T) (string, error)) func(json.RawMessage) (string, error) {
	return func(raw json.RawMessage) (string, error) {
		var args T
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", err
		}
		return fn(args)
	}
}

var ReadFileDefinition = ToolDefinition{
	Name:        "read_file",
	Description: "Read the contents of a given relative file path. Use this when you want to see what's inside a file. Do not use this with directory names.",
	InputSchema: GenerateSchema[ReadFileInput](),
	Function:    ReadFile,
}

type ReadFileInput struct {
	Path string `json:"path" jsonschema_description:"The relative path of a file in the working directory."`
}

var ReadFile = decodeTool(func(args ReadFileInput) (string, error) {

	content, err := os.ReadFile(args.Path)
	return string(content), err
})

var ListFilesDefinition = ToolDefinition{
	Name:        "list_files",
	Description: "List files and directories at a given path. If no path is provided, lists files in the current directory.",
	InputSchema: GenerateSchema[ListFilesInput](),
	Function:    ListFiles,
}

type ListFilesInput struct {
	Path string `json:"path,omitempty" jsonschema_description:"Optional relative path to list files from. Defaults to current directory if not provided."`
}

var ListFiles = decodeTool(func(args ListFilesInput) (string, error) {

	dir := "."
	if args.Path != "" {
		dir = args.Path
	}

	var files []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}

		if relPath != "." {
			if info.IsDir() {
				files = append(files, relPath+"/")
			} else {
				files = append(files, relPath)
			}
		}
		return nil
	})

	if err != nil {
		return "", err
	}

	result, err := json.Marshal(files)
	return string(result), err
})

var EditFileDefinition = ToolDefinition{
	Name: "edit_file",
	Description: `Make edits to a text file.
Replaces 'old_str' with 'new_str' in the given file. 'old_str' and 'new_str' MUST be different from each other.
If the file specified with path doesn't exist, it will be created.
`,
	InputSchema: GenerateSchema[EditFileInput](),
	Function:    EditFile,
}

type EditFileInput struct {
	Path   string `json:"path" jsonschema_description:"The path to the file"`
	OldStr string `json:"old_str" jsonschema_description:"Text to search for - must match exactly and all matches are replaced"`
	NewStr string `json:"new_str" jsonschema_description:"Text to replace old_str with"`
}

func createNewFile(filePath, content string) (string, error) {
	dir := filepath.Dir(filePath)
	if dir != "." {
		err := os.MkdirAll(dir, 0755)
		if err != nil {
			return "", fmt.Errorf("failed to create directory: %w", err)
		}
	}

	err := os.WriteFile(filePath, []byte(content), 0644)
	if err != nil {
		return "", fmt.Errorf("failed to create file: %w", err)
	}

	return fmt.Sprintf("Successfully created file %s", filePath), nil
}

var EditFile = decodeTool(func(args EditFileInput) (string, error) {

	if args.Path == "" || args.OldStr == args.NewStr {
		return "", fmt.Errorf("invalid input parameters")
	}

	content, err := os.ReadFile(args.Path)
	if err != nil {
		if os.IsNotExist(err) && args.OldStr == "" {
			return createNewFile(args.Path, args.NewStr)
		}
		return "", err
	}

	oldContent := string(content)
	if args.OldStr == "" {
		return "", fmt.Errorf("file already exists; specify old_str")
	}
	if !strings.Contains(oldContent, args.OldStr) {
		return "", fmt.Errorf("old_str not found in file")
	}

	newContent := strings.ReplaceAll(oldContent, args.OldStr, args.NewStr)
	err = os.WriteFile(args.Path, []byte(newContent), 0644)
	if err != nil {
		return "", err
	}

	return "OK", nil
})

func NewAgent(
	client *bifrost.Bifrost,
	account *providerAccount,
	getUserMessage func() (string, bool),
	tools []ToolDefinition,
) *Agent {
	return &Agent{
		client: client, account: account,
		getUserMessage: getUserMessage,
		tools:          tools,
	}
}

type Agent struct {
	client         *bifrost.Bifrost
	account        *providerAccount
	getUserMessage func() (string, bool)
	tools          []ToolDefinition
}

func (a *Agent) Run(ctx context.Context) error {
	var conversation []schemas.ChatMessage
	var tools []schemas.ChatTool
	for _, tool := range a.tools {
		tools = append(tools, schemas.ChatTool{
			Type: "function",
			Function: &schemas.ChatToolFunction{
				Name: tool.Name, Description: &tool.Description, Parameters: tool.InputSchema,
			},
		})
	}
	requestCtx, cancel := schemas.NewBifrostContextWithCancel(ctx)
	defer cancel()
	fmt.Printf("Chat with %s (%s)\n", a.account.model, a.account.provider)
	for {
		fmt.Print("You: ")
		input, ok := a.getUserMessage()
		if !ok {
			return nil
		}
		conversation = append(conversation, schemas.ChatMessage{Role: "user", Content: &schemas.ChatMessageContent{ContentStr: &input}})
		for {
			response, err := a.client.ChatCompletionRequest(requestCtx, &schemas.BifrostChatRequest{
				Provider: a.account.provider, Model: a.account.model, Input: conversation,
				Params: &schemas.ChatParameters{Tools: tools, MaxCompletionTokens: bifrost.Ptr(1024)},
			})
			if err != nil {
				return fmt.Errorf("%s: %s", a.account.provider, err.GetErrorString())
			}
			if len(response.Choices) == 0 || response.Choices[0].Message == nil {
				return fmt.Errorf("provider returned no assistant message")
			}
			msg := response.Choices[0].Message
			conversation = append(conversation, *msg)
			if msg.Content != nil {
				if msg.Content.ContentStr != nil {
					fmt.Println(*msg.Content.ContentStr)
				}
				for _, block := range msg.Content.ContentBlocks {
					if block.Text != nil {
						fmt.Println(*block.Text)
					}
				}
			}
			if msg.ChatAssistantMessage == nil || len(msg.ToolCalls) == 0 {
				break
			}
			for _, call := range msg.ToolCalls {
				if call.Function.Name == nil {
					return fmt.Errorf("tool call missing function name")
				}
				result, toolErr := a.executeTool(*call.Function.Name, json.RawMessage(call.Function.Arguments))
				if toolErr != nil {
					result = toolErr.Error()
				}
				conversation = append(conversation, schemas.ChatMessage{
					Role:            "tool",
					Content:         &schemas.ChatMessageContent{ContentStr: &result},
					ChatToolMessage: &schemas.ChatToolMessage{ToolCallID: call.ID, IsError: bifrost.Ptr(toolErr != nil)},
				})
			}
		}
	}
}

func (a *Agent) executeTool(name string, input json.RawMessage) (string, error) {
	for _, tool := range a.tools {
		if tool.Name == name {
			fmt.Printf("tool: %s(%s)\n", name, input)
			return tool.Function(input)
		}
	}
	return "", fmt.Errorf("unknown tool %q", name)
}

func runChat() {
	// The environment can be configured entirely without a .env file
	_ = godotenv.Load()
	account, err := configuredAccount()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	client, err := bifrost.Init(context.Background(), schemas.BifrostConfig{Account: account})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer client.Shutdown()

	scanner := bufio.NewScanner(os.Stdin)
	getUserMessage := func() (string, bool) {
		if !scanner.Scan() {
			return "", false
		}
		return scanner.Text(), true
	}

	tools := []ToolDefinition{
		ReadFileDefinition,
		ListFilesDefinition,
		EditFileDefinition,
	}
	agent := NewAgent(client, account, getUserMessage, tools)
	err = agent.Run(context.Background())
	if err != nil {
		fmt.Printf("Error: %s\n", err.Error())
	}
}
