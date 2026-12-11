import { describe, expect, it } from 'vitest';
import { addableTo, tokensLine, workspacesLine } from './botList';

const place = (workspaceId: string, name: string, role: 'member' | 'guest' = 'member') => ({
	workspaceId,
	name,
	role
});
const ws = (id: string, role: 'owner' | 'admin' | 'member' | 'guest', isPersonal = false) => ({
	id,
	name: id,
	slug: id,
	role,
	isPersonal
});

describe('workspacesLine', () => {
	it('lists them, saying where it is a guest', () => {
		expect(workspacesLine({ workspaces: [] })).toBe('In no workspace yet');
		expect(workspacesLine({ workspaces: [place('a', 'Mila Development', 'guest')] })).toBe(
			'1 workspace: Mila Development (as a guest)'
		);
		expect(
			workspacesLine({
				workspaces: [place('a', 'Mila'), place('b', 'Cortex'), place('c', 'Verse')]
			})
		).toBe('3 workspaces: Mila, Cortex, Verse');
	});
});

describe('tokensLine', () => {
	it('counts', () => {
		expect(tokensLine({ tokens: 0 })).toBe('No tokens');
		expect(tokensLine({ tokens: 1 })).toBe('1 token');
		expect(tokensLine({ tokens: 2 })).toBe('2 tokens');
	});
});

describe('addableTo', () => {
	it('is the shared workspaces one may add people to, that it is not in', () => {
		const mine = [
			ws('personal', 'owner', true),
			ws('a', 'owner'),
			ws('b', 'admin'),
			ws('c', 'member'),
			ws('d', 'guest'),
			ws('e', 'owner')
		];
		expect(addableTo(mine, { workspaces: [place('e', 'e')] }).map((w) => w.id)).toEqual(['a', 'b']);
	});

	it('takes Personal too on this computer, where nobody else is', () => {
		const mine = [ws('personal', 'owner', true), ws('a', 'owner')];
		expect(addableTo(mine, { workspaces: [] }, true).map((w) => w.id)).toEqual(['personal', 'a']);
	});
});
