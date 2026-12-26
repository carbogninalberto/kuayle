package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/dto"
)

// The model catalog is what the model field of a profile or task suggests for
// a coding agent. OpenCode's comes from the public model list of its Go plan;
// Codex and Claude Code suggest what the workspace already configured, and
// Codex on its own sign-in also the models its CLI ships (codexModelList). The
// field stays free text everywhere: the catalog helps, it never limits what
// can be typed.

const (
	// openCodeGoModelsURL is OpenCode's public Go plan model list. It needs no
	// key. The address is fixed here: no request or setting can change it.
	openCodeGoModelsURL = "https://opencode.ai/inference/go/v1/models"
	// openCodeGoPrefix is how OpenCode addresses a Go plan model.
	openCodeGoPrefix = catalogSourceOpenCodeGo + "/"
	// catalogUserAgent names the client as OpenCode asks, with nothing about
	// the deployment or its users.
	catalogUserAgent = "kuayle"

	openCodeGoCatalogTTL = time.Hour
	// openCodeGoCatalogRetry limits automatic retries after a failed fetch
	// and save-time rechecks for an unknown model.
	openCodeGoCatalogRetry = 30 * time.Second
	// Explicit refreshes can fetch sooner, with a minimum gap for the shared list.
	openCodeGoCatalogRefresh = 3 * time.Second
	openCodeGoFetchTimeout   = 10 * time.Second
	openCodeGoSaveWait       = 3 * time.Second
	maxCatalogBodyBytes      = 2 << 20
	maxCatalogModelNameRunes = 80

	catalogSourceOpenCodeGo = "opencode-go"
	catalogSourceWorkspace  = "workspace"
	catalogSourceCodex      = "codex"
)

var errCatalogFetch = errors.New("the model list could not be read")

// openCodeGoCatalog keeps the last good Go plan list in memory, per process.
// One fetch runs at a time, on its own deadline, so a caller that gives up
// does not cancel it for the others.
type openCodeGoCatalog struct {
	url      string
	now      func() time.Time
	saveWait time.Duration

	mu          sync.Mutex
	models      []dto.AgentCatalogModel
	fetchedAt   time.Time
	attemptedAt time.Time
	failed      bool
	inflight    chan struct{}
}

func newOpenCodeGoCatalog() *openCodeGoCatalog {
	return &openCodeGoCatalog{url: openCodeGoModelsURL, now: time.Now, saveWait: openCodeGoSaveWait}
}

// openCodeGoList is the catalog as one caller sees it.
type openCodeGoList struct {
	models    []dto.AgentCatalogModel
	fetchedAt time.Time
	// stale: the list is older than its TTL or the last fetch failed.
	stale bool
	// available is false while no list was ever read.
	available bool
}

func (c *openCodeGoCatalog) listLocked() openCodeGoList {
	if c.fetchedAt.IsZero() {
		return openCodeGoList{}
	}
	return openCodeGoList{models: c.models, fetchedAt: c.fetchedAt, available: true,
		stale: c.failed || c.now().Sub(c.fetchedAt) >= openCodeGoCatalogTTL}
}

