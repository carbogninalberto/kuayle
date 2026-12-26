import type { TaskMessage } from '$lib/api/agent-tasks';
import type { PipelineDefinition } from '$lib/api/workflows';
import { pipelineChecks, type CheckRow } from '../assistant/task-checks.ts';

export type ApprovalState = 'passed' | 'failed' | 'waiting' | 'unknown' | 'stale' |
	'changes_requested' | 'waived' | 'unconfigured' | 'none';

/** A short account of the evidence for this revision, never inferred from phase progress. */
export function approvalSummary(pipeline: PipelineDefinition, room: readonly TaskMessage[]) {
	const { head, rows } = pipelineChecks(pipeline, room, null, false);
	const ci = [...room].sort((a, b) => b.seq - a.seq).find((post) =>
		!post.reject_reason && post.author_kind === 'kuayle' && post.kind === 'fact' && post.data?.fact === 'ci_green'
	)?.data?.value as { head?: string; state?: string; failing?: unknown[] } | undefined;
	const currentCI = !!head && !!ci?.head && (head.startsWith(ci.head) || ci.head.startsWith(head));
	function state(row: CheckRow): ApprovalState {
		if (row.state === 'waived') return 'waived';
		if (row.note?.kind === 'old_verdict') return 'stale';
		if (row.note?.kind === 'no_verdict') return 'unknown';
		if (row.note?.kind === 'not_approved')
			return row.note.verdict === 'request_changes' ? 'changes_requested' : 'unknown';
		if (row.check.fact === 'ci_green' && currentCI && ci?.state === 'none') return 'none';
		return row.state === 'met' ? 'passed' : row.state === 'unmet' ? 'failed' : row.state;
	}
	function summary(fact: string): ApprovalState {
		const states = rows.filter((row) => row.check.fact === fact).map(state);
		if (!states.length) return 'unconfigured';
		return (['failed', 'changes_requested', 'stale', 'unknown', 'waiting', 'waived', 'none', 'passed'] as const)
			.find((candidate) => states.includes(candidate)) ?? 'unknown';
	}
	return {
		review: summary('verdict'),
		ci: summary('ci_green'),
		ciFailures: currentCI && ci?.state === 'failing' && Array.isArray(ci.failing)
			? ci.failing.filter((name): name is string => typeof name === 'string') : []
	};
}
