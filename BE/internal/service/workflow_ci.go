package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	gh "github.com/kuayle/kuayle-backend/pkg/github"
)

type ciRerunner interface {
	RerunFailedJobs(ctx context.Context, ws uuid.UUID, repository string, runs []int64) error
}

func (w *PipelineRunner) rerunFailed(ctx context.Context, ws uuid.UUID, repository string, failed []PullRequestCheck) (ran, done bool) {
	runs := []int64{}
	for _, check := range failed {
		if run := actionsRunID(check.URL); run > 0 && !slices.Contains(runs, run) {
			runs = append(runs, run)
		}
	}
	if w.checks == nil || len(runs) == 0 {
		return false, false
	}
	err := w.checks.RerunFailedJobs(ctx, ws, repository, runs)
	return err == nil, err == nil || rerunRefusal(err) != ""
}

// rerunRefusal words why GitHub will not run the jobs again, or returns ""
// for a failure that may pass on its own (GitHub unreachable).
func rerunRefusal(err error) string {
	if message, disabled := disabledAbilityMessage(err); disabled {
		return message
	}
	var api *gh.APIError
	if errors.As(err, &api) {
		switch {
		case api.Status == 401 || api.Status == 403 || api.Status == 422 && strings.Contains(strings.ToLower(api.Message), "permission"):
			return "the Kuayle GitHub App lacks the Actions write permission needed to run CI jobs again"
		case api.Status >= 500 || api.Status == 429:
			return ""
		}
		return "GitHub refused to run the failed jobs again: " + oneLine(api.Message, 200)
	}
	return ""
}

// ciChecksDetail formats failing checks for the pipeline room within its finding budget.
func ciChecksDetail(checks []PullRequestCheck) string {
	budget := (domain.NotebookFindingBytes - 2 - 2*(len(checks)-1)) / max(len(checks), 1)
	lines := make([]string, 0, len(checks))
	for _, check := range checks {
		lines = append(lines, ciSuiteDetail(fmt.Sprintf("CI check %q failed", check.Name), check.URL, "failure", check.Summary, budget))
	}
	return strings.Join(lines, "\n\n")
}
