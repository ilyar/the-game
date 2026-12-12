// Build alongside the second workshop's Go files, excluding its main.go.
package main

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"

	"github.com/maximhq/bifrost/core"
	"github.com/maximhq/bifrost/core/schemas"
)

// The meter listens on the Docker bridge address.
type benchmarkAccount struct{ *providerAccount }

func (a benchmarkAccount) GetConfigForProvider(provider schemas.ModelProvider) (*schemas.ProviderConfig, error) {
	cfg, err := a.providerAccount.GetConfigForProvider(provider)
	if err != nil {
		return nil, err
	}
	endpoint, err := url.Parse(a.baseURL)
	if err != nil {
		return nil, err
	}
	cfg.NetworkConfig.AllowPrivateNetwork = net.ParseIP(endpoint.Hostname()).IsPrivate()
	return cfg, nil
}

func run() error {
	account, err := configuredAccount()
	if err != nil {
		return err
	}
	ctx := context.Background()
	sdk, err := bifrost.Init(ctx, schemas.BifrostConfig{Account: benchmarkAccount{account}})
	if err != nil {
		return err
	}
	defer sdk.Shutdown()
	base, err := InitStockHarness("base")
	if err != nil {
		return err
	}
	prompt, err := os.ReadFile("instruction.md")
	if err != nil {
		return err
	}
	cfg := Harness2Config{ExecutorModel: account.model, EditorModel: account.model, BudgetK: 1, Mode: "parallel", BaseHarness: base, LibraryDir: "library", RunsDir: "runs"}
	task := Task{ID: "sound-change-cascade", SourceDir: "source", Prompt: string(prompt)}
	client := NewAgent(sdk, account, nil, nil)
	if err := RunTaskStream(ctx, client, cfg, []Task{task}); err != nil {
		return err
	}
	// At k=1 the Go implementation adopts the only composition.
	output := filepath.Join(cfg.RunsDir, task.ID, "run_composed_1", "output")
	for _, name := range []string{"rules.json", "ordering.txt"} {
		data, err := os.ReadFile(filepath.Join(output, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join("/app", name), data, 0644); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
