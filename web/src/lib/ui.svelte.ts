import { untrack } from 'svelte';

// Which overlay is open: quick add, the command palette, or the shortcut
// help. One at a time.
class UI {
	overlay = $state<null | 'quickadd' | 'palette' | 'help'>(null);
	/** A task whose Log time form should open, asked for from the palette. */
	logTime = $state<string | null>(null);

	open(which: 'quickadd' | 'palette' | 'help') {
		this.overlay = which;
	}

	close() {
		this.overlay = null;
	}
}

export const ui = new UI();

/** True when a key press belongs to whatever the person is typing in. */
export function typing(e: KeyboardEvent): boolean {
	const t = e.target as HTMLElement | null;
	return Boolean(t?.closest('input, textarea, select, [contenteditable="true"]'));
}

// What the phone's frame shows around a page: the add-a-task button, the
// running timer and the tab bar (the app layout draws them). A page with no
// use for the add button says so while it is shown, and a page that needs the
// whole screen (an open file, say) asks for it; each call returns what puts it
// back, so `$effect(() => withoutFab())` holds it while the component lives.
// Counted, so two parts asking at once both have to let go, and untracked, so
// an effect that asks doesn't run again on its own change. Only a phone
// (max-width: 720px) reads them; a wider window draws as it always did. Kept
// here, in a module every page loads, so the lazy parts that ask cost no chunk.
let fabOff = $state(0);
let wholeScreen = $state(0);

export const phoneChrome = {
	/** Whether the add-a-task button shows. */
	get fab() {
		return fabOff === 0 && wholeScreen === 0;
	},
	/** Whether a page has the whole screen: no top bar, timer, add button or tabs. */
	get immersive() {
		return wholeScreen > 0;
	}
};

/** Counts one ask on a counter, and returns what takes it back, once. */
function hold(add: (n: number) => void): () => void {
	untrack(() => add(1));
	let done = false;
	return () => {
		if (!done) untrack(() => add(-1));
		done = true;
	};
}

/** Hides the add-a-task button until the returned function is called. */
export function withoutFab(): () => void {
	return hold((n) => (fabOff += n));
}

/** Gives the page the whole screen until the returned function is called. */
export function immersive(): () => void {
	return hold((n) => (wholeScreen += n));
}

/** Whether an address is Browse or a page it leads to, so its tab is the current one. */
export const inBrowse = (pathname: string) =>
	/^\/(browse|projects|views|wiki|files|time|reports|trash)(\/|$)/.test(pathname);
