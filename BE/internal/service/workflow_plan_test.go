package service

import (
	"testing"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestImplementerContractIncludesQAAndTests(t *testing.T) {
	task := domain.AgentTask{Prompt: "Add dark mode"}
	related := []domain.RelatedWork{{Identifier: "ENG-2", Relation: "sibling", Title: "Other"}}
	build := withContract("Add dark mode", task, related)
	require.NotContains(t, build, "Planning step")
	require.Contains(t, build, "Manual QA")
	require.Contains(t, build, "run the tests relevant to your change")
}

func TestAStepRunByAnotherProfileStartsAFreshSession(t *testing.T) {
	machine := uuid.New()
	native := "0199a213-81c0-7800-8aa1-bbab2a035a53"
	task := domain.AgentTask{ID: uuid.New(), Provider: "codex", MachineID: &machine}
	same := &domain.AgentHandoff{Provider: "codex", Status: "succeeded", MachineID: machine, NativeSessionID: native}
	require.Equal(t, native, taskSession(task, same).ResumeID, "the same profile continues its session")
	other := &domain.AgentHandoff{Provider: "codex", Status: "succeeded", MachineID: machine, NativeSessionID: native, OtherProfile: true}
	require.Empty(t, taskSession(task, other).ResumeID)
	continued := &domain.AgentHandoff{Provider: "codex", Status: "failed", MachineID: machine, NativeSessionID: native, ContinuedInteractively: true, OtherProfile: true}
	require.Empty(t, taskSession(task, continued).ResumeID)
	claude := task
	claude.Provider = "claude-code"
	require.NotEmpty(t, taskSession(claude, other).NewID)
	// The handoff then says the session is new.
	require.Contains(t, withHandoff("Build", other, taskSession(task, other).ResumeID != "", false), "this is a new session")
}
