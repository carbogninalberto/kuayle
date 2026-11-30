package machine

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/kuayle/kuayle-backend/internal/domain"
	githubclient "github.com/kuayle/kuayle-backend/pkg/github"
)

// GitIdentity is the commit author recorded for agent publications. The pull
// request itself is opened by the repository-scoped GitHub App installation.
type GitIdentity struct {
	Name  string
	Email string
}

var defaultAgentGitIdentity = GitIdentity{Name: "Kuayle Agent", Email: "agent@kuayle.invalid"}

// SetAgentGitIdentity overrides the commit author for agent publications.
func (m *Manager) SetAgentGitIdentity(identity GitIdentity) {
	m.agentGitIdentity = identity
}

// SetFrontendURL is Kuayle's public address, which links an uploaded bot
// picture in pull request descriptions.
func (m *Manager) SetFrontendURL(frontendURL string) {
	m.frontendURL = frontendURL
}

func (m *Manager) gitIdentity() GitIdentity {
	if m.agentGitIdentity.Name == "" || m.agentGitIdentity.Email == "" {
		return defaultAgentGitIdentity
	}
	return m.agentGitIdentity
}

// Refresh a previously published task worktree before the next harness starts.
func (m *Manager) syncBeforeTaskVisit(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun, services []domain.DevMachineService, checkout *domain.DevMachineCheckout) error {
	published, err := m.store.LastPublishedCommit(ctx, run.ID)
	if err != nil || published == "" {
		return err
	}
	_, token, err := m.repositoryTokenFor(ctx, machine, checkout.RepositoryFullName, true)
	if err != nil {
		return errors.New("checkout_sync_failed: repository credential unavailable")
	}
	policy, err := m.store.GetPolicy(ctx, machine.WorkspaceID)
	if err != nil {
		return err
	}
	identity := m.gitIdentity()
	if policy != nil && policy.AgentGitName != nil && policy.AgentGitEmail != nil {
		identity = GitIdentity{Name: *policy.AgentGitName, Email: *policy.AgentGitEmail}
	}
	_, err = m.runtime.SyncCheckout(ctx, machine, services, checkout, PublishRequest{
		PublishedCommit: published, Token: token, AuthorName: identity.Name, AuthorEmail: identity.Email,
		Message: "Save pending task changes before follow-up",
	})
	if lostWorkerGrant(err) {
		return err
	}
	var blocked *checkoutSyncBlockedError
	if errors.As(err, &blocked) {
		// The implementing agent can resolve the saved merge in this visit.
		return nil
	}
	if err != nil {
		return errors.New("checkout_sync_failed: " + strings.ReplaceAll(err.Error(), token, "[redacted]"))
	}
	return nil
}

