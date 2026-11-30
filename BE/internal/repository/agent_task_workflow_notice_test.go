package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/stretchr/testify/require"
)

// publishingWorkflowTask is a task on the review loop workflow whose
// implementing step finished and whose pull request is being published.
func publishingWorkflowTask(t *testing.T) (*sqlx.DB, *AgentTaskRepository, context.Context, *domain.AgentTask) {
	t.Helper()
	f := newPauseFixture(t)
	db, repo, ctx, claimed, task, ws := f.db, f.repo, f.ctx, f.claimed, f.task, f.ws
	f.exec(`UPDATE dev_machine_agent_runs SET status='succeeded',completed_at=now(),exit_code=0 WHERE id=$1`, task.RunID)
	moved, err := repo.ApplyPipeline(ctx, *claimed, f.toPublish(task))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO dev_machine_git_refs(workspace_id,machine_id,agent_run_id,issue_id,ref_type,repository_full_name,ref_name,commit_sha,pull_request_number,url,source) VALUES
 ($1,$2,$3,$4,'pull_request','fixture/repo','kuayle/wf',NULL,7,'https://github.com/fixture/repo/pull/7','published'),
 ($1,$2,$3,$4,'commit','fixture/repo','kuayle/wf','0123456789abcdef0123456789abcdef01234567',NULL,NULL,'published')`, ws, *claimed.MachineID, task.RunID, task.IssueID)
	require.NoError(t, err)
	claimed.WorkflowSequence, claimed.WorkflowNode, claimed.WorkflowVisits = moved.WorkflowSequence, moved.WorkflowNode, moved.WorkflowVisits
	return db, repo, ctx, moved
}

// claimTaskNotices claims the pending notices and returns this task's: other
// tests share the database.
func claimTaskNotices(t *testing.T, repo *AgentTaskRepository, ctx context.Context, task uuid.UUID) []domain.AgentTaskNotice {
	t.Helper()
	notices, err := repo.ClaimTaskNotices(ctx, 1000)
	require.NoError(t, err)
	var own []domain.AgentTaskNotice
	for _, notice := range notices {
		if notice.TaskID == task {
			own = append(own, notice)
		}
	}
	return own
}

// A workflow tells the creator that a review is needed when it reaches a step
// that waits for a person, also when the task already waited (for its agent
// review, for CI) and so records no transition; those waits need nobody.
func TestWorkflowNotifiesWhenAStepWaitsForAPerson(t *testing.T) {
	_, repo, ctx, claimed := publishingWorkflowTask(t)
	now := time.Now()
	apply := func(wantNode string, entry WorkflowEntry) *domain.AgentTask {
		t.Helper()
		entry.Reason = "Waiting at " + wantNode
		moved, err := repo.ApplyPipeline(ctx, *claimed, PipelineApply{Sequence: claimed.WorkflowSequence, Phase: wantNode, Entry: entry})
		require.NoError(t, err)
		require.Equal(t, "awaiting_review", moved.State)
		claimed.WorkflowSequence, claimed.WorkflowNode, claimed.WorkflowVisits = moved.WorkflowSequence, moved.WorkflowNode, moved.WorkflowVisits
		return moved
	}

	apply("review", WorkflowEntry{Kind: WorkflowEnterWait})
	require.Empty(t, claimTaskNotices(t, repo, ctx, claimed.ID), "an agent reviews; nobody is needed yet")

	apply("ci", WorkflowEntry{Kind: WorkflowEnterWait, WakeAt: &now})
	require.Empty(t, claimTaskNotices(t, repo, ctx, claimed.ID), "CI is pending; nobody is needed yet")

	// The task already is awaiting_review, so this records no transition.
	moved := apply("ship", WorkflowEntry{Kind: WorkflowEnterWait, WakeAt: &now, NeedsPerson: true})
	notices := claimTaskNotices(t, repo, ctx, claimed.ID)
	require.Len(t, notices, 1)
	require.Equal(t, "awaiting_review", notices[0].State)
	require.Equal(t, domain.NotificationReviewNeeded, domain.AgentTaskNotificationType(notices[0].State))
	require.Equal(t, moved.CreatorID, notices[0].CreatorID)
	require.Empty(t, claimTaskNotices(t, repo, ctx, claimed.ID), "the wait is announced once")
}

// Entering the CI wait from publishing is a transition into awaiting_review,
// but only CI is pending: it is not announced as ready for review.
func TestWorkflowCIWaitDoesNotAskForReview(t *testing.T) {
	_, repo, ctx, claimed := publishingWorkflowTask(t)
	moved, err := repo.ApplyPipeline(ctx, *claimed, PipelineApply{Sequence: claimed.WorkflowSequence, Phase: "ci", Entry: WorkflowEntry{Kind: WorkflowEnterWait, Reason: "Waiting for CI"}})
	require.NoError(t, err)
	require.Equal(t, "awaiting_review", moved.State)
	require.Empty(t, claimTaskNotices(t, repo, ctx, claimed.ID))
}
