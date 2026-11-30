-- Workflows are pipelines only. Graph workflows (the state-machine editor,
-- including a workspace's edited copy of the built-in Standard workflow) are
-- removed. A task without a workflow runs the built-in Standard flow, as
-- before; pipelines are untouched.

CREATE TEMPORARY TABLE removed_graph_versions ON COMMIT DROP AS
SELECT v.id, v.workflow_id, v.version
FROM workflow_versions v
WHERE COALESCE(v.graph->>'kind', 'graph') <> 'pipeline';

-- A workflow with no pipeline version is deleted.
CREATE TEMPORARY TABLE removed_graph_workflows ON COMMIT DROP AS
SELECT w.id FROM workflows w
WHERE NOT EXISTS (
    SELECT 1 FROM workflow_versions v
    WHERE v.workflow_id = w.id AND COALESCE(v.graph->>'kind', 'graph') = 'pipeline');

-- A workflow saved as a pipeline and later as a graph keeps its pipeline
-- versions (tasks may run them) but its latest version is a graph, which
-- can start nothing: it is archived.
CREATE TEMPORARY TABLE archived_graph_workflows ON COMMIT DROP AS
SELECT w.id FROM workflows w
JOIN workflow_versions v ON v.workflow_id = w.id AND v.version = w.latest_version
WHERE COALESCE(v.graph->>'kind', 'graph') <> 'pipeline'
  AND w.id NOT IN (SELECT id FROM removed_graph_workflows);

-- A graph task its creator paused stays stopped: on the Standard flow a
-- pause cannot be resumed, so a paused task that would otherwise be picked
-- up again (queued, waiting for disk) or that is already blocked waits for a
-- retry, which continues it on the Standard flow. A pause still stopping
-- its agent (cancelling) keeps its mark, so the cleanup ends blocked, not
-- cancelled. Paused tasks waiting for a person (review, input) just wait.
CREATE TEMPORARY TABLE parked_graph_tasks ON COMMIT DROP AS
SELECT t.id, t.state AS from_state FROM agent_tasks t
WHERE t.workflow_version_id IN (SELECT id FROM removed_graph_versions)
  AND t.workflow_paused_at IS NOT NULL
  AND t.state IN ('queued', 'waiting_for_disk', 'blocked');

UPDATE agent_tasks t SET
    state = 'blocked',
    reason = 'Paused; its graph workflow was removed. Retry to continue on the Standard flow',
    updated_at = now()
WHERE t.id IN (SELECT id FROM parked_graph_tasks);

INSERT INTO agent_task_transitions (task_id, from_state, to_state, actor_id, reason, notification_pending)
SELECT p.id, p.from_state, 'blocked', NULL,
    'Paused; its graph workflow was removed. Retry to continue on the Standard flow', false
FROM parked_graph_tasks p WHERE p.from_state <> 'blocked';

-- Tasks that ran a graph keep their history (state, steps, transitions) but no
-- longer name its version. A task still in progress continues on the Standard
-- flow: its workflow cursor, budget, pause and wake are cleared, so the task
-- worker treats it like any task without a workflow (a running attempt
-- finishes and is published, awaiting_review waits for a person). A pause
-- requested after the current step is dropped: the Standard flow stops for a
-- person's review anyway.
UPDATE agent_tasks t SET
    workflow_version_id = NULL,
    workflow_node = NULL,
    workflow_status = NULL,
    workflow_wake_at = NULL,
    workflow_pause_request = NULL,
    workflow_paused_at = CASE WHEN t.state = 'cancelling' THEN t.workflow_paused_at END,
    workflow_held_since = NULL,
    workflow_budget_from = NULL,
    workflow_budget_extensions = 0,
    workflow_visits = '{}'::jsonb,
    workflow_iterations = 0,
    workflow_started_at = NULL,
    updated_at = now()
WHERE t.workflow_version_id IN (SELECT id FROM removed_graph_versions);

-- Automations that started tasks on a graph start them on the scope's
-- default (Standard or a pipeline default) instead; one pinned to a graph
-- version of a workflow that remains follows its latest pipeline.
UPDATE agent_automations a SET workflow_id = NULL, pinned_version = NULL
WHERE a.workflow_id IN (SELECT id FROM removed_graph_workflows UNION ALL SELECT id FROM archived_graph_workflows);

UPDATE agent_automations a SET pinned_version = NULL
WHERE (a.workflow_id, a.pinned_version) IN (SELECT workflow_id, version FROM removed_graph_versions);

-- Scopes that defaulted to an archived workflow run Standard.
DELETE FROM workflow_defaults WHERE workflow_id IN (SELECT id FROM archived_graph_workflows);

UPDATE workflows SET archived_at = now(), updated_at = now()
WHERE id IN (SELECT id FROM archived_graph_workflows);

-- Removing a workflow removes its versions and the scope defaults that chose
-- it (cascade); those scopes fall back to Standard.
DELETE FROM workflows WHERE id IN (SELECT id FROM removed_graph_workflows);
