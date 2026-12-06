import type { WorkflowStepRun } from '$lib/api/workflows';
import type { AgentTask } from '$lib/api/agent-tasks';
import type { AgentRun, RunUsage } from '$lib/types/dev-machine';

// Standard and review tasks show one timeline entry per attempt.

export type StepStatus = 'running' | 'waiting' | 'done' | 'changes' | 'failed' | 'stopped';

export interface TimelineStep {
	/** Stable across reloads; also the section's element id, for links to it. */
	anchor: string;
	harness?: string;
	model?: string;
	status: StepStatus;
	visit: number;
	/** The step the task is on. */
	current: boolean;
	startedAt: string;
	finishedAt?: string;
	runs: [WorkflowStepRun];
}

type Task = Pick<AgentTask, 'id' | 'state' | 'run_id' | 'provider' | 'model' | 'updated_at'>;
// The status of the step the task is on, from the task's own state.
function liveStatus(state: string): StepStatus {
	switch (state) {
		case 'failed':
			return 'failed';
		case 'cancelled':
			return 'stopped';
		case 'completed':
			return 'done';
		case 'queued':
		case 'waiting_input':
		case 'waiting_for_disk':
		case 'blocked':
			return 'waiting';
		case 'awaiting_review':
			return 'waiting';
	}
	return 'running';
}

function runStatus(status: string): StepStatus | undefined {
	switch (status) {
		case 'succeeded':
			return 'done';
		case 'failed':
		case 'timeout':
			return 'failed';
		case 'cancelled':
			return 'stopped';
	}
	return undefined;
}

type Attempt = Pick<AgentRun, 'id' | 'provider_id' | 'status' | 'created_at' | 'started_at' | 'completed_at' | 'summary'> & RunUsage & {
	model?: string;
	result?: { replies_unknown?: boolean } | null;
};

/** A task without a workflow: one step per attempt, oldest first. */
export function attemptTimeline(task: Task, attempts: Attempt[]): TimelineStep[] {
	const runs: WorkflowStepRun[] = attempts
		.map((run) => ({
			id: run.id,
			task_id: task.id,
			provider: run.provider_id,
			model: run.model ?? '',
			status: run.status,
			replies_unknown: run.result?.replies_unknown || undefined,
			summary: run.summary,
			input_tokens: run.input_tokens,
			output_tokens: run.output_tokens,
			cache_read_tokens: run.cache_read_tokens,
			cache_write_tokens: run.cache_write_tokens,
			cost_usd: run.cost_usd,
			created_at: run.created_at,
			started_at: run.started_at,
			completed_at: run.completed_at
		}))
		.sort((a, b) => Date.parse(a.created_at) - Date.parse(b.created_at) || a.id.localeCompare(b.id));
	// The attempt the task is on may not have its run yet.
	if (!runs.some((run) => run.id === task.run_id))
		runs.push({
			id: task.run_id,
			task_id: task.id,
			provider: task.provider,
			model: task.model,
			status: 'queued',
			created_at: task.updated_at
		});
	return runs.map((run) => {
		const current = run.id === task.run_id;
		const ended = runStatus(run.status);
		return {
			anchor: `run-${run.id}`,
			harness: run.provider,
			model: run.model || undefined,
			status: ended ?? (current ? liveStatus(task.state) : 'stopped'),
			visit: 1,
			current,
			startedAt: run.started_at ?? run.created_at,
			finishedAt: run.completed_at ?? undefined,
			runs: [run]
		};
	});
}

/**
 * The step that starts open: the agent working now, otherwise the last agent
 * that worked, so the view never opens on closed rows only.
 */
export function openStep(steps: TimelineStep[]): string | undefined {
	return (steps.find((step) => step.current && step.status === 'running') ?? steps.at(-1))?.anchor;
}

/** Elapsed time for a recorded attempt or pipeline turn. */
export function stepDuration(
	step: Pick<TimelineStep, 'startedAt' | 'finishedAt' | 'status'>,
	now: number
) {
	const end = step.finishedAt ? Date.parse(step.finishedAt) : step.status === 'running' ? now : NaN;
	const ms = end - Date.parse(step.startedAt);
	return Number.isFinite(ms) && ms >= 0 ? ms : undefined;
}