// publishAgent commits, pushes and opens the pull request for a completed
// attempt or an approved stopped task. The harness never receives the credential.
func (m *Manager) publishAgent(ctx context.Context, machine *domain.DevMachine, op *domain.DevMachineOperation) error {
	publication, err := m.store.GetPublication(ctx, *op)
	if err != nil {
		return err
	}
	switch publication.Step.Status {
	case domain.DevMachineAgentRunStepStatusSucceeded, domain.DevMachineAgentRunStepStatusFailed, domain.DevMachineAgentRunStepStatusCancelled, domain.DevMachineAgentRunStepStatusSkipped:
		return nil
	}
	run, err := m.store.GetAgentRunInternal(ctx, publication.Step.AgentRunID)
	if err != nil {
		return err
	}
	if run == nil || run.TaskID == nil || run.CheckoutID == nil {
		return &terminalOperationError{code: "publication_unavailable", message: "Publication requires the original task checkout"}
	}
	checkout, err := m.store.GetCheckoutInternal(ctx, *run.CheckoutID)
	if err != nil {
		return err
	}
	if checkout == nil || checkout.Status != "ready" || checkout.MachineID != machine.ID || checkout.WorkspaceID != machine.WorkspaceID || checkout.ScopeKey != run.TaskID.String() {
		return &terminalOperationError{code: "publication_unavailable", message: "Task checkout is unavailable"}
	}
	owner, repository, ok := splitRepositoryFullName(checkout.RepositoryFullName)
	if !ok {
		return &terminalOperationError{code: "publication_unavailable", message: "Task repository is invalid"}
	}
	services, err := m.store.ListServices(ctx, machine.WorkspaceID, machine.ID)
	if err != nil {
		return err
	}
	if publication.FromStoppedTask && publication.Step.Status == domain.DevMachineAgentRunStepStatusQueued {
		status, scanErr := m.runtime.ScanWorktree(ctx, machine, services, WorktreeScanJob{
			Path: checkout.WorkspacePath, Branch: checkout.WorkingBranch, BaseBranch: checkout.BaseBranch,
			Request: domain.WorktreeScanRequest{Kind: domain.WorktreeScanStatus}, PublicationStatus: true,
		})
		if scanErr != nil || status == nil || status.Commit == "" || status.Truncated {
			return &terminalOperationError{code: "publication_unavailable", message: domain.StoppedPublicationUnavailable}
		}
		// Before the first push, compare with the base. An unknown base falls
		// through to the publisher, which fetches it from GitHub.
		firstPushAtBase := publication.PublishedCommit == "" && status.Ahead != nil && *status.Ahead == 0
		if !status.Dirty && (status.Commit == publication.PublishedCommit || firstPushAtBase) {
			return m.store.CompletePublication(ctx, *op, domain.AgentPublicationResult{})
		}
	}
	// Record that publication started before changing the checkout.
	// A retried operation can then finish pushing or opening the same draft.
	if err = m.store.StartPublication(ctx, *op); err != nil {
		return err
	}
	githubAPI, installationID, repoName, err := m.repositoryInstallation(ctx, machine, checkout.RepositoryFullName)
	if err != nil {
		return &terminalOperationError{code: "publication_github_unavailable", message: "Repository-scoped GitHub App token is unavailable"}
	}
	grant, err := githubAPI.GetPublicationToken(ctx, installationID, repoName)
	if err != nil {
		return &terminalOperationError{code: "publication_github_unavailable", message: "Repository-scoped GitHub App token is unavailable"}
	}
	token := grant.Token
	if err := m.registerRuntimeCredential(ctx, machine.ID, token, grant.ExpiresAt); err != nil {
		return fmt.Errorf("runtime_credential_registration_failed: %w", err)
	}
	title := truncateText(publication.IssueIdentifier+": "+publication.IssueTitle, 240)
	identity := m.gitIdentity()
	// A workspace-configured author (e.g. a verified GitHub email) takes
	// precedence over the deployment default.
	if publication.AuthorName != "" && publication.AuthorEmail != "" {
		identity = GitIdentity{Name: publication.AuthorName, Email: publication.AuthorEmail}
	}
	// Commits others pushed to the pull request branch (a maintainer merging the
	// base branch into it) come first, so this publication builds on them
	// instead of being refused. When the agent rewrote the commits Kuayle
	// published itself, the sync returns Kuayle's published commit as the lease
	// for a guarded force push instead of changing the checkout.
	request := PublishRequest{
		AuthorName: identity.Name, AuthorEmail: identity.Email, Token: token, WorkflowsWrite: grant.WorkflowsWrite, PublishedCommit: publication.PublishedCommit,
		IssueIdentifier: publication.IssueIdentifier, Message: title + "\n\nKuayle agent task " + run.TaskID.String(),
	}
	request.Lease, err = m.runtime.SyncCheckout(ctx, machine, services, checkout, request)
	if lostWorkerGrant(err) {
		return err
	}
	if err != nil {
		var blocked *checkoutSyncBlockedError
		if errors.As(err, &blocked) {
			return blocked.publicationError(token)
		}
		return errors.New("checkout_sync_failed: " + strings.ReplaceAll(safeError(err), token, "[redacted]"))
	}
	if publication.FromStoppedTask {
		// An open pull request must be a draft before its branch receives
		// unchecked changes.
		if _, err = stoppedPullRequest(githubAPI, token, owner, repository, checkout); err != nil {
			return errors.New("pull_request_failed: " + strings.ReplaceAll(safeError(err), token, "[redacted]"))
		}
	}
	commit, err := m.runtime.PublishCheckout(ctx, machine, services, checkout, request)
	if errors.Is(err, ErrWorkerAmbiguous) || lostWorkerGrant(err) {
		return err
	}
	remains := errors.Is(err, ErrPublishedWorkRemains)
	if err != nil && !remains {
		var terminal *terminalOperationError
		if errors.As(err, &terminal) {
			return &terminalOperationError{code: terminal.code, message: strings.ReplaceAll(terminal.message, token, "[redacted]")}
		}
		var blocked *checkoutSyncBlockedError
		if errors.As(err, &blocked) {
			return blocked.publicationError(token)
		}
		detail := strings.ReplaceAll(err.Error(), token, "[redacted]")
		if match := workflowPushRejection.FindStringSubmatch(detail); match != nil {
			return workflowPermissionError(match[1])
		}
		return errors.New("publication_failed: " + truncateText(detail, 1900))
	}
	result := domain.AgentPublicationResult{}
	if remains && !publication.FromStoppedTask {
		// Nothing was pushed, so the earlier work stays on the branch and in its
		// pull request. An open pull request is named, for the reason that
		// blocks the task: none is created, updated or readied here. Without
		// one, nothing is in a pull request any more (the pull request was
		// squash-merged and closed, and the old branch now conflicts with the
		// base), so this records what a run with nothing to publish records.
		pullRequest, prErr := githubAPI.FindOpenPullRequest(token, owner, repository, checkout.WorkingBranch, checkout.BaseBranch)
		if prErr != nil {
			return errors.New("pull_request_failed: " + strings.ReplaceAll(safeError(prErr), token, "[redacted]"))
		}
		if pullRequest != nil {
			safeURL, valid := safeGitHubPullRequestURL(pullRequest.HTMLURL, checkout.RepositoryFullName)
			if !valid {
				return &terminalOperationError{code: "pull_request_invalid", message: "GitHub returned an unexpected pull request URL"}
			}
			result = domain.AgentPublicationResult{Branch: checkout.WorkingBranch, Remains: true, PullRequestURL: safeURL}
		}
	} else if commit != "" {
		var pullRequest *githubclient.PullRequest
		var prErr error
		if publication.FromStoppedTask {
			pullRequest, prErr = stoppedPullRequest(githubAPI, token, owner, repository, checkout)
		} else {
			pullRequest, prErr = githubAPI.FindOpenPullRequest(token, owner, repository, checkout.WorkingBranch, checkout.BaseBranch)
		}
		if prErr != nil {
			return errors.New("pull_request_failed: " + strings.ReplaceAll(safeError(prErr), token, "[redacted]"))
		}
		// Read the previous screenshot snapshot before an upload can advance it.
		var previous pullRequestContent
		if pullRequest != nil {
			previous = priorPullRequestScreenshots(githubAPI, token, owner, repository, *run.TaskID, pullRequest.Body)
		}
		content := m.pullRequestFiles(ctx, githubAPI, token, run, services, checkout, publication)
		content.earlierScreenshots = previous.earlierScreenshots
		content.notices = append(content.notices, previous.notices...)
		// GitHub shows the description, including the bot's signature, as the
		// bot's first comment.
		body := publication.Bot.Signature(m.frontendURL) + publicationBody(publication, content, m.frontendURL)
		if publication.FromStoppedTask {
			body = "**not validated: published from a failed task**\n\n" + body
		}
		if pullRequest == nil {
			pullRequest, prErr = githubAPI.CreatePullRequest(token, owner, repository, title, checkout.WorkingBranch, checkout.BaseBranch, body, publication.FromStoppedTask)
		} else {
			prErr = githubAPI.UpdatePullRequestBody(token, owner, repository, pullRequest.Number, body)
			if prErr == nil && pullRequest.Draft && !publication.FromStoppedTask {
				prErr = githubAPI.MarkPullRequestReadyForReview(token, pullRequest.NodeID)
			}
		}
		if prErr != nil {
			return errors.New("pull_request_failed: " + strings.ReplaceAll(safeError(prErr), token, "[redacted]"))
		}
		safeURL, valid := safeGitHubPullRequestURL(pullRequest.HTMLURL, checkout.RepositoryFullName)
		if !valid || pullRequest.Number <= 0 {
			return &terminalOperationError{code: "pull_request_invalid", message: "GitHub returned an unexpected pull request URL"}
		}
		result = domain.AgentPublicationResult{Branch: checkout.WorkingBranch, Commit: commit, PullRequestNumber: pullRequest.Number, PullRequestURL: safeURL}
	}
	return m.store.CompletePublication(ctx, *op, result)
}

