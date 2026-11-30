package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func exampleProfiles() (uuid.UUID, uuid.UUID, map[uuid.UUID]AgentProfile) {
	implementer, reviewer := uuid.New(), uuid.New()
	return implementer, reviewer, map[uuid.UUID]AgentProfile{
		implementer: {ID: implementer, Name: "Implementer", Role: "Implementer", Behaviour: AgentBehaviourChangesCode, Harness: "claude-code"},
		reviewer:    {ID: reviewer, Name: "Reviewer", Role: "Reviewer", Behaviour: AgentBehaviourReviews, Harness: "codex", Model: "gpt-5"},
	}
}

func issueCodes(issues []WorkflowIssue) []string {
	codes := []string{}
	for _, issue := range issues {
		codes = append(codes, issue.Code)
	}
	return codes
}

func TestReviewLoopTemplateIsValid(t *testing.T) {
	implementer, reviewer, profiles := exampleProfiles()
	require.Empty(t, ValidateStoredWorkflowGraph(ReviewLoopWorkflowGraph(implementer, reviewer), profiles))
}

func TestFullCycleTemplateUsesEveryStepAndLoopsFailuresBack(t *testing.T) {
	implementer, reviewer, profiles := exampleProfiles()
	g := FullCycleWorkflowGraph(implementer, reviewer)
	require.Empty(t, ValidateStoredWorkflowGraph(g, profiles))
	types := map[string]bool{}
	for _, node := range g.Nodes {
		types[node.Type] = true
	}
	require.Len(t, types, 7, "start, agent, check, approval, publish, merge and end")
	back := map[string]string{}
	for _, edge := range g.Edges {
		if edge.Target == "implement" && edge.Source != "start" {
			back[edge.Source] = edge.Condition
		}
	}
	require.Equal(t, map[string]string{"implement": WorkflowAgentFailed, "publish": WorkflowPublishFailed,
		"review": WorkflowReviewChangesRequested, "ci": WorkflowChecksFailed, "ship": WorkflowApprovalDenied}, back)
	retry := false
	for _, edge := range g.Edges {
		retry = retry || (edge.Source == "review" && edge.Target == "review" && edge.Condition == WorkflowAgentFailed)
	}
	require.True(t, retry, "a review agent that fails reviews again")

}

func TestWorkflowValidationRejectsUnreachableNode(t *testing.T) {
	implementer, reviewer, profiles := exampleProfiles()
	g := ReviewLoopWorkflowGraph(implementer, reviewer)
	g.Nodes = append(g.Nodes, WorkflowNode{ID: "orphan", Type: WorkflowNodeApproval, Label: "Orphan"})
	g.Edges = append(g.Edges, WorkflowEdge{ID: "orphan-done", Source: "orphan", Target: "done", Condition: WorkflowElse})
	issues := ValidateStoredWorkflowGraph(g, profiles)
	require.Equal(t, []string{"unreachable"}, issueCodes(issues))
	require.Equal(t, "orphan", issues[0].NodeID)
}

func TestWorkflowValidationRejectsUnguardedLoop(t *testing.T) {
	implementer, reviewer, profiles := exampleProfiles()
	g := ReviewLoopWorkflowGraph(implementer, reviewer)
	for i := range g.Nodes {
		g.Nodes[i].MaxVisits = 0
	}
	issues := ValidateStoredWorkflowGraph(g, profiles)
	require.Contains(t, issueCodes(issues), "unguarded_loop")

	// A guard on any node of each loop is enough: the CI loop also passes the reviewer.
	g.Nodes[3].MaxVisits = 3
	require.Empty(t, ValidateStoredWorkflowGraph(g, profiles))

	// A self-loop needs its own guard.
	g.Edges = append(g.Edges, WorkflowEdge{ID: "ship-timeout", Source: "ship", Target: "ship", Condition: WorkflowTimeout})
	g.Nodes[5].TimeoutMinutes = 60
	require.Equal(t, []string{"unguarded_loop"}, issueCodes(ValidateStoredWorkflowGraph(g, profiles)))
}

