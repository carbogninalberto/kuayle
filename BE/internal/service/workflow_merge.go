package service

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/pkg/audit"
	gh "github.com/kuayle/kuayle-backend/pkg/github"
	log "github.com/sirupsen/logrus"
)

// SetPullRequests configures the pipeline tick's branch updates and guarded merges.
func (w *PipelineRunner) SetPullRequests(pulls pullRequestReader, merger approvalMerger) {
	w.pulls, w.merger = pulls, merger
}

func (w *PipelineRunner) gate() mergeGate { return mergeGate{pulls: w.pulls, now: w.now} }

// updateBranch asks GitHub to merge the base into the task's pull request
// while its head is still head (update-branch). It returns the new head (""
// when it could not be read), whether GitHub took the update, and whether it
// refused it because the branch conflicts with its base. Any other refusal
// is logged and changes nothing.
func (w *PipelineRunner) updateBranch(ctx context.Context, task domain.AgentTask, target *domain.AgentReviewTarget, head string, behind int) (string, bool, bool) {
	updated, err := w.pulls.UpdatePullRequestBranch(ctx, task.WorkspaceID, target.Repository, target.PullRequestNumber, head)
	var api *gh.APIError
	var unsynced *HeadSyncError
	switch {
	case err == nil, errors.As(err, &unsynced):
		audit.Log("pull_request.branch_updated_by_workflow", task.CreatorID, map[string]interface{}{"workspace_id": task.WorkspaceID, "task_id": task.ID, "repository": target.Repository, "pull_request": target.PullRequestNumber, "behind": behind, "head": updated})
		return updated, true, false
	case errors.As(err, &api) && api.Status == http.StatusUnprocessableEntity && strings.Contains(strings.ToLower(api.Message), "conflict"):
		return "", false, true
	}
	log.WithFields(log.Fields{"task_id": task.ID}).WithError(err).Warn("The workflow could not bring the pull request up to date")
	return "", false, false
}

func (w *PipelineRunner) verifiedUpdates(ctx context.Context, task domain.AgentTask, target *domain.AgentReviewTarget, base, head, from string) (int, string, error) {
	return w.gate().updateChain(ctx, task.WorkspaceID, target.Repository, base, head, from, maxMergeUpdates)
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
