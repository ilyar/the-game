package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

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

func NewAgent(
	client *bifrost.Bifrost,
	account *providerAccount,
	getUserMessage func() (string, bool),

) *Agent {
	return &Agent{
		client: client, account: account,
		getUserMessage: getUserMessage,
	}
}

type Agent struct {
	client         *bifrost.Bifrost
	account        *providerAccount
	getUserMessage func() (string, bool)
}

func (a *Agent) Run(ctx context.Context) error {
	var conversation []schemas.ChatMessage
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
		response, err := a.client.ChatCompletionRequest(requestCtx, &schemas.BifrostChatRequest{
			Provider: a.account.provider, Model: a.account.model, Input: conversation,
			Params: &schemas.ChatParameters{MaxCompletionTokens: bifrost.Ptr(1024)},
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
	}
}

func main() {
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

	agent := NewAgent(client, account, getUserMessage)
	err = agent.Run(context.Background())
	if err != nil {
		fmt.Printf("Error: %s\n", err.Error())
	}
}
