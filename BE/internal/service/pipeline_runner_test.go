package service

import (
	"strings"
	"testing"

	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestWorkflowInstructionsKeepProfileTextOnlyForHarnessesWithoutProfileFiles(t *testing.T) {
	node := domain.WorkflowNode{ID: "implement", Label: "Implement"}
	for harness, inPrompt := range map[string]bool{"claude-code": false, "codex": false, "opencode": false, "goose": true} {
		got := workflowInstructions("Project rules", domain.AgentProfile{Name: "Implementer", Role: "Senior engineer", Behaviour: domain.AgentBehaviourChangesCode, Harness: harness, Instructions: "Write tests."}, node)
		require.Contains(t, got, "Project rules", harness)
		require.Equal(t, inPrompt, strings.Contains(got, "Write tests."), harness)
		require.Equal(t, inPrompt, strings.Contains(got, `Agent profile "Implementer" (Senior engineer):`), harness)
	}
}
