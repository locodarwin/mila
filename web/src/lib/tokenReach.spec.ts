import { describe, expect, it } from 'vitest';
import { reachBody, reachOf } from './tokenReach';

const names: Record<string, string> = {
	a: 'Mila Development',
	b: 'Cortex Development',
	c: 'Verse'
};
const nameOf = (id: string) => names[id] ?? 'A workspace you left';

describe('reachOf', () => {
	it('says all, for a person and for a bot', () => {
		expect(reachOf(undefined, nameOf)).toEqual({ text: 'All your workspaces', title: '' });
		expect(reachOf(undefined, nameOf, 'its')).toEqual({ text: 'All its workspaces', title: '' });
	});
	it('names one', () => {
		expect(reachOf(['a'], nameOf)).toEqual({ text: 'Mila Development', title: '' });
	});
	it('counts several, their names on hover in order', () => {
		expect(reachOf(['a', 'b', 'c'], nameOf)).toEqual({
			text: '3 workspaces',
			title: 'Cortex Development, Mila Development, Verse'
		});
	});
	it('says none when every one it reached is gone', () => {
		expect(reachOf([], nameOf).text).toBe('No workspace');
	});
	it('names a workspace left', () => {
		expect(reachOf(['x', 'a'], nameOf).title).toBe('A workspace you left, Mila Development');
	});
});

describe('reachBody', () => {
	it('sends all as an empty list', () => {
		expect(reachBody(null)).toEqual([]);
		expect(reachBody(['a'])).toEqual(['a']);
	});
});
