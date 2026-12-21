import { describe, expect, it } from 'vitest';
import { landing, missing, placeFor, placeOf, type Holds } from './places';

const holds = (ids: string[]): Holds => {
	const has = (id: string) => ids.includes(id);
	return { project: has, view: has, task: has, page: has };
};
const here = holds(['p1', 'p2', 'v1', 't1', 'pg1']);
const at = (address: string) => new URL(address, 'https://mila.example.com');

describe('places', () => {
	it('counts a workspace’s content as a place, and Settings and Help as none', () => {
		for (const path of [
			'/',
			'/today',
			'/upcoming',
			'/browse',
			'/projects',
			'/wiki',
			'/reports',
			'/time',
			'/trash'
		])
			expect(placeOf(path), path).toEqual({ kind: 'list' });
		expect(placeOf('/projects/p1')).toEqual({ kind: 'project', id: 'p1' });
		expect(placeOf('/views/v1')).toEqual({ kind: 'view', id: 'v1' });
		for (const path of ['/settings', '/settings/profile', '/help', '/help/quick-add', '/api/docs'])
			expect(placeOf(path), path).toBeNull();
	});

	it('remembers a place with its query, only what the workspace holds', () => {
		expect(placeFor(at('/projects/p1?tab=wiki&page=pg1'), here)).toBe(
			'/projects/p1?tab=wiki&page=pg1'
		);
		expect(placeFor(at('/today?task=t1'), here)).toBe('/today?task=t1');
		// A task or page of somewhere else goes; a link's workspace and notification too.
		expect(placeFor(at('/today?task=t9'), here)).toBe('/today');
		expect(placeFor(at('/wiki?page=pg9'), here)).toBe('/wiki');
		expect(placeFor(at('/upcoming?ws=w1&n=n1&task=t1'), here)).toBe('/upcoming?task=t1');
		// Another workspace's project or view is no place here.
		expect(placeFor(at('/projects/p9'), here)).toBeNull();
		expect(placeFor(at('/views/v9'), here)).toBeNull();
		expect(placeFor(at('/settings/profile'), here)).toBeNull();
	});

	it('lands on the place remembered, else the first project, view or Inbox', () => {
		const first = { project: 'p2', view: 'v1' };
		expect(landing('/projects/p1?tab=wiki', here, first, false)).toBe('/projects/p1?tab=wiki');
		expect(landing('/today?task=t1', here, first, false)).toBe('/today?task=t1');
		// What it showed has gone: a task leaves the place as it was, a project the place.
		expect(landing('/today?task=t9', here, first, false)).toBe('/today');
		expect(landing('/projects/p9', here, first, false)).toBe('/projects/p2');
		expect(landing(null, here, first, false)).toBe('/projects/p2');
		expect(landing(null, here, { view: 'v1' }, false)).toBe('/views/v1');
		expect(landing(null, here, {}, false)).toBe('/');
		// A guest has no Inbox.
		expect(landing(null, here, {}, true)).toBe('/projects');
		expect(landing('/', here, first, true)).toBe('/projects/p2');
		expect(landing('/?task=t1', here, {}, true)).toBe('/projects');
	});

	it('says what a link wants that the workspace in view lacks', () => {
		expect(missing(at('/projects/p9'), here)).toEqual({ kind: 'project', id: 'p9' });
		expect(missing(at('/views/v9?task=t1'), here)).toEqual({ kind: 'view', id: 'v9' });
		expect(missing(at('/projects/p1?task=t9'), here)).toEqual({ kind: 'task', id: 't9' });
		expect(missing(at('/settings?task=t9'), here)).toEqual({ kind: 'task', id: 't9' });
		expect(missing(at('/projects/p1?task=t1'), here)).toBeNull();
		expect(missing(at('/settings/profile'), here)).toBeNull();
	});
});
