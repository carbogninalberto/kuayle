import assert from 'node:assert/strict';
import test from 'node:test';
import {
	attemptTimeline,
	openStep,
	stepDuration
} from '../../src/lib/features/assistant/agent-timeline.ts';
import { finalMessage, groupSession, parseAgentSession } from '../../src/lib/features/assistant/agent-transcript.ts';

const at = (minute) => `2026-11-01T10:${String(minute).padStart(2, '0')}:00Z`;
const task = (extra = {}) => ({
	id: 'task-1',
	state: 'running',
	run_id: 'run-impl-2',
	provider: 'opencode',
	model: 'kimi-k2',
	generation: 3,
	updated_at: at(30),
	...extra
});

test('an attempt carries what its harness reported it spent, and its final message', () => {
	const runs = [
		{
			id: 'run-1',
			provider_id: 'codex',
			status: 'succeeded',
			created_at: at(1),
			completed_at: at(5),
			input_tokens: 315,
			output_tokens: 122,
			cache_read_tokens: 24448,
			summary: 'Search is added.\n\nTests pass.'
		},
		{ id: 'run-2', provider_id: 'claude-code', status: 'succeeded', created_at: at(6), completed_at: at(9), cost_usd: 0.42 }
	];
	const [first, second] = attemptTimeline(task({ run_id: 'run-2', provider: 'claude-code', model: '' }), runs);
	assert.deepEqual(
		[first.runs[0].input_tokens, first.runs[0].output_tokens, first.runs[0].cache_read_tokens, first.runs[0].cost_usd],
		[315, 122, 24448, undefined]
	);
	assert.equal(second.runs[0].cost_usd, 0.42);
	// Its final message gives the attempt's line its summary.
	assert.equal(first.runs[0].summary, 'Search is added.\n\nTests pass.');
	assert.equal(second.runs[0].summary, undefined);
});

test('a task without a workflow is one step per attempt, oldest first', () => {
	const runs = [
		{ id: 'run-2', provider_id: 'codex', model: 'gpt-5', status: 'running', created_at: at(9), started_at: at(10) },
		{
			id: 'run-1',
			provider_id: 'claude-code',
			model: '',
			status: 'failed',
			created_at: at(1),
			started_at: at(2),
			completed_at: at(5)
		}
	];
	const steps = attemptTimeline(task({ run_id: 'run-2', provider: 'codex', model: 'gpt-5' }), runs);
	assert.deepEqual(
		steps.map((s) => [s.anchor, s.harness, s.model ?? '', s.status, s.current, s.runs.map((r) => r.id)]),
		[
			['run-run-1', 'claude-code', '', 'failed', false, ['run-1']],
			['run-run-2', 'codex', 'gpt-5', 'running', true, ['run-2']]
		]
	);
	assert.equal(steps[0].startedAt, at(2));
	assert.equal(steps[0].finishedAt, at(5));
	assert.equal(openStep(steps), 'run-run-2');

	// Before its run exists the task is still one step, never an empty timeline.
	const queued = attemptTimeline(task({ state: 'queued', run_id: 'run-9', provider: 'codex', model: '' }), []);
	assert.equal(queued.length, 1);
	assert.deepEqual([queued[0].anchor, queued[0].harness, queued[0].status, queued[0].runs[0].id], [
		'run-run-9',
		'codex',
		'waiting',
		'run-9'
	]);
	assert.equal(stepDuration(queued[0], Date.parse(at(50))), undefined);
	// A finished task's last attempt takes the task's end, an older one left
	// unfinished reads as stopped.
	const finished = attemptTimeline(task({ state: 'awaiting_review', run_id: 'run-2' }), [
		{ ...runs[0], status: 'succeeded', completed_at: at(20) },
		{ ...runs[1], status: 'running', completed_at: undefined }
	]);
	assert.deepEqual(
		finished.map((s) => s.status),
		['stopped', 'done']
	);
});

test('a step’s duration runs to its end, or to now while it is going', () => {
	const plan = { startedAt: at(1), finishedAt: at(5), status: 'done' };
	const current = { startedAt: at(18), status: 'running' };
	assert.equal(stepDuration(plan, Date.parse(at(50))), 4 * 60_000);
	assert.equal(stepDuration(current, Date.parse(at(20))), 2 * 60_000);
	assert.equal(stepDuration({ ...current, status: 'waiting' }, Date.parse(at(20))), undefined);
});

test('the final message of a finished run is told apart from its trace', () => {
	let id = 0;
	const chunk = (value) => ({ id: ++id, stream: 'stdout', content: JSON.stringify(value) + '\n', created_at: at(0) });
	const text = (value) => ({ type: 'assistant', message: { content: [{ type: 'text', text: value }] } });
	const tool = {
		type: 'assistant',
		message: { content: [{ type: 'tool_use', id: 't1', name: 'Bash', input: { command: 'ls' } }] }
	};
	const blocks = (...lines) => groupSession(parseAgentSession(lines.map(chunk)));
	const done = blocks(text('Looking.'), tool, text('**Done.**'), { type: 'result', subtype: 'success', duration_ms: 9 });
	const final = finalMessage(done);
	assert.equal(final?.text, '**Done.**');
	assert.ok(done.some((block) => block.key === final.key));
	// Work after the last message means there is no final one yet.
	assert.equal(finalMessage(blocks(text('Looking.'), tool)), undefined);
	assert.equal(finalMessage([]), undefined);
});
