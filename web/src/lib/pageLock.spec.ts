import { describe, expect, it } from 'vitest';
import { isLocked, lockedUnder, lockReason } from './pageLock';
import type { Page } from './sync/entities';

const page = (id: string, parentId: string | null, extra: Partial<Page> = {}): Page => ({
	id,
	projectId: null,
	parentId,
	title: id,
	body: '',
	sortKey: 'a0',
	deletedAt: null,
	lockedBy: null,
	lockedAt: null,
	...extra
});

const locked = { lockedBy: 'u1', lockedAt: '2026-12-05T10:00:00Z' };

describe('locked pages', () => {
	const pages = [
		page('main', null),
		page('plan', 'main'),
		page('beds', 'plan'),
		page('raised', 'beds', { ...locked, title: 'Raised beds' }),
		page('other', 'main', locked),
		page('gone', 'other', { ...locked, deletedAt: '2026-12-01T00:00:00Z' })
	];

	it('says whether a page is locked', () => {
		expect(isLocked(pages[3])).toBe(true);
		expect(isLocked(pages[1])).toBe(false);
		expect(isLocked(undefined)).toBe(false);
	});

	it('finds a locked page anywhere under one, but not in the trash', () => {
		expect(lockedUnder(pages, 'plan')?.id).toBe('raised');
		expect(lockedUnder(pages, 'beds')?.id).toBe('raised');
		expect(lockedUnder(pages, 'raised')).toBeNull();
		expect(
			lockedUnder([page('a', null), page('b', 'a', { deletedAt: 'x', ...locked })], 'a')
		).toBeNull();
	});

	it('gives the reason a page cannot be renamed, moved or deleted', () => {
		expect(lockReason(pages, 'other', 'rename')).toBe(
			'This page is locked. Unlock it to rename it.'
		);
		expect(lockReason(pages, 'plan', 'rename')).toBeNull();
		expect(lockReason(pages, 'plan', 'delete')).toBe(
			'The page "Raised beds" under this one is locked. Unlock it to delete this page.'
		);
		expect(lockReason(pages, 'beds', 'move')).toBe(
			'The page "Raised beds" under this one is locked. Unlock it to move this page.'
		);
		expect(lockReason(pages, 'raised', 'move')).toBe('This page is locked. Unlock it to move it.');
	});

	it('goes no further than the pages there are, whatever their shape', () => {
		const loop = [page('a', 'b'), page('b', 'a')];
		expect(lockedUnder(loop, 'a')).toBeNull();
	});
});
