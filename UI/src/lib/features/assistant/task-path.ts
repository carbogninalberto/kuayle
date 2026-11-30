import type { AgentTask, TaskTransition } from '$lib/api/agent-tasks';
import type { TimelineStep } from './agent-timeline';

// The sidebar pairs attempts with their state changes and links to the transcript.

export interface PathStep {
	kind: 'step';
	/** The step's anchor in the agent view. */
	key: string;
	step: TimelineStep;
	wait?: { kind: 'other'; text: string };
	/** Why the task stopped here. */
	stopped?: string;
	/** A task without a workflow: the state changes of this attempt. */
	changes: { state: string; reason: string; at: string }[];
}

type Task = Pick<AgentTask, 'state' | 'reason' | 'generation'>;

type Changes = PathStep['changes'];

// Each attempt starts with the task being queued, so the nth "queued" opens
// the task's nth attempt (its generation). An attempt is paired with its
// changes by that number, never by position: one that failed before a run
// was recorded for it (no machine) has changes and no step.
function attemptChanges(transitions: TaskTransition[]): { from: number; changes: Changes }[] {
	const groups: { from: number; changes: Changes }[] = [];
	for (const change of [...transitions].sort((a, b) => a.sequence - b.sequence)) {
		if (change.to_state === 'queued' || !groups.length) groups.push({ from: Date.parse(change.created_at), changes: [] });
		groups.at(-1)!.changes.push({ state: change.to_state, reason: change.reason, at: change.created_at });
	}
	return groups;
}

// The generation of each attempt, oldest first. The one the task is on is
// the task's own; an earlier one is the attempt that was queued last before
// its run was recorded. Without the state changes they are counted back
// from the task's.
function attemptGenerations(steps: TimelineStep[], generation: number, groups: { from: number }[]): number[] {
	return steps.map((step, index) => {
		if (index === steps.length - 1) return Math.max(1, generation);
		const recorded = Date.parse(step.runs[0]?.created_at ?? step.startedAt);
		const queued = groups.findLastIndex((group) => group.from <= recorded);
		return queued >= 0 ? queued + 1 : Math.max(1, generation - (steps.length - 1 - index));
	});
}

export function taskPath(steps: TimelineStep[], { task, transitions = [] }: { task: Task; transitions?: TaskTransition[] }): PathStep[] {
	const groups = attemptChanges(transitions);
	const generations = attemptGenerations(steps, task.generation, groups);
	return steps.map((step, index) => ({
		kind: 'step',
		key: step.anchor,
		step: { ...step, visit: generations[index] },
		wait: step.current && (step.status === 'waiting' || ['awaiting_review', 'blocked', 'waiting_input'].includes(task.state))
			? { kind: 'other', text: task.reason } : undefined,
		stopped: index === steps.length - 1 && task.state === 'failed' ? task.reason || undefined : undefined,
		changes: groups[generations[index] - 1]?.changes ?? []
	}));
}

export function compactPath(entries: PathStep[]): PathStep[] {
	return entries.slice(-2);
}

/** How long a step took, rounded for a glance: seconds, minutes, then hours. */
export function pathDuration(ms: number): string {
	const seconds = Math.max(0, Math.round(ms / 1000));
	if (seconds < 60) return `${seconds}s`;
	const minutes = Math.floor(seconds / 60);
	if (minutes < 60) return `${minutes}m`;
	const hours = Math.floor(minutes / 60);
	if (hours < 24) return minutes % 60 ? `${hours}h ${minutes % 60}m` : `${hours}h`;
	return hours % 24 ? `${Math.floor(hours / 24)}d ${hours % 24}h` : `${Math.floor(hours / 24)}d`;
}

/** When an entry happened, short: the time today, the day as well before. */
export function pathTime(at: string, now: number, locale?: string): string {
	const date = new Date(at);
	const today = new Date(now);
	const sameDay =
		date.getFullYear() === today.getFullYear() && date.getMonth() === today.getMonth() && date.getDate() === today.getDate();
	return sameDay
		? date.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' })
		: date.toLocaleString(locale, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
}