func TestWorkflowValidationRejectsMissingProfile(t *testing.T) {
	implementer, reviewer, profiles := exampleProfiles()
	g := ReviewLoopWorkflowGraph(implementer, reviewer)
	delete(profiles, reviewer)
	issues := ValidateStoredWorkflowGraph(g, profiles)
	require.Contains(t, issueCodes(issues), "missing_profile")
	// Without the profile the reviewer's verdict conditions are not available either.
	for _, issue := range issues {
		require.Equal(t, "review", issue.NodeID)
	}
	g.Nodes[1].ProfileID = nil
	require.Contains(t, issueCodes(ValidateStoredWorkflowGraph(g, profiles)), "missing_profile")
}

func TestWorkflowValidationStructure(t *testing.T) {
	implementer, reviewer, profiles := exampleProfiles()
	g := ReviewLoopWorkflowGraph(implementer, reviewer)
	g.Nodes = append(g.Nodes, WorkflowNode{ID: "start2", Type: WorkflowNodeStart, Label: "Second start"})
	require.Contains(t, issueCodes(ValidateStoredWorkflowGraph(g, profiles)), "start_count")

	g = ReviewLoopWorkflowGraph(implementer, reviewer)
	var nodes []WorkflowNode
	for _, n := range g.Nodes {
		if n.Type != WorkflowNodeEnd {
			nodes = append(nodes, n)
		}
	}
	g.Nodes = nodes
	codes := issueCodes(ValidateStoredWorkflowGraph(g, profiles))
	require.Contains(t, codes, "missing_end")
	require.Contains(t, codes, "dangling_edge")

	g = ReviewLoopWorkflowGraph(implementer, reviewer)
	g.Edges = append(g.Edges, WorkflowEdge{ID: "bad", Source: "implement", Target: "done", Condition: WorkflowReviewApproved})
	require.Equal(t, []string{"invalid_condition"}, issueCodes(ValidateStoredWorkflowGraph(g, profiles)))

	g = ReviewLoopWorkflowGraph(implementer, reviewer)
	g.Edges = append(g.Edges, WorkflowEdge{ID: "dup", Source: "implement", Target: "done", Condition: WorkflowAgentFinished})
	require.Equal(t, []string{"duplicate_condition"}, issueCodes(ValidateStoredWorkflowGraph(g, profiles)))

	// Timeouts need a timeout on their node.
	g = ReviewLoopWorkflowGraph(implementer, reviewer)
	g.Nodes[4].TimeoutMinutes = 0
	require.Equal(t, []string{"invalid_condition"}, issueCodes(ValidateStoredWorkflowGraph(g, profiles)))
}

func TestParseWorkflowGraphRejectsUnknownFields(t *testing.T) {
	_, err := ParseWorkflowGraph([]byte(`{"nodes":[],"edges":[],"budget":{},"sudo":true}`))
	require.Error(t, err)
	implementer, reviewer, _ := exampleProfiles()
	raw, _ := json.Marshal(ReviewLoopWorkflowGraph(implementer, reviewer))
	g, err := ParseWorkflowGraph(raw)
	require.NoError(t, err)
	require.Len(t, g.Nodes, 8)
}

func TestPersonWaitsStopTheTimeBudget(t *testing.T) {
	start := time.Date(2026, 11, 13, 0, 12, 0, 0, time.UTC)
	g := WorkflowGraph{Budget: WorkflowBudget{MaxMinutes: 60}}
	base := WorkflowCursor{Node: "ship", Visits: map[string]int{}, StartedAt: start}

	// A nil start (a task still queued behind a blocker) has no deadline.
	require.Nil(t, g.Budget.BudgetDeadline(WorkflowCursor{Node: "ship"}))

	// At a person's wait the deadline disappears, so waiting overnight cannot
	// use up the budget.
	held := base
	held.HeldSince = start.Add(20 * time.Minute)
	require.Nil(t, g.Budget.BudgetDeadline(held))

	// Releasing moves the budget start forward by the time held, whether the
	// budget came from StartedAt or from an earlier extension (BudgetFrom).
	released := held.Released(start.Add(20*time.Minute + 16*time.Hour))
	require.True(t, released.HeldSince.IsZero())
	require.Equal(t, start.Add(16*time.Hour), released.BudgetFrom)
	require.Equal(t, start.Add(16*time.Hour+time.Hour), *g.Budget.BudgetDeadline(released))

	extended := held
	extended.BudgetFrom = start.Add(time.Hour)
	released = extended.Released(extended.HeldSince.Add(2 * time.Hour))
	require.Equal(t, start.Add(time.Hour+2*time.Hour), released.BudgetFrom)

	// A cursor that is not held is unchanged, and a wait in the future never
	// moves the budget backwards.
	require.Equal(t, base, base.Released(start.Add(time.Hour)))
	future := base
	future.HeldSince = start.Add(time.Hour)
	require.Equal(t, start, future.Released(start).BudgetFrom, "a future hold moves the budget no earlier than the start")
}

