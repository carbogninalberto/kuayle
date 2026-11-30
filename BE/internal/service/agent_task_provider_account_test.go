package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/stretchr/testify/require"
)

// creditStoreFake records the pause an account without credit asks for.
type creditStoreFake struct {
	*taskStoreFake
	paused  bool
	message string
	reason  string
}

func (f *creditStoreFake) PauseForProviderCredit(_ context.Context, _ domain.AgentTask, message, reason string) error {
	f.paused, f.message, f.reason = true, message, reason
	f.task.State = "cancelling"
	return nil
}

// failedRun is the run the manager recorded for a failed attempt.
func failedRun(message, rule, cause string) *domain.DevMachineAgentRun {
	class := string(domain.FailureProvider)
	return &domain.DevMachineAgentRun{Status: domain.DevMachineAgentRunStatusFailed, ErrorMessage: &message, FailureClass: &class, FailureRule: &rule, FailureCause: &cause}
}

// Production (KUA-211): OpenCode's provider answered "Insufficient balance"
// six times and each failure took the agent_failed self-loop, using a visit
// and an iteration. Now the task pauses: the workflow is not consulted.
func TestAnAccountWithoutCreditPausesTheTaskInsteadOfFailingTheStep(t *testing.T) {
	const cause = "The provider account has no credit left: APIError: Insufficient balance (exit code 1). Standard error ended with:\ntimestamp=2026-11-17T13:30:15.525Z level=ERROR run=ses_01 message=failed error=\"APIError: Insufficient balance. Top up at https://opencode.ai/console/wrk_01JTEST0WORKSPACE/billing?credits=1\""
	run := failedRun(domain.ProviderCreditErrorMessage("APIError: Insufficient balance."), domain.FailureRuleProviderCredit, cause)

	task := domain.AgentTask{Pipeline: true, WorkflowVersionID: ptr(uuid.New()), State: "running", Provider: "opencode", Model: "opencode-go/kimi-k9"}
	store := &creditStoreFake{taskStoreFake: &taskStoreFake{task: task}}
	svc := &AgentTaskService{store: store, runtime: &taskRuntimeFake{run: run}}
	require.NoError(t, svc.step(context.Background(), store.task))

	require.True(t, store.paused, "the task pauses")
	require.Empty(t, store.failReason, "a pause is not a failure")
	require.Equal(t, "APIError: Insufficient balance.", store.message)
	require.Contains(t, store.reason, "OpenCode's provider account has no credit left (APIError: Insufficient balance)")
	require.Contains(t, store.reason, "Top up the provider account, then resume the task")
	require.NotContains(t, store.reason, "http")
	require.NotContains(t, store.reason, "wrk_")

	// Outside a workflow the task pauses the same way.
	store = &creditStoreFake{taskStoreFake: &taskStoreFake{task: domain.AgentTask{State: "running", Provider: "claude-code"}}}
	run = failedRun(domain.ProviderCreditErrorMessage("Credit balance is too low"), domain.FailureRuleProviderCredit, "The provider account has no credit left: Credit balance is too low")
	require.NoError(t, (&AgentTaskService{store: store, runtime: &taskRuntimeFake{run: run}}).step(context.Background(), store.task))
	require.True(t, store.paused)
	require.Contains(t, store.reason, "Claude Code's provider account has no credit left (Credit balance is too low)")
}

// Production (KUA-211): agent-2's model did not exist and the agent_failed
// self-loop retried it. The task now fails at once with the model's name and
// where to change it, as a missing sign-in or a resource limit does.
func TestAModelTheProviderDoesNotOfferFailsTheTaskWithoutRetrying(t *testing.T) {
	const cause = `The provider has no model "opencode-go/kimi-k9" (exit code 1). Standard error ended with:` + "\n" + `timestamp=2026-11-17T15:02:44.120Z level=ERROR run=ses_02 message=failed ref=err_01JTEST error="ProviderModelNotFoundError: Model not found: opencode-go/kimi-k9"`
	run := failedRun(domain.ModelNotFoundErrorMessage("opencode-go/kimi-k9"), domain.FailureRuleModelNotFound, cause)

	task := domain.AgentTask{Pipeline: true, WorkflowVersionID: ptr(uuid.New()), State: "running", Provider: "opencode", Model: "opencode-go/kimi-k9"}
	store := &creditStoreFake{taskStoreFake: &taskStoreFake{task: task}}
	svc := &AgentTaskService{store: store, runtime: &taskRuntimeFake{run: run}}
	require.NoError(t, svc.step(context.Background(), store.task))

	require.False(t, store.paused)
	require.Equal(t, domain.FailureProvider, store.failClass)
	require.Equal(t, `Provider failure: the provider has no model "opencode-go/kimi-k9". Set a model it offers on this step's agent profile in Settings → Agents, then retry the task with that model`, store.failReason)

	for name, tc := range map[string]struct {
		task   domain.AgentTask
		model  string
		reason string
	}{
		"an assigned agent": {
			domain.AgentTask{State: "running", Provider: "codex", Model: "gpt-9-codex", AgentProfileID: ptr(uuid.New())}, "gpt-9-codex",
			`Provider failure: the provider has no model "gpt-9-codex". Set a model it offers on the agent's profile in Settings → Agents, then retry the task with that model`,
		},
		"a review": {
			domain.AgentTask{State: "running", Provider: "codex", Model: "gpt-9-codex", Kind: domain.AgentTaskKindReview, WorkflowVersionID: ptr(uuid.New())}, "gpt-9-codex",
			`Provider failure: the provider has no model "gpt-9-codex". Set a model it offers on the reviewer's agent profile in Settings → Agents, or request the review with another model`,
		},
		"a task started with a model": {
			domain.AgentTask{State: "running", Provider: "claude-code", Model: "claude-sonnet-9"}, "claude-sonnet-9",
			`Provider failure: the provider has no model "claude-sonnet-9". Retry the task with a model it offers`,
		},
		"the output named no model": {
			domain.AgentTask{State: "running", Provider: "codex", Model: "gpt-9-codex"}, "",
			`Provider failure: the provider has no model "gpt-9-codex". Retry the task with a model it offers`,
		},
		"neither the output nor the task names one": {
			domain.AgentTask{State: "running", Provider: "opencode"}, "",
			`Provider failure: the provider does not offer the model the agent chose from its own configuration. Retry the task with a model it offers`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			store := &creditStoreFake{taskStoreFake: &taskStoreFake{task: tc.task}}
			run := failedRun(domain.ModelNotFoundErrorMessage(tc.model), domain.FailureRuleModelNotFound, "The provider has no model")
			require.NoError(t, (&AgentTaskService{store: store, runtime: &taskRuntimeFake{run: run}}).step(context.Background(), store.task))
			require.Equal(t, domain.FailureProvider, store.failClass)
			require.Equal(t, tc.reason, store.failReason)
		})
	}
}

// The resumed attempt is told why it was paused, so it continues the work.
func TestAttemptResumedAfterATopUpIsToldToContinue(t *testing.T) {
	prompt := withHandoff("Implement KUA-211", &domain.AgentHandoff{AttemptID: uuid.New(), Status: "failed", FailureRule: domain.FailureRuleProviderCredit}, true, true)
	require.Contains(t, prompt, "paused because the provider account ran out of credit")
	require.Contains(t, prompt, "do not start over")
	require.NotContains(t, prompt, "usage limit")
}
