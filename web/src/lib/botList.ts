// The words Settings, Bots shows about a bot, and where one may be added.
import type { Schemas } from './api/client';

type Bot = Schemas['Bot'];
type Workspace = Schemas['Workspace'];

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

/** Its workspaces, as "3 workspaces: A, B, C", saying where it is a guest. */
export function workspacesLine(bot: Pick<Bot, 'workspaces'>): string {
	const list = bot.workspaces;
	if (!list.length) return 'In no workspace yet';
	const names = list.map((w) => (w.role === 'guest' ? `${w.name} (as a guest)` : w.name));
	return `${plural(list.length, 'workspace')}: ${names.join(', ')}`;
}

/** How many tokens it has. */
export const tokensLine = (bot: Pick<Bot, 'tokens'>): string =>
	bot.tokens ? plural(bot.tokens, 'token') : 'No tokens';

/**
 * The workspaces someone may add a bot to: shared ones where they may add
 * people (owners and admins), that it is not in already. On this computer
 * (`local`), where nobody else is, Personal too.
 */
export function addableTo(
	workspaces: Workspace[],
	bot: Pick<Bot, 'workspaces'>,
	local = false
): Workspace[] {
	const inside = new Set(bot.workspaces.map((w) => w.workspaceId));
	return workspaces.filter(
		(w) =>
			(local || !w.isPersonal) && (w.role === 'owner' || w.role === 'admin') && !inside.has(w.id)
	);
}
