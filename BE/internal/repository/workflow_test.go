package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/stretchr/testify/require"
)

func workflowIssueCodes(err error) []string {
	var invalid *domain.WorkflowInvalidError
	if !errors.As(err, &invalid) {
		return nil
	}
	codes := []string{}
	for _, issue := range invalid.Issues {
		codes = append(codes, issue.Code)
	}
	return codes
}

func addWorkflowMember(t *testing.T, db *sqlx.DB, ws uuid.UUID, role string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := db.Exec(`INSERT INTO users(id,email,name,password_hash) VALUES($1,$2,'Workflow test','hash')`, id, id.String()+"@test.invalid")
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,$3)`, ws, id, role)
	require.NoError(t, err)
	return id
}

func builtinIDs(t *testing.T, repo *WorkflowRepository, ws uuid.UUID) (uuid.UUID, uuid.UUID) {
	t.Helper()
	require.NoError(t, repo.EnsureBuiltinProfiles(context.Background(), ws))
	profiles, err := repo.Profiles(context.Background(), ws)
	require.NoError(t, err)
	var implementer, reviewer uuid.UUID
	for _, p := range profiles {
		if p.BuiltinKey != nil && *p.BuiltinKey == domain.AgentBuiltinImplementer {
			implementer = p.ID
		}
		if p.BuiltinKey != nil && *p.BuiltinKey == domain.AgentBuiltinReviewer {
			reviewer = p.ID
		}
	}
	require.NotEqual(t, uuid.Nil, implementer)
	require.NotEqual(t, uuid.Nil, reviewer)
	return implementer, reviewer
}

func TestWorkflowSettingsPermissionsValidationAndDefaults(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not set")
	}
	db := isolatedPrivacyDatabase(t, url)
	ctx := context.Background()
	owner := uuid.New()
	ws, team, project := uuid.New(), uuid.New(), uuid.New()
	_, err := db.Exec(`INSERT INTO users(id,email,name,password_hash) VALUES($1,$2,'Owner','hash')`, owner, owner.String()+"@test.invalid")
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO workspaces(id,name,slug,owner_id) VALUES($1,'Workflows',$2,$3)`, ws, ws.String(), owner)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,'owner')`, ws, owner)
	require.NoError(t, err)
	admin := addWorkflowMember(t, db, ws, "admin")
	member := addWorkflowMember(t, db, ws, "member")
	guest := addWorkflowMember(t, db, ws, "guest")
	_, err = db.Exec(`INSERT INTO teams(id,workspace_id,name,key) VALUES($1,$2,'Team','WF')`, team, ws)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO team_statuses(team_id,name,slug,category) VALUES($1,'Todo','todo','unstarted')`, team)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO projects(id,workspace_id,name) VALUES($1,$2,'Project')`, project, ws)
	require.NoError(t, err)
	inProject, plain := uuid.New(), uuid.New()
	_, err = db.Exec(`INSERT INTO issues(id,workspace_id,team_id,project_id,number,identifier_text,title,creator_id,status_id) VALUES
 ($1,$3,$4,$5,1,'WF-1','In project',$6,(SELECT id FROM team_statuses WHERE team_id=$4 LIMIT 1)),
 ($2,$3,$4,NULL,2,'WF-2','No project',$6,(SELECT id FROM team_statuses WHERE team_id=$4 LIMIT 1))`, inProject, plain, ws, team, project, owner)
	require.NoError(t, err)

	repo := NewWorkflowRepository(db)
	implementer, reviewer := builtinIDs(t, repo, ws)
	require.NoError(t, repo.EnsureBuiltinProfiles(ctx, ws))
	profiles, err := repo.Profiles(ctx, ws)
	require.NoError(t, err)
	require.Len(t, profiles, 2, "built-in profiles are created once")

	// Owners and admins edit; members and guests cannot.
	input := domain.AgentProfileInput{Name: "Docs writer", Role: "Technical writer", Behaviour: domain.AgentBehaviourChangesCode, Harness: "codex"}
	for _, denied := range []uuid.UUID{member, guest, uuid.New()} {
		_, err = repo.CreateProfile(ctx, ws, denied, input)
		require.ErrorIs(t, err, ErrWorkflowDenied)
	}
	docs, err := repo.CreateProfile(ctx, ws, admin, input)
	require.NoError(t, err)
	_, err = repo.CreateProfile(ctx, ws, owner, input)
	require.ErrorIs(t, err, ErrAgentProfileNameTaken)

	graph := domain.TeamPipeline(implementer, reviewer)
	raw, err := json.Marshal(graph)
	require.NoError(t, err)
	_, err = repo.CreateWorkflow(ctx, ws, member, "Review loop", "", raw, "created")
	require.ErrorIs(t, err, ErrWorkflowDenied)

	// Invalid workflows cannot be saved.
	invalid := map[string]func(*domain.Pipeline){
		"missing_profile": func(p *domain.Pipeline) { p.Roster[0].ProfileID = uuid.New() },
		"duplicate_role":  func(p *domain.Pipeline) { p.Roster = append(p.Roster, p.Roster[0]) },
	}
	for code, mutate := range invalid {
		broken := domain.TeamPipeline(implementer, reviewer)
		mutate(&broken)
		brokenRaw, err := json.Marshal(broken)
		require.NoError(t, err)
		_, err = repo.CreateWorkflow(ctx, ws, admin, "Broken "+code, "", brokenRaw, "created")
		require.Contains(t, workflowIssueCodes(err), code)
	}
	// A profile of another workspace is a missing profile too.
	otherWorkspaceProfile := uuid.New()
	_, err = db.Exec(`INSERT INTO workspaces(id,name,slug,owner_id) VALUES($1,'Other',$2,$3)`, otherWorkspaceProfile, otherWorkspaceProfile.String(), owner)
	require.NoError(t, err)
	foreign, err := repo.CreateProfile(ctx, otherWorkspaceProfile, owner, input)
	require.ErrorIs(t, err, ErrWorkflowDenied, "the owner is not a member there")
	require.Nil(t, foreign)
	var stored int
	require.NoError(t, db.Get(&stored, `SELECT count(*) FROM workflows WHERE workspace_id=$1`, ws))
	require.Zero(t, stored)

	created, err := repo.CreateWorkflow(ctx, ws, admin, "Implement with review loop", "Example", raw, "created")
	require.NoError(t, err)
	require.Equal(t, 1, created.LatestVersion)
	saved, err := repo.SaveVersion(ctx, ws, created.ID, owner, 1, "Implement with review loop", "Example v2", raw)
	require.NoError(t, err)
	require.Equal(t, 2, saved.LatestVersion)
	_, err = repo.SaveVersion(ctx, ws, created.ID, owner, 1, "Implement with review loop", "", raw)
	require.ErrorIs(t, err, ErrWorkflowStale, "saving over a newer version is refused")
	_, err = repo.SaveVersion(ctx, ws, created.ID, member, 2, "Implement with review loop", "", raw)
	require.ErrorIs(t, err, ErrWorkflowDenied)
	_, err = db.Exec(`UPDATE workflow_versions SET graph='{}' WHERE workflow_id=$1`, created.ID)
	require.Error(t, err, "versions are immutable")
	versions, err := repo.Versions(ctx, ws, created.ID)
	require.NoError(t, err)
	require.Len(t, versions, 2)

	// A profile the workflow uses cannot be archived; an unused one can.
	require.ErrorIs(t, repo.ArchiveProfile(ctx, ws, reviewer, owner), ErrAgentProfileInUse)

	// A saved version's semantics never change under it: the behaviour of a
	// profile any version uses is fixed (a reviewer that changed code would
	// edit the worktree, and running tasks would find no transition). Its
	// role is only a label, so it and every other field stay editable, as
	// do unused profiles.
	toImplementer := domain.AgentProfileInput{Name: "Reviewer", Role: "Reviewer", Behaviour: domain.AgentBehaviourChangesCode, Harness: "codex"}
	_, err = repo.UpdateProfile(ctx, ws, reviewer, owner, toImplementer)
	require.ErrorIs(t, err, ErrAgentProfileBehaviourInUse)
	toPlanner := toImplementer
	toPlanner.Behaviour = domain.AgentBehaviourPlans
	_, err = repo.UpdateProfile(ctx, ws, reviewer, owner, toPlanner)
	require.ErrorIs(t, err, ErrAgentProfileBehaviourInUse)
	var behaviour, role string
	require.NoError(t, db.QueryRow(`SELECT behaviour,role FROM agent_profiles WHERE id=$1`, reviewer).Scan(&behaviour, &role))
	require.Equal(t, domain.AgentBehaviourReviews, behaviour)
	require.Equal(t, "Reviewer", role, "the built-in profiles are labelled with their name")
	renamed, err := repo.UpdateProfile(ctx, ws, reviewer, owner, domain.AgentProfileInput{Name: "Strict reviewer", Role: "Implementer of last resort", Behaviour: domain.AgentBehaviourReviews, Harness: "codex", Model: "gpt-5.5"})
	require.NoError(t, err, "the label and the model change freely while the behaviour stays")
	require.Equal(t, "gpt-5.5", renamed.Model)
	require.Equal(t, "Implementer of last resort", renamed.Role)
	require.Equal(t, domain.AgentBehaviourReviews, renamed.Behaviour)
	docsAsPlanner := input
	docsAsPlanner.Behaviour, docsAsPlanner.Role = domain.AgentBehaviourPlans, ""
	planner, err := repo.UpdateProfile(ctx, ws, docs.ID, owner, docsAsPlanner)
	require.NoError(t, err, "an unused profile may change behaviour, and a role is optional")
	require.Equal(t, domain.AgentBehaviourPlans, planner.Behaviour)
	_, err = db.Exec(`UPDATE agent_profiles SET behaviour='manages' WHERE id=$1`, docs.ID)
	require.Error(t, err, "the database knows the three behaviours only")
	_, err = db.Exec(`UPDATE agent_profiles SET role=$2 WHERE id=$1`, docs.ID, "  padded ")
	require.Error(t, err, "a stored role is trimmed")
	// An archived workflow keeps its versions, which running tasks may pin.
	_, err = db.Exec(`UPDATE workflows SET archived_at=now() WHERE id=$1`, created.ID)
	require.NoError(t, err)
	_, err = repo.UpdateProfile(ctx, ws, reviewer, owner, toImplementer)
	require.ErrorIs(t, err, ErrAgentProfileBehaviourInUse)
	_, err = db.Exec(`UPDATE workflows SET archived_at=NULL WHERE id=$1`, created.ID)
	require.NoError(t, err)
	require.NoError(t, repo.ArchiveProfile(ctx, ws, docs.ID, owner))

	// Defaults: project, then team, then workspace; none is Standard.
	resolve := func(issue uuid.UUID, chosen *string) *domain.WorkflowVersion {
		t.Helper()
		version, err := repo.ResolveWorkflow(ctx, ws, issue, chosen)
		require.NoError(t, err)
		return version
	}
	require.Nil(t, resolve(plain, nil), "without defaults tasks run Standard")
	require.ErrorIs(t, repo.SetDefault(ctx, ws, member, domain.WorkflowScopeWorkspace, ws, &created.ID, false), ErrWorkflowDenied)
	require.NoError(t, repo.SetDefault(ctx, ws, admin, domain.WorkflowScopeWorkspace, ws, &created.ID, false))
	version := resolve(plain, nil)
	require.NotNil(t, version)
	require.Equal(t, 2, version.Version, "a new task pins the latest version")
	require.NoError(t, repo.SetDefault(ctx, ws, admin, domain.WorkflowScopeTeam, team, nil, false))
	require.Nil(t, resolve(plain, nil), "the team chose Standard")
	require.NoError(t, repo.SetDefault(ctx, ws, admin, domain.WorkflowScopeProject, project, &created.ID, false))
	require.NotNil(t, resolve(inProject, nil), "the project overrides its team")
	require.NoError(t, repo.SetDefault(ctx, ws, admin, domain.WorkflowScopeTeam, team, nil, true))
	require.NotNil(t, resolve(plain, nil), "the team inherits the workspace default again")
	standard := domain.StandardWorkflowID
	require.Nil(t, resolve(plain, &standard), "a task can choose Standard")
	require.ErrorIs(t, repo.SetDefault(ctx, ws, admin, domain.WorkflowScopeTeam, uuid.New(), nil, false), ErrWorkflowScopeNotFound)

	// Archiving clears the defaults that chose it; it can no longer be chosen.
	require.NoError(t, repo.ArchiveWorkflow(ctx, ws, created.ID, owner))
	require.Nil(t, resolve(plain, nil))
	chosen := created.ID.String()
	_, err = repo.ResolveWorkflow(ctx, ws, plain, &chosen)
	require.ErrorIs(t, err, ErrWorkflowNotFound)

	// Every change is audited with its actor.
	var audited int
	require.NoError(t, db.Get(&audited, `SELECT count(*) FROM workflow_audit_events WHERE workspace_id=$1 AND entity='workflow' AND entity_id=$2`, ws, created.ID))
	require.Equal(t, 3, audited, "created, version saved, archived")
	require.NoError(t, db.Get(&audited, `SELECT count(*) FROM workflow_audit_events WHERE workspace_id=$1 AND entity='workflow_default' AND actor_id=$2`, ws, admin))
	require.Equal(t, 4, audited)
}

// TestWorkflowTaskMovesThroughTheRepository applies the runner's moves to a
// real task: the version is pinned at delegation, a reviewer step creates a
// review task, its completion wakes the waiting step, CI results never queue
// Standard follow-ups, and only the creator or an owner/admin decides.
func workflowTaskForClockTest(t *testing.T, db *sqlx.DB, repo *AgentTaskRepository, ctx context.Context, legacy domain.AgentTask, fixture environmentRaceFixture, maxMinutes int) domain.AgentTask {
	t.Helper()
	ws := legacy.WorkspaceID
	_, err := db.Exec(`UPDATE agent_tasks SET state='completed' WHERE id=$1`, legacy.ID)
	require.NoError(t, err)
	workflows := NewWorkflowRepository(db)
	implementer, reviewer := builtinIDs(t, workflows, ws)
	pipeline := domain.TeamPipeline(implementer, reviewer)
	pipeline.Budget.MaxMinutes = maxMinutes
	raw, err := json.Marshal(pipeline)
	require.NoError(t, err)
	created, err := workflows.CreateWorkflow(ctx, ws, fixture.userID, "Review loop", "", raw, "created")
	require.NoError(t, err)
	chosen := created.ID.String()
	version, err := workflows.ResolveWorkflow(ctx, ws, legacy.IssueID, &chosen)
	require.NoError(t, err)
	task, err := repo.Create(ctx, ws, *legacy.ConversationID, domain.AgentTaskRequest{RequestID: uuid.New(), Prompt: "Add dark mode", Provider: "claude-code", Workflow: version})
	require.NoError(t, err)
	return *task
}

// KUA-153: a task blocked longer than its budget has no running clock until it
// first leaves queued for real work (preparing).
func TestWorkflowClockStartsAtFirstRealWork(t *testing.T) {
	db, repo, ctx, legacy, fixture := taskRecoveryFixture(t)
	task := workflowTaskForClockTest(t, db, repo, ctx, legacy, fixture, 60)
	require.Nil(t, task.WorkflowStartedAt, "a queued task has no clock")

	// Simulate a long block behind another issue: creation is long ago, but
	// the task is still queued and the clock has not started.
	_, err := db.Exec(`UPDATE agent_tasks SET created_at=now()-interval '2 days' WHERE id=$1`, task.ID)
	require.NoError(t, err)
	var created *time.Time
	require.NoError(t, db.Get(&created, `SELECT created_at FROM agent_tasks WHERE id=$1`, task.ID))
	require.True(t, created.Before(time.Now().Add(-48*time.Hour)))
	require.NoError(t, db.Get(&created, `SELECT workflow_started_at FROM agent_tasks WHERE id=$1`, task.ID))
	require.Nil(t, created, "queued time does not start the budget")

	prepareTaskStart(t, db, repo, ctx, task, fixture)
	var started *time.Time
	require.NoError(t, db.Get(&started, `SELECT workflow_started_at FROM agent_tasks WHERE id=$1`, task.ID))
	require.NotNil(t, started)
	require.WithinDuration(t, time.Now(), *started, time.Minute, "the clock starts at preparing, not at creation")

	current, err := repo.Get(ctx, task.WorkspaceID, task.ID)
	require.NoError(t, err)
	deadline := current.Cursor().StartedAt
	pipeline, err := domain.ParsePipeline(currentVersionGraph(t, db, *current))
	require.NoError(t, err)
	require.NotNil(t, pipeline.Budget.Workflow().BudgetDeadline(current.Cursor()))
	require.True(t, pipeline.Budget.Workflow().BudgetDeadline(current.Cursor()).After(time.Now()), "a full budget remains after the block")
	require.False(t, deadline.IsZero())
}

func currentVersionGraph(t *testing.T, db *sqlx.DB, task domain.AgentTask) []byte {
	t.Helper()
	var raw []byte
	require.NoError(t, db.Get(&raw, `SELECT graph FROM workflow_versions WHERE id=$1`, *task.WorkflowVersionID))
	return raw
}

// KUA-171: waiting_input stops the clock; leaving it adds the time waited to
// the budget start, so a person's question does not use up the budget.
func TestWorkflowWaitingInputStopsTheClock(t *testing.T) {
	db, repo, ctx, legacy, fixture := taskRecoveryFixture(t)
	task := workflowTaskForClockTest(t, db, repo, ctx, legacy, fixture, 60)
	prepareTaskStart(t, db, repo, ctx, task, fixture)

	require.NoError(t, db.Get(&task, `UPDATE agent_tasks SET state='running' WHERE id=$1 RETURNING *`, task.ID))
	require.NoError(t, db.Get(&task, `UPDATE agent_tasks SET lease_token=gen_random_uuid(),lease_expires_at=now()+interval '5 minutes' WHERE id=$1 RETURNING *`, task.ID))
	require.NoError(t, repo.Transition(ctx, task, "waiting_input", "Waiting for your input"))
	var held *time.Time
	require.NoError(t, db.Get(&held, `SELECT workflow_held_since FROM agent_tasks WHERE id=$1`, task.ID))
	require.NotNil(t, held, "waiting_input holds the clock")

	_, err := db.Exec(`UPDATE agent_tasks SET workflow_held_since=now()-interval '2 hours' WHERE id=$1`, task.ID)
	require.NoError(t, err)
	var started *time.Time
	require.NoError(t, db.Get(&started, `SELECT workflow_started_at FROM agent_tasks WHERE id=$1`, task.ID))
	require.NoError(t, db.Get(&task, `SELECT * FROM agent_tasks WHERE id=$1`, task.ID))
	require.NoError(t, repo.Transition(ctx, task, "running", "Input received"))
	var budgetFrom *time.Time
	require.NoError(t, db.Get(&budgetFrom, `SELECT workflow_budget_from FROM agent_tasks WHERE id=$1`, task.ID))
	require.NotNil(t, budgetFrom)
	require.WithinDuration(t, started.Add(2*time.Hour), *budgetFrom, time.Minute)
	require.NoError(t, db.Get(&held, `SELECT workflow_held_since FROM agent_tasks WHERE id=$1`, task.ID))
	require.Nil(t, held, "the hold ends with the wait")
}