func (blocked *checkoutSyncBlockedError) publicationError(token string) error {
	detail := strings.ToValidUTF8(strings.ReplaceAll(blocked.detail, token, "[redacted]"), "�")
	return &terminalOperationError{code: domain.PublicationCheckoutBlockedCode, message: truncateText(detail, 1900)}
}

// GitHub may reject the push even after preflight, for example when the
// installation changes during publication. Only surface the rejected path.
var workflowPushRejection = regexp.MustCompile("refusing to allow a GitHub App to (?:create or update|delete) workflow [`']?(\\.github/workflows/[^\r\n]+?)[`']? without [`']?workflows[`']? permission")

func workflowPermissionError(paths string) error {
	return &terminalOperationError{code: domain.PublicationWorkflowsPermissionCode, message: "Publishing requires Workflows: Read and write for " +
		truncateText(strings.ToValidUTF8(paths, "�"), 1400) + ". In Settings → GitHub, use Fix on GitHub to update the app (ask the operator for a shared app), then Accept on GitHub for the installation. Retry publication after acceptance."}
}

func stoppedPullRequest(github githubAPI, token, owner, repository string, checkout *domain.DevMachineCheckout) (*githubclient.PullRequest, error) {
	pullRequest, err := github.FindOpenPullRequest(token, owner, repository, checkout.WorkingBranch, checkout.BaseBranch)
	if err == nil && pullRequest != nil && !pullRequest.Draft {
		err = github.ConvertPullRequestToDraft(token, pullRequest.NodeID)
	}
	return pullRequest, err
}

func truncateText(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	value = value[:limit]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}
