// Copying single tasks and pages to another workspace: the menus' item
// that opens Settings, Import and export, Copy between your workspaces,
// with them chosen. Small, since the menus load it.
import { resolve } from '$app/paths';
import { canOrganize } from './roles';
import { session } from './session.svelte';

/** Whether the person can copy out of a workspace: a member of it and of another, not a guest. */
export function canCopyFrom(ws: string): boolean {
	const here = session.workspaces.find((w) => w.id === ws);
	return (
		!!here &&
		canOrganize(here.role) &&
		session.workspaces.some((w) => w.id !== ws && canOrganize(w.role))
	);
}

/** The Copy screen's address, with single tasks or pages of a workspace chosen. */
export function copyHref(from: string, what: { tasks?: string[]; pages?: string[] } = {}): string {
	const q = new URLSearchParams({ from });
	if (what.tasks?.length) q.set('tasks', what.tasks.join(','));
	if (what.pages?.length) q.set('pages', what.pages.join(','));
	return `${resolve('/(app)/settings/data/copy')}?${q}`;
}

export const COPY_LABEL = 'Copy or move to workspace…';
