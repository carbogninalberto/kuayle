package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kuayle/kuayle-backend/internal/domain"
)

var workflowNamespace = uuid.MustParse("2b0f8f36-79a4-4d47-9b55-8f1c0a0b6a95")

// Workflow entry kinds: what entering the final node of a move does.
const (
	WorkflowEnterIteration = "iteration"
	WorkflowEnterPublish   = "publish"
	WorkflowEnterWait      = "wait"
	WorkflowEnterComplete  = "complete"
	WorkflowEnterFail      = "fail"
	WorkflowEnterPause     = "pause"
)

// WorkflowEntry is what entering the last move's node does to the task.
type WorkflowEntry struct {
	Kind   string
	Reason string
	// Iteration: the prompt (original instructions plus this step's section),
	// the trusted instructions and the profile's harness and model.
	Prompt, Instructions, Provider, Model, Thinking string
	ModelServerID                                   *uuid.UUID
	// Wait: when to evaluate the node again without an event (its timeout).
	WakeAt *time.Time
	// Wait: the node waits for a person (an approval, the merge), so the
	// task's creator is told that a review is needed. Not for a wait nobody
	// has to act on: CI, an agent review, a wait a person just continued.
	NeedsPerson bool
}

func workflowEvent(ctx context.Context, tx *sqlx.Tx, task domain.AgentTask) error {
	if task.ConversationID == nil {
		return nil
	}
	if task.Pipeline {
		if err := decisionEvent(ctx, tx, task); err != nil {
			return err
		}
	}
	_, err := conversationEvent(ctx, tx, *task.ConversationID, "task.workflow_updated", map[string]any{"task_id": task.ID, "sequence": task.WorkflowSequence, "node": task.WorkflowNode, "status": task.WorkflowStatus})
	return err
}

// transitionWorkflowTask changes the task's state for a workflow node, or
// only its reason when it already is in that state (one waiting node after
// another). ValidWorkflowTaskTransition forbids entering or leaving
// waiting_input, so its clock hold lives in transitionAgentTask.
func transitionWorkflowTask(ctx context.Context, tx *sqlx.Tx, task *domain.AgentTask, to, reason string, actor *uuid.UUID) error {
	if len(reason) > 2048 {
		reason = reason[:2048]
	}
	if task.State == to {
		if err := tx.GetContext(ctx, task, `UPDATE agent_tasks SET reason=$2,updated_at=now() WHERE id=$1 RETURNING *`, task.ID, reason); err != nil {
			return err
		}
		if task.ConversationID != nil {
			if _, err := conversationEvent(ctx, tx, *task.ConversationID, "task.updated", task); err != nil {
				return err
			}
		}
		return nil
	}
	if !domain.ValidWorkflowTaskTransition(task.State, to) || strings.TrimSpace(reason) == "" {
		return ErrAgentTaskConflict
	}
	from := task.State
	if err := tx.GetContext(ctx, task, `UPDATE agent_tasks SET state=$2,reason=$3,updated_at=now() WHERE id=$1 RETURNING *`, task.ID, to, reason); err != nil {
		return err
	}
	return recordAgentTaskTransition(ctx, tx, *task, from, actor)
}

// WorkflowDecisionTask reads a task for a person's decision on its workflow:
// its creator, or a workspace owner or admin who can see its issue. Guests
// and other members get ErrConversationNotFound, like every task route.
func (r *AgentTaskRepository) WorkflowDecisionTask(ctx context.Context, ws, id uuid.UUID) (*domain.AgentTask, error) {
	tx, task, err := r.decisionTransaction(ctx, ws, id)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return task, nil
}

