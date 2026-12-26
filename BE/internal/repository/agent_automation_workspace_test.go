package repository

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
)

func workspaceAutomation(t *testing.T, f automationFixture) *domain.AgentAutomation {
	t.Helper()
	rule := &domain.AgentAutomation{WorkspaceID: f.workspace, OwnerID: f.user, Name: "Workspace pickup", LabelID: &f.label, Instructions: "Implement and wait for human merge approval", MaxActive: 5}
	require.NoError(t, json.Unmarshal([]byte(`{"team_id":null,"status_category":"unstarted"}`), rule))
	require.NoError(t, f.repo.Create(f.ctx, rule, false))
	return rule
}

func TestWorkspaceAutomationPicksUpFutureTeamsAndKeepsTheIssueTeam(t *testing.T) {
	f := newAutomationFixture(t)
	rule := workspaceAutomation(t, f)
	runs, err := f.repo.Claim(f.ctx, 20)
	require.NoError(t, err)
	require.Len(t, runs, 1, "only the labelled Todo issue matches")
	require.Equal(t, f.labelled, runs[0].IssueID)
	require.Equal(t, f.team, runs[0].TeamID)
	team, todo, backlog, issue, parked := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	_, err = f.db.Exec(`INSERT INTO teams(id,workspace_id,name,key) VALUES($1,$2,'Future team','FUT')`, team, f.workspace)
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO team_statuses(id,team_id,name,slug,category) VALUES($1,$3,'Ready','ready','unstarted'),($2,$3,'Ideas','ideas','backlog')`, todo, backlog, team)
	require.NoError(t, err)
	for index, item := range []struct{ id, status uuid.UUID }{{issue, todo}, {parked, backlog}} {
		_, err = f.db.Exec(`INSERT INTO issues(id,workspace_id,team_id,number,identifier_text,title,creator_id,status_id) VALUES($1,$2,$3,$4::int,'FUT-'||$4::int::text,'Future issue',$5,$6)`, item.id, f.workspace, team, index+1, f.user, item.status)
		require.NoError(t, err)
		_, err = f.db.Exec(`INSERT INTO issue_labels(issue_id,label_id) VALUES($1,$2)`, item.id, f.label)
		require.NoError(t, err)
	}
	runs, err = f.repo.Claim(f.ctx, 20)
	require.NoError(t, err)
	require.Len(t, runs, 1, "the Todo category matches in future teams; backlog does not")
	require.Equal(t, issue, runs[0].IssueID)
	require.Equal(t, team, runs[0].TeamID, "delegation uses the issue team")
	require.Equal(t, rule.ID, runs[0].AutomationID)
	read, err := f.repo.Run(f.ctx, f.workspace, runs[0].ID)
	require.NoError(t, err)
	require.Equal(t, team, read.TeamID)
	_, err = f.repo.Decide(f.ctx, f.workspace, runs[0].ID, f.user, true, true)
	require.NoError(t, err)
	lease, err := f.repo.LeaseStart(f.ctx, f.workspace, runs[0].ID)
	require.NoError(t, err)
	require.Equal(t, team, lease.TeamID)
	history, err := f.repo.Runs(f.ctx, f.workspace, &rule.ID, nil, 50)
	require.NoError(t, err)
	require.Len(t, history, 2)
	again, err := f.repo.Claim(f.ctx, 20)
	require.NoError(t, err)
	require.Empty(t, again)
	list, err := f.repo.List(f.ctx, f.workspace)
	require.NoError(t, err)
	require.Len(t, list, 1)
	_, err = f.repo.SetEnabled(f.ctx, f.workspace, rule.ID, false)
	require.NoError(t, err)
	require.NoError(t, f.repo.Delete(f.ctx, f.workspace, rule.ID))
}

func TestWorkspaceAutomationRespectsOwnerAccessAndWorkspaceBoundaries(t *testing.T) {
	f := newAutomationFixture(t)
	rule := workspaceAutomation(t, f)
	actor := uuid.New()
	_, err := f.db.Exec(`INSERT INTO users(id,email,name,password_hash) VALUES($1,$2,'Member','hash')`, actor, actor.String()+"@test.invalid")
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,'member')`, f.workspace, actor)
	require.NoError(t, err)
	_, err = f.db.Exec(`UPDATE agent_automations SET owner_id=$2 WHERE id=$1`, rule.ID, actor)
	require.NoError(t, err)
	_, err = f.db.Exec(`UPDATE teams SET is_private=true WHERE id=$1`, f.team)
	require.NoError(t, err)
	runs, err := f.repo.Claim(f.ctx, 20)
	require.NoError(t, err)
	require.Empty(t, runs, "workspace scope does not grant access to a private team")
	_, err = f.db.Exec(`INSERT INTO team_members(team_id,user_id) VALUES($1,$2)`, f.team, actor)
	require.NoError(t, err)
	runs, err = f.repo.Claim(f.ctx, 20)
	require.NoError(t, err)
	require.Len(t, runs, 1)
	other := newEnvironmentRaceFixture(t, f.db)
	hidden, err := f.repo.List(f.ctx, other.workspaceID)
	require.NoError(t, err)
	require.Empty(t, hidden)
	_, err = f.repo.SetEnabled(f.ctx, other.workspaceID, rule.ID, false)
	require.ErrorIs(t, err, ErrAutomationNotFound)
	_, err = f.repo.Run(f.ctx, other.workspaceID, runs[0].ID)
	require.ErrorIs(t, err, ErrAutomationNotFound)
}

func TestWorkspaceAutomationSchemaCanBeReappliedWithoutLosingRules(t *testing.T) {
	f := newAutomationFixture(t)
	legacy := f.rule(t, nil)
	up, err := os.ReadFile("../../migrations/000221_workspace_automations.up.sql")
	require.NoError(t, err)
	_, err = f.db.Exec(string(up))
	require.NoError(t, err, "a future release can safely apply a previously backported schema")
	rule := workspaceAutomation(t, f)
	_, err = f.db.Exec(string(up))
	require.NoError(t, err)
	var count int
	require.NoError(t, f.db.Get(&count, `SELECT count(*) FROM agent_automations WHERE id IN ($1,$2)`, legacy.ID, rule.ID))
	require.Equal(t, 2, count)
	down, err := os.ReadFile("../../migrations/000221_workspace_automations.down.sql")
	require.NoError(t, err)
	_, err = f.db.Exec(string(down))
	require.ErrorContains(t, err, "Remove workspace-wide", "downgrades cannot silently delete or broaden rules")
	require.NoError(t, f.repo.Delete(f.ctx, f.workspace, rule.ID))
	_, err = f.db.Exec(string(down))
	require.NoError(t, err)
	_, err = f.db.Exec(string(up))
	require.NoError(t, err, "existing team rules survive a downgrade and upgrade")
}
