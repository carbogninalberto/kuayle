package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/dto"
)

const codexListing = `{"models":[
 {"slug":"gpt-second","display_name":"GPT Second","visibility":"list","priority":2,"supported_reasoning_levels":[{"effort":"none"},{"effort":"low"},{"effort":"xhigh"}]},
 {"slug":"gpt-hidden","display_name":"Hidden","visibility":"hide","priority":0,"supported_reasoning_levels":[]},
 {"slug":"--flag","display_name":"Flag","visibility":"list","priority":0},
 {"slug":"gpt-first","display_name":"GPT First","visibility":"list","priority":1,"supported_reasoning_levels":[{"effort":"low"},{"effort":"high"},{"effort":"max"},{"effort":"ultra"}]}
]}`

func TestCodexOnASubscriptionListsItsCLIModels(t *testing.T) {
	ws, ctx := uuid.New(), context.Background()
	store := &devMachineStoreFake{}
	svc, _ := catalogService(t, store, nil)
	reads := 0
	svc.codexModels.read = func(context.Context) ([]byte, error) { reads++; return []byte(codexListing), nil }

	var wait sync.WaitGroup
	for range 4 {
		wait.Go(func() { _, _ = svc.AgentModelCatalog(ctx, ws, "codex", true) })
	}
	wait.Wait()
	catalog, err := svc.AgentModelCatalog(ctx, ws, "codex", false)
	require.NoError(t, err)
	require.Equal(t, "codex", catalog.Source)
	require.Equal(t, []dto.AgentCatalogModel{
		{ID: "gpt-first", Name: "GPT First", Efforts: []string{"low", "high", "max"}},
		{ID: "gpt-second", Name: "GPT Second", Efforts: []string{"off", "low", "xhigh"}},
	}, catalog.Models)
	require.Equal(t, 1, reads, "the list is read once")

	// The workspace default comes first and gains the CLI's name and efforts,
	// without changing the shared list.
	store.agentModelDefaults = []domain.AgentModelDefault{{WorkspaceID: ws, Provider: "codex", Model: "gpt-second"}}
	catalog, err = svc.AgentModelCatalog(ctx, ws, "codex", false)
	require.NoError(t, err)
	require.Equal(t, []string{"gpt-second", "gpt-first"}, catalogIDs(catalog))
	require.Equal(t, "GPT Second", catalog.Models[0].Name)
	require.Equal(t, []string{"off", "low", "xhigh"}, catalog.Models[0].Efforts)

	claude, err := svc.AgentModelCatalog(ctx, ws, "claude-code", false)
	require.NoError(t, err)
	require.Empty(t, claude.Models)

	// A default server that speaks Codex's protocol runs it instead.
	server := deepSeekModelServer(ws)
	store.modelServers = []domain.AgentModelServer{server}
	catalog, err = svc.AgentModelCatalog(ctx, ws, "codex", false)
	require.NoError(t, err)
	require.Equal(t, "workspace", catalog.Source)
	require.Equal(t, []string{"deepseek-flash", "deepseek-v4-pro"}, catalogIDs(catalog))
	server.Models = []byte(`[]`)
	store.modelServers = []domain.AgentModelServer{server}
	catalog, err = svc.AgentModelCatalog(ctx, ws, "codex", false)
	require.NoError(t, err)
	require.NotContains(t, catalogIDs(catalog), "gpt-first", "also when it lists no models")
}

func TestCodexCatalogSurvivesAFailingCLI(t *testing.T) {
	svc, clock := catalogService(t, &devMachineStoreFake{}, nil)
	reads, output, failure := 0, "", errors.New("codex failed")
	svc.codexModels.read = func(context.Context) ([]byte, error) { reads++; return []byte(output), failure }
	list := func() []string {
		catalog, err := svc.AgentModelCatalog(context.Background(), uuid.New(), "codex", false)
		require.NoError(t, err)
		require.NotNil(t, catalog.Models)
		return catalogIDs(catalog)
	}
	require.Empty(t, list())
	require.Empty(t, list())
	require.Equal(t, 1, reads, "a failure is not retried at once")

	clock.now = clock.now.Add(codexModelsRetry)
	output, failure = "not json", nil
	require.Empty(t, list())

	clock.now = clock.now.Add(codexModelsRetry)
	output = codexListing
	require.Equal(t, []string{"gpt-first", "gpt-second"}, list())
}

func TestReadCodexModelsUsesAnEmptyHome(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "synthetic-server-key")
	script := filepath.Join(t.TempDir(), "codex")
	require.NoError(t, os.WriteFile(script, []byte(`#!/bin/sh
[ "$*" = "debug models --bundled" ] && [ -z "$OPENAI_API_KEY" ] && [ "$HOME" = "$CODEX_HOME" ] && [ -z "$(ls -A "$HOME")" ] || exit 1
printf '%s' "$HOME"
`), 0o700))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	home, err := readCodexModels(ctx, script)
	require.NoError(t, err)
	require.NoDirExists(t, string(home), "the temporary home is removed")

	_, err = readCodexModels(ctx, filepath.Join(t.TempDir(), "missing"))
	require.Error(t, err)
}