// cached is the list in memory. It never fetches.
func (c *openCodeGoCatalog) cached() openCodeGoList {
	if c == nil {
		return openCodeGoList{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.listLocked()
}

type catalogLoadMode int

const (
	catalogLoad catalogLoadMode = iota
	catalogRecheck
	catalogRefresh
)

// load shares any in-flight fetch. An explicit refresh bypasses the TTL and
// uses a shorter delay between attempts. The caller waits at most wait or its own deadline.
func (c *openCodeGoCatalog) load(ctx context.Context, client *http.Client, mode catalogLoadMode, wait time.Duration) openCodeGoList {
	if c == nil {
		return openCodeGoList{}
	}
	c.mu.Lock()
	now := c.now()
	due := mode != catalogLoad || c.fetchedAt.IsZero() || c.failed || now.Sub(c.fetchedAt) >= openCodeGoCatalogTTL
	retry := openCodeGoCatalogRetry
	if mode == catalogRefresh {
		retry = openCodeGoCatalogRefresh
	}
	canFetch := c.attemptedAt.IsZero() || now.Sub(c.attemptedAt) >= retry
	if due && c.inflight == nil && canFetch {
		c.inflight, c.attemptedAt = make(chan struct{}), now
		go c.fetch(client, c.inflight)
	}
	pending := c.inflight
	c.mu.Unlock()
	if due && pending != nil {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-pending:
		case <-timer.C:
			return c.staleWhileFetching()
		case <-ctx.Done():
			return c.staleWhileFetching()
		}
	}
	return c.cached()
}

func (c *openCodeGoCatalog) staleWhileFetching() openCodeGoList {
	c.mu.Lock()
	defer c.mu.Unlock()
	list := c.listLocked()
	list.stale = list.stale || (list.available && c.inflight != nil)
	return list
}

func (c *openCodeGoCatalog) fetch(client *http.Client, done chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), openCodeGoFetchTimeout)
	defer cancel()
	models, err := fetchOpenCodeGoModels(ctx, client, c.url)
	c.mu.Lock()
	if err == nil {
		c.models, c.fetchedAt = models, c.now()
	}
	c.failed, c.inflight = err != nil, nil
	c.mu.Unlock()
	close(done)
}

// fetchOpenCodeGoModels reads the list with the model discovery client, so
// its rules apply: public addresses only unless the operator allows private
// networks, and no redirects. Everything in the answer is untrusted.
func fetchOpenCodeGoModels(ctx context.Context, client *http.Client, url string) ([]dto.AgentCatalogModel, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, errCatalogFetch
	}
	request.Header.Set("User-Agent", catalogUserAgent)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Cache-Control", "no-cache")
	response, err := client.Do(request)
	if err != nil {
		return nil, errCatalogFetch
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errCatalogFetch
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxCatalogBodyBytes+1))
	if err != nil || len(body) > maxCatalogBodyBytes {
		return nil, errCatalogFetch
	}
	models := parseOpenCodeGoModels(body)
	if len(models) == 0 {
		// A missing or invalid provider list should keep the last good one.
		return nil, errCatalogFetch
	}
	return models, nil
}

