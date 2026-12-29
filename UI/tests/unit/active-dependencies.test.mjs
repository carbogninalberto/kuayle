import { test } from 'node:test';
import assert from 'node:assert/strict';
import { activeDependencies } from '../../src/lib/features/issues/active-dependencies.ts';

const open = { id: 'a', status: 'todo' };
const target = { id: 'b', status: 'in_progress' };
const done = { ...open, status_info: { category: 'completed' } };

test('both ends of a dependency clear on completion and come back on reopen', () => {
	const current = new Map([[open.id, done]]);
	assert.deepEqual(activeDependencies(target, [open], current), []);
	assert.deepEqual(activeDependencies(done, [target], current), []);
	current.set(open.id, open);
	assert.deepEqual(activeDependencies(target, [done], current), [open]);
	assert.deepEqual(activeDependencies(open, [target], current), [target]);
});

test('only active dependencies appear, including prerequisites outside the loaded page', () => {
	const reopened = { id: 'c', status: 'done', status_info: { category: 'started' } };
	const links = [done, reopened, { status: 'done' }, { status: 'cancelled' }, { status_info: { category: 'cancelled' } }];
	assert.deepEqual(activeDependencies(target, links, new Map()), [reopened]);
	assert.equal(links.length, 5);
	assert.deepEqual(activeDependencies(target, undefined, new Map()), []);
});
