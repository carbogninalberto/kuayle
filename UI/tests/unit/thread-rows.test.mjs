import assert from 'node:assert/strict';
import test from 'node:test';
import {
	firstLine,
	shownRows,
	threadRoles,
	turnSummary,
	workTokens
} from '../../src/lib/features/assistant/thread-rows.ts';

// One line per event (KUA-286): what a turn's line says, how much it
// worked through, and which rows a filter keeps.
const at = (minute) => `2026-11-25T10:${String(minute).padStart(2, '0')}:00Z`;
const post = (seq, kind, body, extra = {}) => ({
	id: `message-${seq}`,
	task_id: 'task-1',
	seq,
	author_kind: 'member',
	author_role: 'implementer',
	author_user_id: null,
	author_member_id: 'member-implementer',
	run_id: 'run-1',
	to_roles: [],
	kind,
	body,
	data: {},
	reply_to: null,
	reject_reason: null,
	created_at: at(seq),
	...extra
});

test('a first line is the first line with text, trimmed and capped', () => {
	assert.equal(firstLine('\n\n  Search is added.  \nAnd covered.'), 'Search is added.');
	assert.equal(firstLine('**Done:** the `query` param'), 'Done: the query param');
	assert.equal(firstLine('# Summary\nAll good'), 'Summary');
	assert.equal(firstLine(''), '');
	assert.equal(firstLine(null), '');
	assert.equal(firstLine(undefined), '');
	assert.equal(firstLine('x'.repeat(300), 10), `${'x'.repeat(9)}…`);
});

test("a turn's summary is its run's final message, else what the turn last posted", () => {
	assert.equal(turnSummary({ summary: 'Renamed q to query.\n\nTests pass.' }, [post(1, 'say', 'Working on it')]), 'Renamed q to query.');
	// Running, the final message is not there yet: the newest post says it.
	assert.equal(turnSummary({ summary: null }, [post(1, 'say', 'First'), post(2, 'ask', 'Case-insensitive?\nOr not')]), 'Case-insensitive?');
	// A refused post is not what the turn said.
	assert.equal(
		turnSummary(undefined, [post(1, 'say', 'Pushed.'), post(2, 'verdict', 'I approve', { reject_reason: 'no' })]),
		'Pushed.'
	);
	assert.equal(turnSummary(undefined, []), '');
});

test('tokens are what the runs worked through: input and output, when reported', () => {
	assert.equal(workTokens([{ input_tokens: 315, output_tokens: 122, cache_read_tokens: 24448 }]), 437);
	assert.equal(workTokens([{ input_tokens: 10 }, { output_tokens: 5 }, {}]), 15);
	// Nothing reported is nothing to show, not zero.
	assert.equal(workTokens([{}, { cost_usd: 0.4 }]), undefined);
	assert.equal(workTokens([]), undefined);
	assert.equal(workTokens([{ input_tokens: 0, output_tokens: 0 }]), 0);
});

// Rows as the room and the timeline give them: who they concern and
// whether they are a decision.
const rows = [
	{ key: 'a', roles: ['implementer'], decision: false },
	{ key: 'b', roles: [], decision: false },
	{ key: 'c', roles: ['reviewer'], decision: true },
	{ key: 'd', roles: ['implementer', 'reviewer'], decision: true },
	{ key: 'e', roles: [], decision: true }
];
const keys = (list) => list.map((row) => row.key);
const roles = (row) => row.roles;
const decision = (row) => row.decision;

test('a filter keeps the rows of a role, the decisions, or both', () => {
	assert.deepEqual(keys(shownRows(rows, { role: '', decisions: false }, roles, decision)), ['a', 'b', 'c', 'd', 'e']);
	assert.deepEqual(keys(shownRows(rows, { role: 'implementer', decisions: false }, roles, decision)), ['a', 'd']);
	assert.deepEqual(keys(shownRows(rows, { role: '', decisions: true }, roles, decision)), ['c', 'd', 'e']);
	assert.deepEqual(keys(shownRows(rows, { role: 'reviewer', decisions: true }, roles, decision)), ['c', 'd']);
	assert.deepEqual(keys(shownRows(rows, { role: 'lead', decisions: false }, roles, decision)), []);
});

test('the roles to filter by are the ones that appear, in order, once each', () => {
	assert.deepEqual(threadRoles(rows, roles), ['implementer', 'reviewer']);
	assert.deepEqual(threadRoles([], roles), []);
});
