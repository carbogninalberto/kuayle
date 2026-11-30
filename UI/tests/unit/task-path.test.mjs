import assert from 'node:assert/strict';
import test from 'node:test';
import { attemptTimeline } from '../../src/lib/features/assistant/agent-timeline.ts';
import { compactPath, pathDuration, pathTime, taskPath } from '../../src/lib/features/assistant/task-path.ts';

const at = (minute) => `2026-11-01T10:${String(minute).padStart(2, '0')}:00Z`;
const task = (extra = {}) => ({
	id: 'task-1',
	state: 'awaiting_review',
	reason: 'Waiting for CI on the pull request',
	run_id: 'run-impl-2',
	provider: 'opencode',
	model: 'kimi-k2',
	generation: 3,
	updated_at: at(30),
	...extra
});

test('a task without a workflow is its attempts, each with its state changes', () => {
	const runs = [
		{ id: 'run-1', provider_id: 'claude-code', status: 'failed', created_at: at(1), started_at: at(2), completed_at: at(5) },
		{ id: 'run-2', provider_id: 'codex', status: 'failed', created_at: at(6), started_at: at(7), completed_at: at(8) },
		{ id: 'run-3', provider_id: 'codex', status: 'succeeded', created_at: at(9), started_at: at(10), completed_at: at(13) }
	];
	const change = (sequence, from_state, to_state, minute, reason = '') => ({
		sequence,
		task_id: 'task-1',
		from_state,
		to_state,
		reason,
		created_at: at(minute)
	});
	const transitions = [
		change(1, '', 'queued', 1, 'Created'),
		change(2, 'queued', 'running', 2),
		change(3, 'running', 'failed', 5, 'The build is broken'),
		change(4, 'failed', 'queued', 6, 'Retried'),
		change(5, 'queued', 'failed', 8, 'No machine'),
		change(6, 'failed', 'queued', 9, 'Retried'),
		change(7, 'queued', 'running', 10),
		change(8, 'running', 'awaiting_review', 13, 'Ready for review')
	];
	const t = task({ run_id: 'run-3', provider: 'codex', reason: 'Ready for review' });
	const entries = taskPath(attemptTimeline(t, runs), { task: t, transitions });
	assert.deepEqual(
		entries.map((entry) => [entry.step.harness, entry.step.visit, entry.step.status, entry.changes.map((c) => c.state)]),
		[
			['claude-code', 1, 'failed', ['queued', 'running', 'failed']],
			['codex', 2, 'failed', ['queued', 'failed']],
			['codex', 3, 'done', ['queued', 'running', 'awaiting_review']]
		]
	);
	assert.deepEqual(entries[0].changes[2], { state: 'failed', reason: 'The build is broken', at: at(5) });
	// The attempt is over and its task waits: it says what the task says.
	assert.deepEqual(entries.at(-1).wait, { kind: 'other', text: 'Ready for review' });
	assert.equal(entries[0].wait, undefined);
	assert.equal(entries.at(-1).next, undefined);
	// Compact is the last outcome and the attempt the task is on.
	assert.deepEqual(
		compactPath(entries).map((entry) => entry.key),
		['run-run-2', 'run-run-3']
	);
	// Older attempts that are not loaded leave the newest ones their changes.
	const recent = taskPath(attemptTimeline(t, runs.slice(1)), { task: t, transitions });
	assert.deepEqual(
		recent.map((entry) => [entry.step.visit, entry.changes.length]),
		[
			[2, 2],
			[3, 3]
		]
	);
	// A failed task stops at its last attempt, with the task's reason.
	const failed = task({ state: 'failed', run_id: 'run-2', reason: 'No machine' });
	const stopped = taskPath(attemptTimeline(failed, runs.slice(0, 2)), { task: failed, transitions: transitions.slice(0, 5) });
	assert.equal(stopped.at(-1).stopped, 'No machine');
});

test('durations and times are short enough to scan', () => {
	assert.deepEqual(
		[0, 42_000, 59_600, 60_000, 6 * 60_000 + 29_000, 3_600_000, 3_900_000, 26 * 3_600_000, 48 * 3_600_000].map(pathDuration),
		['0s', '42s', '1m', '1m', '6m', '1h', '1h 5m', '1d 2h', '2d']
	);
	// Today is a time; another day says which.
	const now = new Date(2026, 10, 1, 18, 0).getTime();
	const today = pathTime(new Date(2026, 10, 1, 9, 5).toISOString(), now, 'en-GB');
	const before = pathTime(new Date(2026, 9, 30, 9, 5).toISOString(), now, 'en-GB');
	assert.equal(today, '09:05');
	assert.match(before, /30 Oct/);
	assert.match(before, /09:05/);
});

test('an attempt that never got a run leaves the others their own changes and numbers', () => {
	const change = (sequence, from_state, to_state, minute, reason = '') => ({
		sequence,
		task_id: 'task-1',
		from_state,
		to_state,
		reason,
		created_at: at(minute)
	});
	// The second attempt failed before a machine ran it: it has no run row.
	const transitions = [
		change(1, '', 'queued', 1, 'Created'),
		change(2, 'queued', 'running', 2),
		change(3, 'running', 'failed', 5, 'The build is broken'),
		change(4, 'failed', 'queued', 6, 'Retried'),
		change(5, 'queued', 'failed', 8, 'No machine'),
		change(6, 'failed', 'queued', 9, 'Retried'),
		change(7, 'queued', 'running', 10),
		change(8, 'running', 'awaiting_review', 13, 'Ready for review')
	];
	const runs = [
		{ id: 'run-1', provider_id: 'claude-code', status: 'failed', created_at: at(1), started_at: at(2), completed_at: at(5) },
		{ id: 'run-3', provider_id: 'codex', status: 'succeeded', created_at: at(9), started_at: at(10), completed_at: at(13) }
	];
	const t = task({ run_id: 'run-3', provider: 'codex', reason: 'Ready for review' });
	const entries = taskPath(attemptTimeline(t, runs), { task: t, transitions });
	assert.deepEqual(
		entries.map((entry) => [entry.key, entry.step.visit, entry.changes.map((c) => c.state)]),
		[
			['run-run-1', 1, ['queued', 'running', 'failed']],
			['run-run-3', 3, ['queued', 'running', 'awaiting_review']]
		]
	);
	// The run the task is on may not be recorded yet: it is the task's attempt.
	const queued = task({ state: 'queued', run_id: 'run-4', generation: 4, updated_at: at(20) });
	const next = taskPath(attemptTimeline(queued, runs), {
		task: queued,
		transitions: [...transitions, change(9, 'awaiting_review', 'queued', 20, 'Follow-up')]
	});
	assert.deepEqual(
		next.map((entry) => [entry.step.visit, entry.changes.length]),
		[
			[1, 3],
			[3, 3],
			[4, 1]
		]
	);
});