func TestPipelinePhasePromptKeepsLiteralTextAndDropsGraphInputs(t *testing.T) {
	template := "  {{plan}}Build {{unknown}}.\n{{previous_summary}}{{review_comments}}{{failing_checks}}{{diff}}{{plan}}  "
	require.Equal(t, "Build {{unknown}}.", PipelinePhasePrompt(template))
}

func TestStandardGraphPlacesLegacyStates(t *testing.T) {
	g := StandardWorkflowGraph()
	for _, state := range []string{"queued", "running", "validating", "publishing", "awaiting_review", "completed", "failed"} {
		_, ok := g.Node(StandardWorkflowNode(state))
		require.True(t, ok, state)
	}
}

func TestWorkflowStartsWithAnImplementingAgent(t *testing.T) {
	implementer, reviewer, profiles := exampleProfiles()
	g := ReviewLoopWorkflowGraph(implementer, reviewer)
	g.Edges[0].Target = "publish"
	codes := issueCodes(ValidateStoredWorkflowGraph(g, profiles))
	require.Contains(t, codes, "start_target")
	g = ReviewLoopWorkflowGraph(implementer, reviewer)
	g.Edges[0].Target = "review"
	require.Contains(t, issueCodes(ValidateStoredWorkflowGraph(g, profiles)), "start_target")
}

func TestTimeoutsOnlyBoundWaitingSteps(t *testing.T) {
	implementer, reviewer, profiles := exampleProfiles()
	g := ReviewLoopWorkflowGraph(implementer, reviewer)
	// A coding iteration has its own time limit; a timeout transition from it would never fire.
	g.Nodes[1].TimeoutMinutes = 30
	g.Edges = append(g.Edges, WorkflowEdge{ID: "implement-timeout", Source: "implement", Target: "failed", Condition: WorkflowTimeout})
	require.Equal(t, []string{"invalid_condition"}, issueCodes(ValidateStoredWorkflowGraph(g, profiles)))
	// The reviewer waits for its review task, so it can time out.
	g = ReviewLoopWorkflowGraph(implementer, reviewer)
	g.Nodes[3].TimeoutMinutes = 30
	g.Edges = append(g.Edges, WorkflowEdge{ID: "review-timeout", Source: "review", Target: "failed", Condition: WorkflowTimeout})
	require.Empty(t, ValidateStoredWorkflowGraph(g, profiles))
}

// Merging the pull request completes the task, so whatever a Merge step's
// "merged" (or "else") transition leads to would never run: it must lead to
// an End that finishes as done. A timeout may still go elsewhere.
func TestMergeStepLeadsToADoneEnd(t *testing.T) {
	implementer, reviewer, profiles := exampleProfiles()
	withMerge := func(target string, condition string) WorkflowGraph {
		g := ReviewLoopWorkflowGraph(implementer, reviewer)
		g.Nodes = append(g.Nodes, WorkflowNode{ID: "merge", Type: WorkflowNodeMerge, Label: "Ship", TimeoutMinutes: 60})
		for i := range g.Edges {
			if g.Edges[i].Source == "ship" && g.Edges[i].Condition == WorkflowApprovalApproved {
				g.Edges[i].Target = "merge"
			}
		}
		g.Edges = append(g.Edges, WorkflowEdge{ID: "e-merged", Source: "merge", Target: target, Condition: condition})
		return g
	}
	require.Empty(t, ValidateStoredWorkflowGraph(withMerge("done", WorkflowMerged), profiles))
	for _, tc := range []struct{ target, condition string }{
		{"ship", WorkflowMerged},
		{"failed", WorkflowMerged},
		{"ship", WorkflowElse},
	} {
		issues := ValidateStoredWorkflowGraph(withMerge(tc.target, tc.condition), profiles)
		require.Contains(t, issueCodes(issues), "merge_target", "%s on %s", tc.target, tc.condition)
	}
	timeout := withMerge("done", WorkflowMerged)
	timeout.Edges = append(timeout.Edges, WorkflowEdge{ID: "e-merge-timeout", Source: "merge", Target: "ship", Condition: WorkflowTimeout})
	for i := range timeout.Nodes {
		if timeout.Nodes[i].ID == "merge" {
			timeout.Nodes[i].MaxVisits = 2 // the loop back to a person is guarded
		}
	}
	require.Empty(t, ValidateStoredWorkflowGraph(timeout, profiles), "a timeout may lead back to a person")
}