func (r *AgentTaskRepository) decisionTransaction(ctx context.Context, ws, id uuid.UUID) (*sqlx.Tx, *domain.AgentTask, error) {
	actor, err := conversationActor(ctx, ws)
	if err != nil {
		return nil, nil, err
	}
	tx, err := beginConversationTransaction(ctx, r.db)
	if err != nil {
		return nil, nil, err
	}
	fail := func(err error) (*sqlx.Tx, *domain.AgentTask, error) {
		tx.Rollback()
		return nil, nil, err
	}
	var creator uuid.UUID
	err = tx.GetContext(ctx, &creator, `SELECT creator_id FROM agent_tasks WHERE id=$1 AND workspace_id=$2 AND kind='implement'`, id, ws)
	if errors.Is(err, sql.ErrNoRows) {
		return fail(ErrConversationNotFound)
	}
	if err != nil {
		return fail(err)
	}
	task, err := lockAgentTask(ctx, tx, id, actor == creator)
	if err != nil {
		return fail(err)
	}
	if actor != creator {
		var role string
		err = tx.GetContext(ctx, &role, `SELECT role FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 FOR SHARE`, ws, actor)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && role != domain.RoleOwner && role != domain.RoleAdmin) {
			return fail(ErrConversationNotFound)
		}
		if err != nil {
			return fail(err)
		}
		var visible bool
		if err = tx.GetContext(ctx, &visible, `SELECT EXISTS(SELECT 1 FROM issues i WHERE i.id=$1 AND i.workspace_id=$2 AND i.team_id=$3 AND `+teamVisible(ctx, "i.team_id")+`)`, task.IssueID, ws, task.TeamID); err != nil {
			return fail(err)
		}
		if !visible {
			return fail(ErrConversationNotFound)
		}
	}
	return tx, task, nil
}

// WorkflowEntryState is the task state entering a node of this kind leads
// to ("cancelling" for a failure, which cleanup then settles as failed).
func WorkflowEntryState(kind string) string {
	switch kind {
	case WorkflowEnterIteration:
		return "queued"
	case WorkflowEnterWait:
		return "awaiting_review"
	case WorkflowEnterPublish:
		return "publishing"
	case WorkflowEnterComplete:
		return "completed"
	case WorkflowEnterFail:
		return "cancelling"
	case WorkflowEnterPause:
		return "blocked"
	}
	return ""
}

func markWorkflowReviewNotice(ctx context.Context, tx *sqlx.Tx, task domain.AgentTask, needsPerson bool, actor *uuid.UUID) error {
	pending := needsPerson && task.CreatorID != uuid.Nil && (actor == nil || *actor != task.CreatorID)
	_, err := tx.ExecContext(ctx, `UPDATE agent_task_transitions SET notification_pending=$2
 WHERE sequence=(SELECT max(sequence) FROM agent_task_transitions WHERE task_id=$1 AND to_state='awaiting_review')`, task.ID, pending)
	if err != nil || !needsPerson {
		return err
	}
	// A watch for awaiting_review is due when a person is needed (KUA-165),
	// also when the creator made the change and is not notified.
	return markTaskWatchersDue(ctx, tx, task, "awaiting_review", pending)
}

func nullTime(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}
	return &at
}

func truncateBytes(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	for limit > 0 && (value[limit]&0xC0) == 0x80 {
		limit--
	}
	return value[:limit]
}

// workflowIteration starts the next coding iteration of the task like a
// retry: a new generation and run on the same worktree and branch, with the
// agent step's prompt and profile. Nothing of the previous run may still be
// active.
func workflowIteration(ctx context.Context, tx *sqlx.Tx, task *domain.AgentTask, entry WorkflowEntry, actor *uuid.UUID) error {
	var pending bool
	err := tx.GetContext(ctx, &pending, `SELECT EXISTS(SELECT 1 FROM dev_machine_agent_runs WHERE task_id=$1 AND status IN ('queued','starting','running','waiting_input'))
 OR EXISTS(SELECT 1 FROM dev_machine_operations o WHERE (o.checkout_id=$2 OR o.agent_run_id IN (SELECT id FROM dev_machine_agent_runs WHERE task_id=$1)) AND o.status IN ('pending','leased') AND o.action NOT IN ('start_preview','stop_preview'))`, task.ID, task.CheckoutID)
	if err != nil {
		return err
	}
	if pending {
		return ErrAgentTaskConflict
	}
	if strings.TrimSpace(entry.Prompt) == "" || len(entry.Prompt) > 32768 || entry.Provider == "" {
		return ErrConversationInvalid
	}
	if entry.ModelServerID == nil {
		if entry.ModelServerID, err = defaultModelServer(ctx, tx, task.WorkspaceID, entry.Provider); err != nil {
			return err
		}
	}
	if err = tx.GetContext(ctx, task, `UPDATE agent_tasks t SET prompt=$2,agent_instructions=$3,provider=$4,model=$5,thinking=$6,model_server_id=$7,generation=generation+1,run_id=gen_random_uuid(),failure_count=0,failure_pending=false,failure_class=NULL,sign_in_required=false,usage_limit_message=NULL,usage_limit_resets_at=NULL,usage_limit_resume_at=NULL,provider_credit_exhausted=false,resume_native_session=false,platform_retries=0,platform_retry_pending=false,lease_token=NULL,lease_expires_at=NULL,next_poll_at=now(),issue_status_id=i.status_id,issue_updated_at=i.updated_at
 FROM issues i WHERE t.id=$1 AND i.id=t.issue_id AND i.workspace_id=t.workspace_id AND i.team_id=t.team_id RETURNING t.*`,
		task.ID, entry.Prompt, entry.Instructions, entry.Provider, entry.Model, entry.Thinking, entry.ModelServerID); err != nil {
		return err
	}
	return transitionWorkflowTask(ctx, tx, task, "queued", entry.Reason, actor)
}

