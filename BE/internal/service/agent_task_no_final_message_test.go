package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/stretchr/testify/require"
)

// Production (KUA-136): OpenCode runs stopped on a tool call or a provider
// error and exited 0. The machine now records them as failed with this
// reason, and the task gives it instead of "Native coding iteration failed".
func TestAgentTaskFailsSayingTheAgentWroteNoFinalMessage(t *testing.T) {
	message := domain.NoFinalMessageReason("The harness reported an error: APIError: 429 overloaded")
	require.Equal(t, "The agent ended without a final message, so there is no summary of what it did. The harness reported an error: APIError: 429 overloaded", message)
	require.True(t, domain.IsNoFinalMessageReason(domain.NoFinalMessageReason("")))
	require.False(t, domain.IsNoFinalMessageReason("Native coding iteration failed; stopping execution before retry"))

	store := &taskStoreFake{task: domain.AgentTask{State: "running", Provider: "opencode"}}
	runtime := &taskRuntimeFake{run: &domain.DevMachineAgentRun{Status: domain.DevMachineAgentRunStatusFailed, ErrorMessage: &message}}
	svc := &AgentTaskService{store: store, runtime: runtime}
	require.NoError(t, svc.step(context.Background(), store.task))
	require.Equal(t, message, store.failReason)
}

// Agents reported "not committed or pushed: this container has no git
// identity and no GitHub token" as a problem. Publication commits and pushes
// by design, and an implementing attempt is told so; a planning step, which
// must not change anything, is not.
func TestImplementPromptSaysKuayleCommitsAndPushes(t *testing.T) {
	prompt := withContract("Implement dark mode", domain.AgentTask{}, nil)
	require.Contains(t, prompt, "Kuayle commits and pushes for you")
	require.Contains(t, prompt, "no git identity and no GitHub token on purpose")
	require.Contains(t, prompt, "do not report their absence as a problem")
	require.Contains(t, prompt, "a run that ends without one fails")
	require.Equal(t, prompt, withPublication(prompt), "added once")

}

// The retry is not blind: the next attempt of the task is told the previous
// one stopped without concluding, on the worktree it left.
func TestHandoffSaysThePreviousAttemptWroteNoFinalMessage(t *testing.T) {
	previous := &domain.AgentHandoff{AttemptID: uuid.New(), Status: "failed", NoFinalMessage: true, ChangedFiles: []string{"BE/main.go"}}
	prompt := withHandoff("Fix it", previous, false, false)
	require.Contains(t, prompt, "The previous attempt ended without a final message")
	require.Contains(t, prompt, "check the worktree")
	require.Contains(t, prompt, "end with a summary of what was done")
	require.NotContains(t, withHandoff("Fix it", &domain.AgentHandoff{AttemptID: uuid.New(), Status: "failed"}, false, false), "without a final message")
}