// The Standard graph publishes a finished implementation directly.
func TestStandardGraphPublishesFinishedWork(t *testing.T) {
	graph := StandardWorkflowGraph()
	edge := graph.leaving("implement", WorkflowAgentFinished)
	require.NotNil(t, edge)
	require.Equal(t, "publish", edge.Target)
}

// planThenBuild is start → plan → implement → done, with a planning profile
// added to the example profiles.
func planThenBuild(t *testing.T) (WorkflowGraph, map[uuid.UUID]AgentProfile, uuid.UUID) {
	t.Helper()
	implementer, _, profiles := exampleProfiles()
	planner := uuid.New()
	profiles[planner] = AgentProfile{ID: planner, Name: "Architect", Role: "Staff engineer", Behaviour: AgentBehaviourPlans, Harness: "codex"}
	g := WorkflowGraph{
		Nodes: []WorkflowNode{
			{ID: "start", Type: WorkflowNodeStart, Label: "Start"},
			{ID: "plan", Type: WorkflowNodeAgent, Label: "Plan", ProfileID: &planner},
			{ID: "implement", Type: WorkflowNodeAgent, Label: "Implement", ProfileID: &implementer, Prompt: "Build it.\n\n{{plan}}"},
			{ID: "publish", Type: WorkflowNodePublish, Label: "Publish"},
			{ID: "done", Type: WorkflowNodeEnd, Label: "Done", Outcome: WorkflowEndDone},
			{ID: "failed", Type: WorkflowNodeEnd, Label: "Failed", Outcome: WorkflowEndFailed},
		},
		Edges: []WorkflowEdge{
			{ID: "start-plan", Source: "start", Target: "plan", Condition: WorkflowElse},
			{ID: "plan-implement", Source: "plan", Target: "implement", Condition: WorkflowAgentFinished},
			{ID: "plan-failed", Source: "plan", Target: "failed", Condition: WorkflowAgentFailed},
			{ID: "implement-publish", Source: "implement", Target: "publish", Condition: WorkflowAgentFinished},
			{ID: "implement-failed", Source: "implement", Target: "failed", Condition: WorkflowAgentFailed},
			{ID: "publish-done", Source: "publish", Target: "done", Condition: WorkflowPublished},
			{ID: "publish-failed", Source: "publish", Target: "failed", Condition: WorkflowPublishFailed},
		},
	}
	return g, profiles, planner
}

// The engine reads a profile's behaviour, never its role: any label works,
// and a label that used to mean "reviewer" changes nothing.
func TestBehaviourDecidesHowAStepRunsWhateverItsRole(t *testing.T) {
	implementer, reviewer, profiles := exampleProfiles()
	g := ReviewLoopWorkflowGraph(implementer, reviewer)
	relabelled := map[uuid.UUID]AgentProfile{}
	for id, p := range profiles {
		p.Role = "reviewer"
		if id == reviewer {
			p.Role = "Bug hunter"
		}
		relabelled[id] = p
	}
	require.Empty(t, ValidateStoredWorkflowGraph(g, relabelled))
	implement, _ := g.Node("implement")
	review, _ := g.Node("review")
	require.True(t, g.Iteration(implement, relabelled))
	require.False(t, g.Iteration(review, relabelled))
	require.True(t, WorkflowNodeWaits(review, relabelled))
	require.Contains(t, WorkflowConditions(review, relabelled), WorkflowReviewApproved)
	require.NotContains(t, WorkflowConditions(implement, relabelled), WorkflowReviewApproved)
}

