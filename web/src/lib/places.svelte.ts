// Switching workspaces goes somewhere in the new one (places.ts), and a
// link to a project, view or task of another workspace the person is in
// switches to it rather than saying it isn't here.
import { goto } from '$app/navigation';
import { untrack } from 'svelte';
import { resolve } from '$app/paths';
import { page } from '$app/state';
import {
	landing,
	missing,
	placeFor,
	placeOf,
	remember,
	rememberedIn,
	type Address,
	type Holds
} from './places';
import { canOrganize } from './roles';
import { session } from './session.svelte';
import { engine } from './sync/engine.svelte';
import type { Replica } from './sync/replica.svelte';
import { toasts } from './toasts.svelte';

/** What a workspace's copy on this device holds. */
function holdsOf(replica: Replica | undefined): Holds {
	return {
		project: (id) => !!replica?.project(id),
		view: (id) => !!replica?.view(id),
		task: (id) => !!replica?.task(id),
		page: (id) => !!replica?.page(id)
	};
}

// While a switch is on its way to the new workspace's place, the address
// still shows the old one's: not a link to follow.
let moving = false;

/**
 * Remembers where the person is, if it is a place in the workspace in view.
 * Run from an effect: it reads the workspace's copy, so a place opened
 * before the copy has loaded is remembered once it has.
 */
export function notePlace(url: Address): void {
	const ws = session.workspace?.id;
	if (!ws || !engine.hasCopy(ws)) return;
	const place = placeFor(url, holdsOf(engine.replica(ws)));
	if (place) remember(ws, place);
}

/** Where switching to a workspace goes now. */
export function landingIn(ws: string): string {
	const replica = engine.replica(ws);
	const role = session.workspaces.find((w) => w.id === ws)?.role;
	const me = session.user?.id ?? '';
	return landing(
		rememberedIn(ws),
		holdsOf(replica),
		{ project: replica?.projects()[0]?.id, view: replica?.views(me)[0]?.id },
		!!role && !canOrganize(role)
	);
}

/**
 * Switches to a workspace and goes to its place: the last one there, or its
 * first. From Settings or Help, which belong to no workspace's content, it
 * stays where it is.
 */
export async function switchWorkspace(ws: string): Promise<void> {
	if (ws === session.workspace?.id) return;
	if (!placeOf(page.url.pathname)) return session.select(ws);
	const to = landingIn(ws);
	moving = true;
	try {
		session.select(ws);
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- a place of the workspace, made from resolved paths
		await goto(resolve('/(app)') + to.slice(1));
	} finally {
		moving = false;
	}
}

/**
 * When the address names a project, view or task the workspace in view
 * doesn't hold, and another of the person's workspaces does: switches to
 * that one, saying so. A task goes to its own project's page (or the
 * Inbox), so the page under it is never the old workspace's.
 */
export function followElsewhere(url: Address): void {
	const ws = session.workspace?.id;
	if (!ws || moving || /[?&]ws=/.test(url.search) || !engine.hasCopy(ws)) return;
	const want = missing(url, holdsOf(engine.replica(ws)));
	if (!want) return;
	for (const w of session.workspaces) {
		if (w.id === ws) continue;
		const replica = engine.replica(w.id);
		if (!replica || !holdsOf(replica)[want.kind](want.id)) continue;
		const project = want.kind === 'task' ? replica.task(want.id)?.projectId : undefined;
		untrack(() => {
			session.select(w.id);
			toasts.show(`Switched to ${w.name}`);
			if (want.kind !== 'task') return;
			const path = project ? resolve('/(app)/projects/[id]', { id: project }) : resolve('/(app)');
			moving = true;
			// eslint-disable-next-line svelte/no-navigation-without-resolve -- resolved, with a query
			void goto(`${path}?task=${encodeURIComponent(want.id)}`, { replaceState: true }).finally(
				() => (moving = false)
			);
		});
		return;
	}
}
