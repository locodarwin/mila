// The last place in each workspace on this device, so switching back to a
// workspace goes where the person was in it, and switching to one never
// keeps an address that belongs to another. Pure, apart from the storage
// (places.svelte.ts does the switching). Kept under a mila. key, so
// signing out forgets it with the rest (signout.ts).

export const PLACES_KEY = 'mila.places';

/** What a workspace holds, as a place asks it. */
export interface Holds {
	project(id: string): boolean;
	view(id: string): boolean;
	task(id: string): boolean;
	page(id: string): boolean;
}

/** An address as the app has it: its path and its query. */
export type Address = Pick<URL, 'pathname' | 'search'>;

/** The workspace's own lists: a place in any workspace. */
const LISTS = [
	'/',
	'/today',
	'/upcoming',
	'/browse',
	'/projects',
	'/wiki',
	'/reports',
	'/time',
	'/trash'
];

/** What an address shows, if it is a place in a workspace: never Settings or Help. */
export function placeOf(
	pathname: string
): { kind: 'list' } | { kind: 'project' | 'view'; id: string } | null {
	if (LISTS.includes(pathname)) return { kind: 'list' };
	const m = /^\/(projects|views)\/([^/]+)$/.exec(pathname);
	if (!m) return null;
	return { kind: m[1] === 'projects' ? 'project' : 'view', id: decodeURIComponent(m[2]!) };
}

/**
 * The place to remember for an address in a workspace: its path and query,
 * without what only a link carries (the workspace, a notification) and
 * without a task or page the workspace doesn't hold. Null for an address
 * that is no place, or a project or view of another workspace.
 */
export function placeFor(url: Address, holds: Holds): string | null {
	const place = placeOf(url.pathname);
	if (!place) return null;
	if (place.kind === 'project' && !holds.project(place.id)) return null;
	if (place.kind === 'view' && !holds.view(place.id)) return null;
	const query = new URLSearchParams(url.search);
	query.delete('ws');
	query.delete('n');
	const task = query.get('task');
	if (task !== null && !holds.task(task)) query.delete('task');
	const page = query.get('page');
	if (page !== null && !holds.page(page)) query.delete('page');
	const search = query.toString();
	return url.pathname + (search ? `?${search}` : '');
}

/**
 * Where switching to a workspace goes: the place remembered there, if what
 * it shows is still there; else the first project in the sidebar's order,
 * the first saved view, or the Inbox (Projects for a guest, who has none).
 */
export function landing(
	remembered: string | null | undefined,
	holds: Holds,
	first: { project?: string; view?: string },
	guest: boolean
): string {
	if (remembered) {
		const kept = placeFor(new URL(remembered, 'http://mila.invalid'), holds);
		// A guest has no Inbox to go back to.
		if (kept && !(guest && kept.split('?')[0] === '/')) return kept;
	}
	if (first.project) return `/projects/${first.project}`;
	if (first.view) return `/views/${first.view}`;
	return guest ? '/projects' : '/';
}

/**
 * Where a link's content is, when the workspace in view doesn't hold it:
 * the project or view the address shows, else the task it opens.
 */
export function missing(
	url: Address,
	holds: Holds
): { kind: 'project' | 'view' | 'task'; id: string } | null {
	const place = placeOf(url.pathname);
	if (place?.kind === 'project' && !holds.project(place.id)) return place;
	if (place?.kind === 'view' && !holds.view(place.id)) return place;
	const task = new URLSearchParams(url.search).get('task');
	if (task && !holds.task(task)) return { kind: 'task', id: task };
	return null;
}

function read(): Record<string, string> {
	try {
		const kept: unknown = JSON.parse(localStorage.getItem(PLACES_KEY) ?? '{}');
		return kept && typeof kept === 'object' && !Array.isArray(kept)
			? (kept as Record<string, string>)
			: {};
	} catch {
		return {};
	}
}

/** The place last remembered in a workspace on this device. */
export function rememberedIn(ws: string): string | null {
	const place = read()[ws];
	return typeof place === 'string' ? place : null;
}

/** Remembers a workspace's place on this device. */
export function remember(ws: string, place: string): void {
	const all = read();
	if (all[ws] === place) return;
	all[ws] = place;
	try {
		localStorage.setItem(PLACES_KEY, JSON.stringify(all));
	} catch {
		// Storage blocked: switching goes to the first project instead.
	}
}
