package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"sort"
	"sync"
	"time"

	"github.com/kuayle/kuayle-backend/internal/dto"
)

// codexModelList is the model list bundled with the API's Codex CLI, the one
// that also runs device sign-in. It is what Codex can run on a ChatGPT
// subscription. Reading it needs no credentials and no network. The list only
// changes with the CLI, so one good read lasts for the process.
type codexModelList struct {
	now  func() time.Time
	read func(context.Context) ([]byte, error)

	mu          sync.Mutex
	models      []dto.AgentCatalogModel
	attemptedAt time.Time
}

const (
	codexModelsTimeout = 10 * time.Second
	codexModelsRetry   = 30 * time.Second
)

func newCodexModelList() *codexModelList {
	return &codexModelList{now: time.Now, read: func(ctx context.Context) ([]byte, error) {
		return readCodexModels(ctx, "codex")
	}}
}

// list returns the CLI's models, or none while the CLI is missing or fails.
// Concurrent callers share one read, which does not depend on any of them.
func (c *codexModelList) list() []dto.AgentCatalogModel {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.models) > 0 || (!c.attemptedAt.IsZero() && c.now().Sub(c.attemptedAt) < codexModelsRetry) {
		return c.models
	}
	c.attemptedAt = c.now()
	ctx, cancel := context.WithTimeout(context.Background(), codexModelsTimeout)
	defer cancel()
	raw, err := c.read(ctx)
	if err == nil {
		if c.models = parseCodexModels(raw); len(c.models) == 0 {
			err = errors.New("no usable model in the list")
		}
	}
	if err != nil {
		slog.Warn("could not read the Codex CLI's model list", "error", err)
	}
	return c.models
}

// readCodexModels runs the CLI in an empty home, so no configuration or
// sign-in of the server's own user takes part.
func readCodexModels(ctx context.Context, executable string) ([]byte, error) {
	home, err := os.MkdirTemp("", "kuayle-codex-models-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(home)
	cmd := exec.CommandContext(ctx, executable, "debug", "models", "--bundled")
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home, "CODEX_HOME=" + home, "TMPDIR=" + home, "PATH=/usr/local/bin:/usr/bin:/bin"}
	cmd.WaitDelay = time.Second
	return cmd.Output()
}

// parseCodexModels keeps the models Codex shows in its own picker, in the
// picker's order.
func parseCodexModels(raw []byte) []dto.AgentCatalogModel {
	var listing struct {
		Models []struct {
			Slug        string `json:"slug"`
			DisplayName string `json:"display_name"`
			Visibility  string `json:"visibility"`
			Priority    int    `json:"priority"`
			Levels      []struct {
				Effort string `json:"effort"`
			} `json:"supported_reasoning_levels"`
		} `json:"models"`
	}
	if json.Unmarshal(raw, &listing) != nil {
		return nil
	}
	sort.SliceStable(listing.Models, func(i, j int) bool { return listing.Models[i].Priority < listing.Models[j].Priority })
	models := []dto.AgentCatalogModel{}
	for _, item := range listing.Models {
		if item.Visibility != "list" || !modelNamePattern.MatchString(item.Slug) {
			continue
		}
		upstream := make([]string, len(item.Levels))
		for i, level := range item.Levels {
			upstream[i] = level.Effort
		}
		models = append(models, dto.AgentCatalogModel{ID: item.Slug, Name: catalogModelName(item.DisplayName, item.Slug), Efforts: knownEfforts(upstream)})
	}
	return models
}

// addCodexModels appends the CLI's models to the workspace's. A model the
// workspace already names keeps its place and gains the CLI's efforts, and
// its display name when it had none.
func addCodexModels(models, bundled []dto.AgentCatalogModel) []dto.AgentCatalogModel {
	indexes := map[string]int{}
	for i, model := range models {
		indexes[model.ID] = i
	}
	for _, model := range bundled {
		index, known := indexes[model.ID]
		if !known {
			models = append(models, model)
			continue
		}
		models[index].Efforts = model.Efforts
		if models[index].Name == model.ID {
			models[index].Name = model.Name
		}
	}
	return models
}
