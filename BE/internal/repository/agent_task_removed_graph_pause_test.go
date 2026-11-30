package repository

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// A pause that was stopping its agent when migration 216 removed the task's
// graph workflow ends blocked, not cancelled; with no workflow left to resume
// it carries no pause mark, and its reason says a retry continues it.
func TestAPauseWhoseGraphWasRemovedEndsBlockedForARetry(t *testing.T) {
	db, repo, ctx, task, _ := taskRecoveryFixture(t)
	claimed, err := repo.Claim(ctx)
	require.NoError(t, err)
	require.Equal(t, task.ID, claimed.ID)
	require.NoError(t, repo.Transition(ctx, *claimed, "preparing", "Preparing"))
	require.NoError(t, repo.Transition(ctx, *claimed, "running", "Running"))
	_, err = db.Exec(`UPDATE agent_tasks SET state='cancelling',workflow_paused_at=now(),reason='Pausing: stopping the agent' WHERE id=$1`, task.ID)
	require.NoError(t, err)
	current, err := repo.Get(ctx, task.WorkspaceID, task.ID)
	require.NoError(t, err)
	require.False(t, current.RunsWorkflow())

	require.NoError(t, repo.FinishCancellation(ctx, *current, "Runtime cancellation confirmed"))
	current, err = repo.Get(ctx, task.WorkspaceID, task.ID)
	require.NoError(t, err)
	require.Equal(t, "blocked", current.State)
	require.Equal(t, removedGraphPausedReason, current.Reason)
	require.Nil(t, current.WorkflowPausedAt, "nothing could resume it; a retry continues it")
}