func defaultModelServer(ctx context.Context, q sqlx.QueryerContext, ws uuid.UUID, provider string) (*uuid.UUID, error) {
	var server domain.AgentModelServer
	err := sqlx.GetContext(ctx, q, &server, `SELECT * FROM agent_model_servers WHERE workspace_id=$1 AND is_default`, ws)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil || !server.Serves(provider) {
		return nil, err
	}
	return &server.ID, nil
}

// recordedReviewCI is what webhooks reported about CI on the reviewed
// commit of the task's current attempt. GitHub only reports completed check
// suites, so the list is partial; with none it is unknown.
func recordedReviewCI(ctx context.Context, q sqlx.QueryerContext, reviewed domain.AgentTask, commit string) (domain.AgentReviewCI, error) {
	var suites []struct {
		Name    string `db:"name"`
		Outcome string `db:"outcome"`
	}
	if err := sqlx.SelectContext(ctx, q, &suites, `SELECT name,outcome FROM agent_task_signals WHERE task_id=$1 AND run_id=$2 AND kind='ci' AND head_sha=$3 AND head_sha<>'' ORDER BY created_at,id LIMIT 30`, reviewed.ID, reviewed.RunID, commit); err != nil {
		return domain.AgentReviewCI{}, err
	}
	if len(suites) == 0 {
		return domain.AgentReviewCI{}, nil
	}
	ci := domain.AgentReviewCI{Read: true, Partial: true}
	for _, suite := range suites {
		state := "unknown"
		switch {
		case passedCIOutcomes[suite.Outcome]:
			state = "passed"
		case failedCIOutcomes[suite.Outcome]:
			state = "failed"
		}
		name := suite.Name
		if name == "" {
			name = "CI"
		}
		ci.Checks = append(ci.Checks, domain.AgentReviewCheck{Name: name + " (check suite)", State: state})
	}
	return ci, nil
}

// insertReviewTask creates a review task of the reviewed task's published
// work and its review record, in the caller's transaction.
func insertReviewTask(ctx context.Context, tx *sqlx.Tx, reviewed domain.AgentTask, conversation, creator uuid.UUID, input domain.AgentReviewRequest, published *domain.AgentReviewTarget) (*domain.AgentTask, *domain.AgentReview, error) {
	var attempt int
	if err := tx.GetContext(ctx, &attempt, `SELECT COALESCE(max(attempt),0)+1 FROM agent_reviews WHERE reviewed_task_id=$1 AND commit_sha=$2 AND provider=$3`, reviewed.ID, published.CommitSHA, input.Provider); err != nil {
		return nil, nil, err
	}
	// The reviewer is told what Kuayle knows about CI on the commit: what a
	// workflow just read from GitHub, or else the suites webhooks reported.
	ci := domain.AgentReviewCI{}
	if input.CI != nil {
		ci = *input.CI
	} else {
		var err error
		if ci, err = recordedReviewCI(ctx, tx, reviewed, published.CommitSHA); err != nil {
			return nil, nil, err
		}
	}
	task, err := insertReviewAgentTask(ctx, tx, reviewed, conversation, creator, input, domain.AgentReviewPrompt(*published, input.Focus, ci), "Waiting for a machine to review the pull request")
	if err != nil {
		return nil, nil, err
	}
	comment := "not_requested"
	if input.PostToPullRequest {
		comment = "pending"
	}
	review := &domain.AgentReview{}
	err = tx.GetContext(ctx, review, `INSERT INTO agent_reviews(task_id,workspace_id,reviewed_task_id,requested_by,provider,commit_sha,repository_full_name,pull_request_number,pull_request_url,base_branch,focus,attempt,post_to_pull_request,comment_state)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING *`,
		task.ID, reviewed.WorkspaceID, reviewed.ID, creator, input.Provider, published.CommitSHA, published.Repository, published.PullRequestNumber, published.PullRequestURL, published.BaseBranch, input.Focus, attempt, input.PostToPullRequest, comment)
	if err != nil {
		return nil, nil, err
	}
	if err = recordAgentTaskTransition(ctx, tx, *task, "", &creator); err != nil {
		return nil, nil, err
	}
	return task, review, nil
}