func TestAPlanningStepStartsAWorkflowAndLeadsToAnAgentOrAnApproval(t *testing.T) {
	g, profiles, planner := planThenBuild(t)
	require.Empty(t, ValidateStoredWorkflowGraph(g, profiles), "a workflow may start with a plan")
	plan, _ := g.Node("plan")
	require.True(t, g.Iteration(plan, profiles), "a planning step runs in the worktree")
	require.False(t, WorkflowNodeWaits(plan, profiles))
	require.Equal(t, []string{WorkflowAgentFinished, WorkflowAgentFailed, WorkflowElse}, WorkflowConditions(plan, profiles))

	// A person may approve the plan before it is built.
	approved := g
	approved.Nodes = append(append([]WorkflowNode{}, g.Nodes...), WorkflowNode{ID: "ok", Type: WorkflowNodeApproval, Label: "Approve the plan"})
	approved.Edges = append(append([]WorkflowEdge{}, g.Edges...),
		WorkflowEdge{ID: "ok-yes", Source: "ok", Target: "implement", Condition: WorkflowApprovalApproved},
		WorkflowEdge{ID: "ok-no", Source: "ok", Target: "failed", Condition: WorkflowApprovalDenied})
	approved.Edges[1].Target = "ok"
	require.Empty(t, ValidateStoredWorkflowGraph(approved, profiles))

	// Nothing was changed, so a finished plan cannot go straight to
	// publishing, a check, a review or an end.
	reviewer := uuid.New()
	profiles[reviewer] = AgentProfile{ID: reviewer, Name: "Critic", Behaviour: AgentBehaviourReviews, Harness: "codex"}
	for _, target := range []string{"publish", "done", "review"} {
		bad := g
		bad.Nodes = append(append([]WorkflowNode{}, g.Nodes...), WorkflowNode{ID: "review", Type: WorkflowNodeAgent, Label: "Review", ProfileID: &reviewer})
		bad.Edges = append(append([]WorkflowEdge{}, g.Edges...),
			WorkflowEdge{ID: "review-ok", Source: "review", Target: "done", Condition: WorkflowElse},
			WorkflowEdge{ID: "implement-review", Source: "implement", Target: "review", Condition: WorkflowElse})
		bad.Edges[1].Target = target
		issues := ValidateStoredWorkflowGraph(bad, profiles)
		require.Contains(t, issueCodes(issues), "plan_target", target)
	}
	// Without a transition on "agent finished", the else transition is the
	// one a finished plan takes.
	fallback := g
	fallback.Edges = append([]WorkflowEdge{}, g.Edges...)
	fallback.Edges[1] = WorkflowEdge{ID: "plan-else", Source: "plan", Target: "publish", Condition: WorkflowElse}
	require.Contains(t, issueCodes(ValidateStoredWorkflowGraph(fallback, profiles)), "plan_target")
	// A failed planning step may end the workflow.
	_ = planner
}

func TestNormalizeAgentRole(t *testing.T) {
	for in, want := range map[string]string{"  Staff engineer ": "Staff engineer", "": "", "Rédactrice · docs": "Rédactrice · docs", strings.Repeat("r", 40): strings.Repeat("r", 40)} {
		got, ok := NormalizeAgentRole(in)
		require.True(t, ok, in)
		require.Equal(t, want, got)
	}
	for _, in := range []string{strings.Repeat("r", 41), "two\nlines", "tab\there", "bell\a", "hidden\u202eoverride", "zero\u200bwidth", "bad\xffutf8"} {
		_, ok := NormalizeAgentRole(in)
		require.False(t, ok, "%q", in)
	}
	require.True(t, ValidAgentBehaviour(AgentBehaviourPlans))
	require.False(t, ValidAgentBehaviour("implementer"))
	require.Equal(t, []string{"plans", "changes_code", "reviews"}, AgentBehaviours())
}

