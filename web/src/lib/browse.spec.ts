import { describe, expect, it } from 'vitest';
import { tilesFor } from './browse';
import { inBrowse } from './ui.svelte';

describe('inBrowse', () => {
	it('covers Browse and every page it leads to', () => {
		for (const path of [
			'/browse',
			'/projects',
			'/projects/p1',
			'/views/v1',
			'/wiki',
			'/files',
			'/time',
			'/reports',
			'/trash'
		])
			expect(inBrowse(path), path).toBe(true);
	});

	it('leaves out the other tabs, Settings and Help', () => {
		for (const path of ['/', '/today', '/upcoming', '/settings', '/settings/w/w1/files', '/help'])
			expect(inBrowse(path), path).toBe(false);
	});
});

describe('tilesFor', () => {
	it('shows the four workspace pages', () => {
		expect(tilesFor([], false)).toEqual(['wiki', 'files', 'time', 'reports']);
	});

	it('leaves out what is hidden from the sidebar', () => {
		expect(tilesFor(['files', 'views'], false)).toEqual(['wiki', 'time', 'reports']);
		expect(tilesFor(['wiki', 'files', 'time', 'reports'], false)).toEqual([]);
	});

	it('gives a guest no workspace wiki', () => {
		expect(tilesFor(['time'], true)).toEqual(['files', 'reports']);
	});
});
