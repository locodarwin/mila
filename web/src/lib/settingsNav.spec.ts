import { describe, expect, it } from 'vitest';
import { settingsNav } from './settingsNav';

const workspace = {
	id: 'w1',
	name: 'Garden',
	slug: 'garden',
	role: 'owner' as const,
	isPersonal: false
};

const labels = (local: boolean, instanceAdmin = true) =>
	settingsNav({ workspace, local, instanceAdmin }).flatMap((g) => g.items.map((i) => i.label));

describe('settingsNav', () => {
	it('offers tokens and bots on this computer, for an agent working there', () => {
		const here = labels(true);
		for (const label of ['Security', 'API tokens', 'Bots', 'Import and export'])
			expect(here).toContain(label);
	});

	it('leaves out on this computer what needs other people, email or an admin', () => {
		const here = labels(true);
		for (const label of ['Webhooks', 'Calendar feeds', 'Email to task', 'Admin'])
			expect(here).not.toContain(label);
		// On a server, all of it, for an owner who is an instance admin.
		const server = labels(false);
		for (const label of ['Webhooks', 'Calendar feeds', 'Email to task', 'Admin', 'API tokens'])
			expect(server).toContain(label);
	});
});
