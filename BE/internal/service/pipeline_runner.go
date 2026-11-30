package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
)

type PipelineRunner struct {
	definitions workflowDefinitionStore
	checks      ciRerunner
	pulls       pullRequestReader
	merger      approvalMerger
	now         func() time.Time
	mu          sync.Mutex
	pipelines   map[uuid.UUID]*domain.Pipeline
}

func newPipelineRunner(definitions workflowDefinitionStore) *PipelineRunner {
	return &PipelineRunner{definitions: definitions, pipelines: map[uuid.UUID]*domain.Pipeline{}, now: time.Now}
}

type workflowDefinitionStore interface {
	Version(context.Context, uuid.UUID, uuid.UUID) (*domain.WorkflowVersion, error)
	AllProfiles(context.Context, uuid.UUID) (map[uuid.UUID]domain.AgentProfile, error)
}

func (w *PipelineRunner) SetCIChecks(checks ciRerunner) { w.checks = checks }

// ErrWorkflowDecision is a decision the task's current step does not accept.
var ErrWorkflowDecision = errors.New("the workflow is not waiting for this decision")

func workflowInstructions(scope string, profile domain.AgentProfile, node domain.WorkflowNode) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(scope))
	section := func(title, body string) {
		if body = strings.TrimSpace(body); body == "" {
			return
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(title + ":\n" + body)
	}
	// Harnesses that read profile files get the instructions there, whole
	// and outside the prompt's size limit (domain.ProfileFiles).
	if !domain.ProfileFilesSupported(profile.Harness) {
		section(workflowProfileTitle+profile.Title(), profile.Instructions)
	}
	if node.ID != "" {
		section(workflowStepTitle+node.Label, domain.PipelinePhasePrompt(node.Prompt))
	}
	return truncateUTF8Bytes(b.String(), 32000)
}

const (
	WorkflowDecisionApprove  = "approve"
	WorkflowDecisionContinue = "continue"
	WorkflowDecisionStop     = "stop"
)

func ptr[T any](value T) *T { return &value }

func truncateUTF8Bytes(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	for limit > 0 && (value[limit]&0xC0) == 0x80 {
		limit--
	}
	return value[:limit]
}

func harnessName(provider string) string {
	if name := agentDisplayNames[provider]; name != "" {
		return name
	}
	return provider
}