// The built-in graphs open left to right: every transition runs to the right
// with room for its label, only loops (back to the implementer, or a retry of
// the step itself) return, and no two cards touch.
func TestBuiltinWorkflowGraphsRunLeftToRight(t *testing.T) {
	implementer, reviewer, _ := exampleProfiles()
	width := func(n WorkflowNode) float64 {
		if n.Type == WorkflowNodeStart || n.Type == WorkflowNodeEnd {
			return workflowEndWidth
		}
		return workflowStepWidth
	}
	for name, g := range map[string]WorkflowGraph{
		"standard":    StandardWorkflowGraph(),
		"review loop": ReviewLoopWorkflowGraph(implementer, reviewer),
		"full cycle":  FullCycleWorkflowGraph(implementer, reviewer),
	} {
		t.Run(name, func(t *testing.T) {
			nodes := map[string]WorkflowNode{}
			for _, n := range g.Nodes {
				nodes[n.ID] = n
			}
			for _, e := range g.Edges {
				from, to := nodes[e.Source], nodes[e.Target]
				switch {
				case e.Source == e.Target:
				case e.Target == "implement" && e.Source != "start":
					require.Less(t, to.Position.X, from.Position.X, "%s loops back to the left", e.ID)
					require.Equal(t, from.Position.Y, to.Position.Y, "%s stays on the main path", e.ID)
				default:
					require.GreaterOrEqual(t, to.Position.X, from.Position.X+width(from)+100, "%s runs to the right", e.ID)
				}
			}
			for i, a := range g.Nodes {
				if a.Outcome == WorkflowEndFailed {
					require.Greater(t, a.Position.Y, 0.0, "the failed ending sits below the main path")
				} else {
					require.Zero(t, a.Position.Y, "%s is on the main path", a.ID)
				}
				for _, b := range g.Nodes[i+1:] {
					apart := a.Position.X+width(a)+40 <= b.Position.X || b.Position.X+width(b)+40 <= a.Position.X ||
						a.Position.Y+70 <= b.Position.Y || b.Position.Y+70 <= a.Position.Y
					require.True(t, apart, "%s and %s overlap", a.ID, b.ID)
				}
			}
		})
	}
}

// KUA-209: the ship approval is the person's go-ahead to merge: its approved
// transition leads to a done end (it merges) or to a merge step (that merges).
func TestShipApprovalIsTheApprovalBeforeDoneOrTheMerge(t *testing.T) {
	implementer, reviewer, profiles := exampleProfiles()
	loop := ReviewLoopWorkflowGraph(implementer, reviewer)
	ship, _ := loop.Node("ship")
	require.Equal(t, ShipMergesOnApproval, loop.ShipApproval(ship, profiles))
	full := FullCycleWorkflowGraph(implementer, reviewer)
	ship, _ = full.Node("ship")
	require.Equal(t, ShipMergesAtMergeStep, full.ShipApproval(ship, profiles))
	ci, _ := full.Node("ci")
	require.Empty(t, full.ShipApproval(ci, profiles), "only approvals")

	// An approval that leads to more work (a plan's go-ahead) is not one.
	plan := WorkflowGraph{
		Nodes: []WorkflowNode{{ID: "ok", Type: WorkflowNodeApproval, Label: "Plan ok?"}, {ID: "implement", Type: WorkflowNodeAgent, Label: "Implement", ProfileID: &implementer}, {ID: "failed", Type: WorkflowNodeEnd, Outcome: WorkflowEndFailed}},
		Edges: []WorkflowEdge{{ID: "a", Source: "ok", Target: "implement", Condition: WorkflowApprovalApproved}, {ID: "b", Source: "ok", Target: "failed", Condition: WorkflowElse}},
	}
	ok, _ := plan.Node("ok")
	require.Empty(t, plan.ShipApproval(ok, profiles))
	// Without an approved transition, its "else" decides.
	plan.Edges = []WorkflowEdge{{ID: "b", Source: "ok", Target: "done", Condition: WorkflowElse}}
	plan.Nodes = append(plan.Nodes, WorkflowNode{ID: "done", Type: WorkflowNodeEnd, Outcome: WorkflowEndDone})
	require.Equal(t, ShipMergesOnApproval, plan.ShipApproval(ok, profiles))
}

func TestStageAssistantsAndTheirOutgoingRoutes(t *testing.T) {
	builder, reviewer, profiles := exampleProfiles()
	g := FullCycleWorkflowGraph(builder, reviewer)
	for i := range g.Nodes {
		if g.Nodes[i].Type != WorkflowNodeAgent {
			g.Nodes[i].ProfileID = &builder
		}
	}
	g.Edges = append(g.Edges,
		WorkflowEdge{ID: "fix", Source: "ci", Target: "implement", Condition: "assistant"},
		WorkflowEdge{ID: "inspect", Source: "ci", Target: "review", Condition: "assistant"})
	require.Empty(t, ValidateStoredWorkflowGraph(g, profiles))

}
