package service

import (
	"testing"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/agent"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestResumedAttemptContinuesThePausedSession(t *testing.T) {
	machine := uuid.New()
	task := domain.AgentTask{ID: uuid.New(), Provider: "claude-code", MachineID: &machine, Generation: 2, ResumeNativeSession: true}
	session := uuid.NewString()
	paused := &domain.AgentHandoff{AttemptID: uuid.New(), MachineID: machine, Provider: "claude-code", NativeSessionID: session, Status: "cancelled"}
	require.Equal(t, session, taskSession(task, paused).ResumeID)
	prompt := withHandoff("Add dark mode", paused, true, task.ResumeNativeSession)
	require.Contains(t, prompt, "this continues your previous session")
	require.Contains(t, prompt, "paused by a person")
	require.NotContains(t, prompt, "usage limit")

	// A harness that recorded no session, or a machine that was replaced.
	for _, previous := range []*domain.AgentHandoff{
		{AttemptID: uuid.New(), MachineID: machine, Provider: "claude-code", Status: "cancelled"},
		{AttemptID: uuid.New(), MachineID: uuid.New(), Provider: "claude-code", NativeSessionID: session, Status: "cancelled"},
	} {
		fresh := taskSession(task, previous)
		require.Empty(t, fresh.ResumeID)
		require.True(t, agent.ValidSessionID(fresh.NewID))
		prompt = withHandoff("Add dark mode", previous, false, task.ResumeNativeSession)
		require.Contains(t, prompt, "this is a new session")
		require.Contains(t, prompt, "paused by a person")
		require.Contains(t, prompt, "do not start over")
	}
}
