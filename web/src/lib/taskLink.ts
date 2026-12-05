// The open task lives in the URL (?task=<id>), so back closes it and a link
// opens it.
import { goto } from '$app/navigation';
import { page } from '$app/state';

export function openTask(id: string | null) {
	const u = new URL(page.url.href);
	if (id) u.searchParams.set('task', id);
	else u.searchParams.delete('task');
	// eslint-disable-next-line svelte/no-navigation-without-resolve -- same page, new query
	return goto(u, { reset: false });
}

/**
 * How long a click on the open task waits before closing it, and how soon
 * after opening one a click on it again is the same double click: either
 * way a double click leaves the task open, never closing and opening it.
 */
export const DOUBLE_CLICK_MS = 300;
let closing: { id: string; timer: ReturnType<typeof setTimeout> } | null = null;
let opened = { id: '', at: 0 };

function stopClosing() {
	if (closing) clearTimeout(closing.timer);
	closing = null;
}

/**
 * A click on a task in a list, board, table, timeline or calendar: opens it,
 * or closes it when it is the one open, as Escape would. A click from the
 * keys (Enter or Space on a button) closes at once; a pointer's waits for a
 * second click of a double click.
 */
export function clickTask(id: string, e?: MouseEvent): Promise<void> | void {
	const open = page.url.searchParams.get('task');
	if (open !== id) {
		stopClosing();
		opened = { id, at: performance.now() };
		return openTask(id);
	}
	// The second click of a double click: the task stays open.
	if (closing?.id === id) return stopClosing();
	if (opened.id === id && performance.now() - opened.at < DOUBLE_CLICK_MS) return;
	if (e?.type === 'click' && e.detail === 0) return openTask(null);
	stopClosing();
	closing = {
		id,
		timer: setTimeout(() => {
			closing = null;
			if (page.url.searchParams.get('task') === id) void openTask(null);
		}, DOUBLE_CLICK_MS)
	};
}