// insertReviewAgentTask inserts a review task of the reviewed task's work
// with prompt: kind review (never published, no repository credentials) on
// the same issue, in the creator's conversation, so that it runs with the
// creator's permissions. Without a model server it runs on the workspace
// default when that speaks the harness's protocol. The caller records its
// creation (recordAgentTaskTransition) once what goes with it is stored.
func insertReviewAgentTask(ctx context.Context, tx *sqlx.Tx, reviewed domain.AgentTask, conversation, creator uuid.UUID, input domain.AgentReviewRequest, prompt, reason string) (*domain.AgentTask, error) {
	if input.ModelServerID == nil {
		var err error
		if input.ModelServerID, err = defaultModelServer(ctx, tx, reviewed.WorkspaceID, input.Provider); err != nil {
			return nil, err
		}
	}
	var task domain.AgentTask
	err := tx.GetContext(ctx, &task, `INSERT INTO agent_tasks(workspace_id,conversation_id,creator_id,issue_id,team_id,request_id,prompt,provider,model,thinking,model_server_id,reason,issue_status_id,issue_updated_at,kind,review_of_task_id)
 SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,i.status_id,i.updated_at,'review',$13 FROM issues i WHERE i.id=$4 AND i.workspace_id=$1 AND i.team_id=$5 RETURNING *`,
		reviewed.WorkspaceID, conversation, creator, reviewed.IssueID, reviewed.TeamID, input.RequestID, prompt, input.Provider, input.Model, input.Thinking, input.ModelServerID, reason, reviewed.ID)
	if err != nil {
		return nil, err
	}
	return &task, nil
}

// closeWorkflowOnFinish records the end of a workflow task that finished
// outside the runner (accepted, merged on GitHub, cancelled or failed by
// cleanup), in the finishing transition's transaction.
func closeWorkflowOnFinish(ctx context.Context, tx *sqlx.Tx, task domain.AgentTask) error {
	if !task.RunsWorkflow() {
		return nil
	}
	status := ""
	switch task.State {
	case "completed":
		status = domain.WorkflowStatusDone
	case "failed", "cancelled":
		status = domain.WorkflowStatusFailed
	default:
		return nil
	}
	if err := cancelMemberTurns(ctx, tx, task); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE agent_tasks SET workflow_status=$2,workflow_wake_at=NULL,workflow_paused_at=NULL,workflow_pause_request=NULL WHERE id=$1`, task.ID, status)
	return err
}

// cancelMemberTurns stops active pipeline members when their root task ends.
// A member locked by its own transition is skipped and finishes independently.
func cancelMemberTurns(ctx context.Context, tx *sqlx.Tx, root domain.AgentTask) error {
	if !root.Pipeline {
		return nil
	}
	var turns []domain.AgentTask
	if err := tx.SelectContext(ctx, &turns, `SELECT t.* FROM agent_tasks t JOIN task_members m ON m.member_task_id=t.id AND m.workspace_id=t.workspace_id
 WHERE m.task_id=$1 AND m.workspace_id=$2 AND t.state IN ('queued','preparing','waiting_for_disk','running','waiting_input') FOR UPDATE OF t SKIP LOCKED`, root.ID, root.WorkspaceID); err != nil {
		return err
	}
	for i := range turns {
		if err := transitionAgentTask(ctx, tx, &turns[i], "cancelling", "The task ended before this turn did", nil); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE agent_tasks SET lease_token=NULL,lease_expires_at=NULL,next_poll_at=now() WHERE id=$1`, turns[i].ID); err != nil {
			return err
		}
	}
	return nil
}

