import assert from 'node:assert/strict';
import test from 'node:test';
import { approvalSummary } from '../../src/lib/features/workflows/workflow-approval.ts';

const head = 'abc1234def5678';
const old = '0011223344556';
const pipeline = { kind: 'pipeline', roster: [], phases: [
	{ id: 'review', label: 'Review', owner: 'writer', checks: [{ id: 'reviewer', fact: 'verdict', role: 'reviewer', required: true }] },
	{ id: 'ci', label: 'Checks', owner: 'kuayle', checks: [{ id: 'ci', fact: 'ci_green', required: true }] },
	{ id: 'approval', label: 'Approval', owner: 'human' }
] };
const fact = (seq, name, value, body = '') => ({ seq, author_kind: 'kuayle', kind: 'fact', body, data: { fact: name, value } });
const verdict = (seq, commit = head, value = 'approve') => ({ seq, author_kind: 'member', author_role: 'reviewer', kind: 'verdict', data: { commit, verdict: value } });
const room = (state = 'passing', commit = head) => [fact(1, 'pr_exists', true), fact(2, 'head_sha', head), verdict(3), fact(4, 'ci_green', { head: commit, state, failing: state === 'failing' ? ['Unit tests'] : [] })];

test('approval reports recorded review and CI for the current revision', () => {
	assert.deepEqual(approvalSummary(pipeline, room()), { review: 'passed', ci: 'passed', ciFailures: [] });
	assert.deepEqual(approvalSummary(pipeline, []), { review: 'unknown', ci: 'unknown', ciFailures: [] });
});

test('an earlier review or CI result never appears as a current pass', () => {
	const changed = [...room(), fact(5, 'head_sha', old)];
	assert.deepEqual(approvalSummary(pipeline, changed), { review: 'stale', ci: 'unknown', ciFailures: [] });
});

test('failing and pending checks have distinct human approval states', () => {
	assert.deepEqual(approvalSummary(pipeline, room('failing')), { review: 'passed', ci: 'failed', ciFailures: ['Unit tests'] });
	assert.equal(approvalSummary(pipeline, room('pending')).ci, 'waiting');
	assert.equal(approvalSummary(pipeline, [...room(), verdict(5, head, 'request_changes')]).review, 'changes_requested');
	assert.deepEqual(approvalSummary(pipeline, room('failing', old)).ciFailures, []);
});

test('unconfigured, missing, absent and waived checks are not described as passed', () => {
	assert.deepEqual(approvalSummary({ ...pipeline, phases: [] }, []), { review: 'unconfigured', ci: 'unconfigured', ciFailures: [] });
	assert.equal(approvalSummary(pipeline, room().filter((m) => m.kind !== 'verdict')).review, 'unknown');
	assert.equal(approvalSummary(pipeline, room('none')).ci, 'none');
	const waived = [...room('failing'), { seq: 5, author_kind: 'human', kind: 'waiver', data: { check: 'ci' } }];
	assert.equal(approvalSummary(pipeline, waived).ci, 'waived');
});

test('every configured review must pass, and rejected evidence is ignored', () => {
	const multiple = { ...pipeline, phases: [{ ...pipeline.phases[0], checks: [...pipeline.phases[0].checks, { id: 'security', fact: 'verdict', role: 'security' }] }, pipeline.phases[1]] };
	assert.equal(approvalSummary(multiple, room()).review, 'unknown');
	assert.equal(approvalSummary(pipeline, room().map((m) => m.kind === 'verdict' ? { ...m, reject_reason: 'Rejected' } : m)).review, 'unknown');
});