// parseOpenCodeGoModels keeps the chat models whose prefixed ID is a valid
// model name, at most maxDiscoveredModels of them, sorted by ID.
func parseOpenCodeGoModels(body []byte) []dto.AgentCatalogModel {
	var listing struct {
		Data []struct {
			ID           string          `json:"id"`
			Name         json.RawMessage `json:"name"`
			DisplayName  json.RawMessage `json:"display_name"`
			Type         json.RawMessage `json:"type"`
			Capabilities json.RawMessage `json:"capabilities"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &listing) != nil {
		return nil
	}
	models, seen := []dto.AgentCatalogModel{}, map[string]bool{}
	for _, item := range listing.Data {
		bare := strings.TrimPrefix(item.ID, openCodeGoPrefix)
		id := openCodeGoPrefix + bare
		var kind string
		_ = json.Unmarshal(item.Type, &kind)
		// The bare ID must be a model name too: the prefix alone would let an
		// ID that starts like a flag through.
		if seen[id] || !modelNamePattern.MatchString(bare) || !modelNamePattern.MatchString(id) || (kind != "" && kind != "chat") {
			continue
		}
		seen[id] = true
		// A shape other than the expected one means the efforts are not known.
		var capabilities struct {
			Reasoning struct {
				Effort    []string `json:"effort"`
				Supported *bool    `json:"supported"`
			} `json:"reasoning"`
		}
		_ = json.Unmarshal(item.Capabilities, &capabilities)
		reasoning := capabilities.Reasoning
		models = append(models, dto.AgentCatalogModel{ID: id, Name: upstreamModelName(item.DisplayName, item.Name, bare),
			Efforts: kuayleEfforts(reasoning.Effort), ReasoningUnsupported: reasoning.Supported != nil && !*reasoning.Supported})
		if len(models) == maxDiscoveredModels {
			break
		}
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	return models
}

// kuayleEfforts maps a model's upstream effort values onto Kuayle's levels:
// the ones Kuayle has, with "none" as off; values without a level (minimal)
// are dropped. Off, which passes no variant and so runs the model's default,
// is always allowed. Empty means the model's efforts are not known.
func kuayleEfforts(upstream []string) []string {
	efforts := knownEfforts(upstream)
	if len(efforts) > 0 && efforts[0] != "off" {
		efforts = append([]string{"off"}, efforts...)
	}
	return efforts
}

// knownEfforts are the upstream values Kuayle has a level for, in its order.
func knownEfforts(upstream []string) []string {
	allowed := map[string]bool{}
	for _, value := range upstream {
		if value == "none" {
			value = "off"
		}
		if containsString(modelThinkingLevels, value) {
			allowed[value] = true
		}
	}
	efforts := []string{}
	for _, level := range modelThinkingLevels {
		if allowed[level] {
			efforts = append(efforts, level)
		}
	}
	return efforts
}

// catalogModelName is a display name from untrusted text: one line without
// control characters, length-capped, and the model's ID when nothing is left.
func catalogModelName(name, fallback string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, name))
	if runes := []rune(name); len(runes) > maxCatalogModelNameRunes {
		name = strings.TrimSpace(string(runes[:maxCatalogModelNameRunes]))
	}
	if name == "" {
		return fallback
	}
	return name
}

// AgentModelCatalog lists the models a profile or task can choose for a
// coding agent. It never fails because an upstream is unreachable: OpenCode's
// list is then the last good one marked stale, or empty and unavailable.
// refresh asks for a new fetch of the Go provider list.
// Callers check that the user may read the workspace's agent settings.
func (s *DevMachineService) AgentModelCatalog(ctx context.Context, workspaceID uuid.UUID, harness string, refresh bool) (*dto.AgentModelCatalogResponse, error) {
	catalog := &dto.AgentModelCatalogResponse{Harness: harness, Models: []dto.AgentCatalogModel{}}
	switch {
	case harness == "opencode":
		mode := catalogLoad
		if refresh {
			mode = catalogRefresh
		}
		list := s.openCodeGo.load(ctx, s.modelHTTPClient(), mode, openCodeGoFetchTimeout)
		catalog.Source, catalog.Stale, catalog.Unavailable = catalogSourceOpenCodeGo, list.stale, !list.available
		if list.available {
			catalog.Models = append(catalog.Models, list.models...)
			fetched := list.fetchedAt
			catalog.UpdatedAt = &fetched
		}
	case harnessRunsOnModelServer(harness):
		models, ownSignIn, err := s.workspaceModels(ctx, workspaceID, harness)
		if err != nil {
			return nil, err
		}
		if len(models) > 0 {
			catalog.Source = catalogSourceWorkspace
		}
		if harness == "codex" && ownSignIn {
			if bundled := s.codexModels.list(); len(bundled) > 0 {
				models, catalog.Source = addCodexModels(models, bundled), catalogSourceCodex
			}
		}
		catalog.Models = models
	}
	return catalog, nil
}

// workspaceModels are the models the workspace already knows for a harness
// that runs on model servers, as a profile (which names no server) can use
// them. When the default server speaks the harness's protocol it runs the
// profile and refuses a model outside its list, so that list is the answer.
// Otherwise the harness runs on its own sign-in, which takes any model: the
// models of every server that speaks its protocol and the workspace's default
// model for the agent are all suggestions, and ownSignIn is true.
func (s *DevMachineService) workspaceModels(ctx context.Context, workspaceID uuid.UUID, harness string) (models []dto.AgentCatalogModel, ownSignIn bool, err error) {
	servers, err := s.store.ListModelServers(ctx, workspaceID)
	if err != nil {
		return nil, false, err
	}
	models = []dto.AgentCatalogModel{}
	indexes := map[string]int{}
	add := func(names map[string]string, values ...string) {
		for _, id := range values {
			if !modelNamePattern.MatchString(id) {
				continue
			}
			name := catalogModelName(names[id], id)
			if index, seen := indexes[id]; seen {
				if models[index].Name == id {
					models[index].Name = name
				}
			} else if len(models) < maxDiscoveredModels {
				indexes[id] = len(models)
				models = append(models, dto.AgentCatalogModel{ID: id, Name: name, Efforts: []string{}})
			}
		}
	}
	ownSignIn = true
	for _, server := range servers {
		if server.IsDefault && server.Serves(harness) {
			ownSignIn = false
			if listed := server.ModelList(); len(listed) > 0 {
				add(server.ModelDisplayNames(), listed...)
				return models, false, nil
			}
		}
	}
	for _, server := range servers {
		if server.Serves(harness) {
			add(server.ModelDisplayNames(), server.ModelList()...)
			add(nil, server.DefaultModel)
		}
	}
	defaults, err := s.store.ListAgentModelDefaults(ctx, workspaceID)
	if err != nil {
		return nil, false, err
	}
	for _, value := range defaults {
		if value.Provider == harness {
			add(nil, value.Model)
		}
	}
	return models, ownSignIn, nil
}

// validateCatalogModel checks a model and effort a user is saving against the
// catalog. Only OpenCode's Go plan models can be judged: another OpenCode
// provider, another coding agent, or an unavailable or stale list accept as
// before, so a save never depends on the upstream being reachable. It waits briefly for a
// first fetch, and looks once for a model added since the last one before
// refusing it. A stored profile keeps running if the list later drops its model.
func (s *DevMachineService) validateCatalogModel(ctx context.Context, provider, model, thinking string) error {
	entry, err := s.catalogModelForValidation(ctx, provider, model)
	if err != nil {
		return err
	}
	if thinking != "" && thinking != "off" && len(entry.Efforts) > 0 && !containsString(entry.Efforts, thinking) {
		return &AgentModelError{fmt.Sprintf("%s allows the effort levels %s", model, strings.Join(entry.Efforts, ", "))}
	}
	return nil
}

func (s *DevMachineService) catalogModelForValidation(ctx context.Context, provider, model string) (dto.AgentCatalogModel, error) {
	if provider != "opencode" || !strings.HasPrefix(model, openCodeGoPrefix) {
		return dto.AgentCatalogModel{}, nil
	}
	list := s.openCodeGo.load(ctx, s.modelHTTPClient(), catalogLoad, s.openCodeGo.wait())
	if !list.available || list.stale {
		return dto.AgentCatalogModel{}, nil
	}
	entry, known := findCatalogModel(list.models, model)
	if !known {
		list = s.openCodeGo.load(ctx, s.modelHTTPClient(), catalogRecheck, s.openCodeGo.wait())
		if !list.available || list.stale {
			return dto.AgentCatalogModel{}, nil
		}
		if entry, known = findCatalogModel(list.models, model); !known {
			return dto.AgentCatalogModel{}, &AgentModelError{fmt.Sprintf("OpenCode Go does not offer the model %q", model)}
		}
	}
	return entry, nil
}

func (c *openCodeGoCatalog) wait() time.Duration {
	if c == nil {
		return 0
	}
	return c.saveWait
}

func findCatalogModel(models []dto.AgentCatalogModel, id string) (dto.AgentCatalogModel, bool) {
	for _, model := range models {
		if model.ID == id {
			return model, true
		}
	}
	return dto.AgentCatalogModel{}, false
}
