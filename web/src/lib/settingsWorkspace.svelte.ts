// The workspace Settings is about. Pages under /settings/w/<id> act on the
// workspace their address names, which the picker in the rail's Workspace
// heading chooses, and not on the one open in the sidebar, so changing it leaves
// the rest of the app where it was. Elsewhere in Settings it is the one last
// picked there since Settings was entered (each entry from outside starts again
// from the sidebar's), and anywhere else the sidebar's.
import { page } from '$app/state';
import type { Schemas } from './api/client';
import { session } from './session.svelte';

/** The workspace last picked in the rail, kept while moving between Settings' pages. */
export const settingsPick = $state<{ id: string | null }>({ id: null });

/** The workspace in view in Settings, or null for one this person is not in. */
export function settingsWorkspace(): Schemas['Workspace'] | null {
	const id = page.params.ws;
	if (!id) return session.workspaces.find((w) => w.id === settingsPick.id) ?? session.workspace;
	return session.workspaces.find((w) => w.id === id) ?? null;
}

/**
 * The workspace a page of This Mila (Import and export) starts from, among
 * those it offers: the one its address names (?workspace=), else the one
 * Settings is about, else the first. Only a starting choice: each page has
 * its own.
 */
export function startingWorkspace(offered: Schemas['Workspace'][]): string {
	const want = [page.url.searchParams.get('workspace'), settingsWorkspace()?.id];
	return want.find((id) => id && offered.some((w) => w.id === id)) ?? offered[0]?.id ?? '';
}