// WorkflowSteps lists the path a task took, under the task's authorization.
func (r *AgentTaskRepository) WorkflowSteps(ctx context.Context, ws, id uuid.UUID) ([]domain.WorkflowStep, error) {
	if _, err := conversationActor(ctx, ws); err != nil {
		return nil, err
	}
	tx, _, err := r.transaction(ctx, id, true)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	steps := []domain.WorkflowStep{}
	err = tx.SelectContext(ctx, &steps, `SELECT * FROM agent_task_workflow_steps WHERE task_id=$1 ORDER BY sequence`, id)
	return steps, err
}

// stepRunColumns reads a run as the timeline shows it. The summary is only
// the harness's final message; a run without one keeps its raw output private
// to the logs.
// $3 is the completion time up to which the reader already has summaries.
const stepRunColumns = `r.id,r.task_id,r.provider_id,COALESCE(r.model,'') AS model,r.status::text AS status,r.created_at,r.started_at,r.completed_at,
 CASE WHEN COALESCE(r.result->>'final_message','')='true' AND ($3::timestamptz IS NULL OR r.completed_at IS NULL OR r.completed_at>$3) THEN r.summary END AS summary,COALESCE(r.result->>'summary_truncated','')='true' AS summary_truncated,
 COALESCE(r.result->>'replies_unknown','')='true' AS replies_unknown,
 r.input_tokens,r.output_tokens,r.cache_read_tokens,r.cache_write_tokens,r.cost_usd`

// StepRuns lists the task's agent runs for its timeline, oldest first, under
// the task's authorization: its newest 200 runs, each on the agent step that
// was the latest one entered when the run was created (a resumed step has
// several), the runs of the review tasks its reviewer steps created, and on
// a pipeline task the runs of its members' tasks, each with the role it
// played (the root's own runs are its writers', each by the writer holding
// the write lock when the run started). A review or member task has
// the creator, conversation and issue of the task it reviews, so whoever
// reads the task reads them. A finished run's summary never changes:
// summariesSince leaves out those of runs that completed at or before it,
// which a view polling the task already holds.
func (r *AgentTaskRepository) StepRuns(ctx context.Context, ws, id uuid.UUID, summariesSince *time.Time) ([]domain.WorkflowStepRun, error) {
	if _, err := conversationActor(ctx, ws); err != nil {
		return nil, err
	}
	tx, task, err := r.transaction(ctx, id, true)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	runs := []domain.WorkflowStepRun{}
	err = tx.SelectContext(ctx, &runs, `SELECT * FROM (
 (SELECT `+stepRunColumns+`,(SELECT max(s.sequence) FROM agent_task_workflow_steps s WHERE s.task_id=r.task_id AND s.generation IS NOT NULL AND s.entered_at<=r.created_at)::int AS step,
  `+runWriter+` AS role
  FROM dev_machine_agent_runs r WHERE r.task_id=$1 AND r.workspace_id=$2 ORDER BY r.created_at DESC,r.id DESC LIMIT 200)
 UNION ALL
 (SELECT `+stepRunColumns+`,s.sequence AS step,NULL::text AS role
  FROM agent_task_workflow_steps s JOIN agent_tasks t ON t.id=s.review_task_id AND t.workspace_id=$2 AND t.kind='review' AND t.review_of_task_id=$1
  JOIN dev_machine_agent_runs r ON r.task_id=t.id AND r.workspace_id=$2 WHERE s.task_id=$1 ORDER BY r.created_at DESC,r.id DESC LIMIT 200)
 UNION ALL
 (SELECT `+stepRunColumns+`,NULL::int AS step,m.role
  FROM task_members m JOIN agent_tasks t ON t.id=m.member_task_id AND t.workspace_id=$2 AND t.kind='review' AND t.review_of_task_id=$1 AND t.creator_id=$4
  JOIN dev_machine_agent_runs r ON r.task_id=t.id AND r.workspace_id=$2 WHERE m.task_id=$1 AND m.workspace_id=$2 ORDER BY r.created_at DESC,r.id DESC LIMIT 200)
 ) runs ORDER BY created_at,id`, id, ws, summariesSince, task.CreatorID)
	return runs, err
}

type WorkflowRun struct {
	Status          string `db:"status"`
	Summary         string `db:"summary"`
	WorktreeChanged *bool  `db:"worktree_changed"`
}

func (r *AgentTaskRepository) WorkflowRun(ctx context.Context, task domain.AgentTask) (*WorkflowRun, error) {
	var run WorkflowRun
	err := r.db.GetContext(ctx, &run, `SELECT status::text, COALESCE(summary,'') AS summary,worktree_changed
 FROM dev_machine_agent_runs WHERE id=$1 AND task_id=$2`, task.RunID, task.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return &run, nil
	}
	return &run, err
}

func retryPipeline(ctx context.Context, tx *sqlx.Tx, task *domain.AgentTask) error {
	if !task.RunsWorkflow() || !task.Pipeline {
		return nil
	}
	// The writer starts again with a fresh budget and the tick asks each role again.
	return tx.GetContext(ctx, task, `UPDATE agent_tasks SET workflow_status='running',workflow_wake_at=NULL,workflow_sequence=workflow_sequence+1,workflow_iterations=workflow_iterations+1,
 workflow_budget_extensions=workflow_budget_extensions+1,workflow_budget_from=now(),workflow_held_since=NULL,pipeline_state=pipeline_state-'stall'-'asked'-'merge' WHERE id=$1 RETURNING *`, task.ID)
}

func joinInstructions(inherited, workflow string) string {
	inherited, workflow = strings.TrimSpace(inherited), strings.TrimSpace(workflow)
	if inherited == "" {
		return workflow
	}
	if workflow == "" {
		return inherited
	}
	return inherited + "\n\n" + workflow
}

// ScopeInstructions are the inherited agent instructions of the task's
// issue, which each workflow iteration combines with its step's profile.
func (r *AgentTaskRepository) ScopeInstructions(ctx context.Context, task domain.AgentTask) (string, error) {
	tx, err := r.db.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	return resolveScopeDefault(ctx, tx, task.WorkspaceID, task.IssueID, "agent_instructions")
}

// ProfileBundle returns the instructions and skills of the agent profile the
// task's current workflow step runs, or nil when the task follows no workflow
// or its step has no profile. Skills are read as they are now: only active,
// enabled skills shared with the whole workspace are given, so a skill turned
// off or moved to a team after it was attached never reaches the agent.
func (r *AgentTaskRepository) ProfileBundle(ctx context.Context, task domain.AgentTask) (*domain.AgentProfileBundle, error) {
	// A task run as an agent identity (an assigned or mentioned agent) uses
	// that profile; a workflow task uses its current step's.
	profileID := task.AgentProfileID
	if task.Pipeline {
		if task.WorkflowNode == nil {
			return nil, nil
		}
		var raw json.RawMessage
		err := r.db.GetContext(ctx, &raw, `SELECT graph FROM workflow_versions WHERE id=$1 AND workspace_id=$2`, task.WorkflowVersionID, task.WorkspaceID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		// A pipeline task's turns are those of the writer holding its
		// write lock.
		pipeline, err := domain.ParsePipeline(raw)
		if err != nil {
			return nil, err
		}
		writer := pipeline.Holder(domain.PipelineHolderRole(task.PipelineState))
		profileID = &writer.ProfileID
	}
	if profileID == nil {
		return nil, nil
	}
	var profile domain.AgentProfile
	err := r.db.GetContext(ctx, &profile, `SELECT * FROM agent_profiles WHERE id=$1 AND workspace_id=$2`, *profileID, task.WorkspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	bundle := &domain.AgentProfileBundle{Name: profile.Name, Role: profile.Role, Behaviour: profile.Behaviour, Instructions: profile.Instructions, Skills: []domain.AgentProfileSkill{}}
	err = r.db.SelectContext(ctx, &bundle.Skills, `SELECT s.name AS name,s.description AS description,s.body AS body FROM agent_profile_skills ps
 JOIN assistant_skills s ON s.id=ps.skill_id AND s.workspace_id=ps.workspace_id
 WHERE ps.profile_id=$1 AND ps.workspace_id=$2 AND s.team_id IS NULL AND s.status='active' AND s.enabled ORDER BY ps.position`, profile.ID, task.WorkspaceID)
	return bundle, err
}
