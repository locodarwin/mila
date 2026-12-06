// Leaving a device: stop syncing, stop push here, delete this device's
// copy of every workspace and what Cache Storage holds besides the app,
// end the session. Also run when the server says the session is already
// gone.
import { APP_CACHE } from './appCache';
import { engine } from './sync/engine.svelte';
import { local, wipeLocal, type Pending } from './sync/db';
import { dropHeld, heldFor, hold, release } from './sync/held';
import { unfinished } from './sync/journal';
import { toasts } from './toasts.svelte';
import { notifications } from './notifications.svelte';
import { session, WORKSPACE_KEY } from './session.svelte';
import { deviceOwner, outlived, setOwner } from './owner';
import { forgetRegistered } from './forgetting';

export { OWNER_KEY } from './owner';

export async function forgetDevice() {
	engine.stop();
	// Push's code loads only when used, never with the first page. Should it
	// fail to load, the copy here is still wiped; push left on is turned off
	// by the next start's refreshPush, which sees another owner.
	await import('./push').then((m) => m.forgetPush()).catch(() => {});
	await wipeLocal();
	dropHeld();
	await clearCaches();
	session.forget();
	notifications.forget();
	forgetRegistered();
	setOwner(null);
	forgetKept();
}

/**
 * Everything else Mila keeps in this browser for the person: preferences,
 * their themes, the workspace's theme, what is folded and how tables and
 * timelines are laid out. Signing out takes it too, so the next person to
 * sign in here finds none of it.
 */
function forgetKept() {
	try {
		for (const key of Object.keys(localStorage)) {
			if (key.startsWith('mila.')) localStorage.removeItem(key);
		}
	} catch {
		// Storage blocked: nothing was kept.
	}
}

/**
 * Before the app starts for this person: a copy someone else left here
 * (signed out without this device knowing, or another tab signed in as
 * someone else) goes first, as at a sign-out, unsent edits and all, so
 * nobody starts on another's workspaces or sends their edits. True if it
 * went: the page loads again, from nothing.
 */
export async function claimDevice(user: string): Promise<boolean> {
	const owner = deviceOwner();
	if (owner && owner !== user) {
		await forgetDevice();
		return true;
	}
	setOwner(user);
	return false;
}

export async function signOutHere() {
	await session.signOut();
	await forgetDevice();
}

let unsentNotice: number | undefined;

/** What signing out here would do to edits not sent yet, as the warning says it. */
export function notSentYet(n: number): string {
	return `${changes(n)} not sent yet. Signing out here deletes ${n === 1 ? 'it' : 'them'}.`;
}

const changes = (n: number) => (n === 1 ? '1 change' : `${n} changes`);

/**
 * Before signing out: sends what it can, and if edits still have not gone,
 * warns that signing out deletes them and offers `anyway`. True if it warned.
 */
export async function warnOfUnsent(anyway: () => void): Promise<boolean> {
	await engine.flush();
	const n = engine.pending;
	if (n === 0) return false;
	if (unsentNotice !== undefined) toasts.dismiss(unsentNotice);
	unsentNotice = toasts.show(notSentYet(n), {
		tone: 'error',
		sticky: true,
		closable: true,
		action: { label: 'Sign out anyway', run: anyway }
	});
	return true;
}

let endedNotice: number | undefined;

/**
 * The session ended while the app was open, from another device or by
 * age. The device's copy goes, as at a sign-out, but the person's unsent
 * edits wait for them to sign in again.
 */
export async function sessionEnded() {
	const user = session.user?.id;
	await oneTab(() => endedFor(user, () => engine.unsent()));
}

/**
 * The app, or the sign-in page, opened to find the session over: ended
 * from another device, by an admin or by age while the app was closed.
 * Only once the server itself said so (`session.noSession`): offline, or
 * with the server out of reach, the copy stays and the app opens from it.
 * The copy goes as when the open app finds out (sessionEnded), unsent
 * edits held for the same person. True if there was a copy to forget.
 */
export async function forgetEnded(): Promise<boolean> {
	const user = deviceOwner();
	if (!user || !outlived(session.noSession, user)) return false;
	// The session is gone already; the server's answer still tells the
	// browser to empty its HTTP cache (pictures, attachments).
	// With ended, a session signed in since (another tab, as someone
	// else) stays: the browser may hold it by the time this is sent.
	await fetch('/api/v1/auth/sign-out?ended=true', { method: 'POST' }).catch(() => {});
	await oneTab(async () => {
		// Another tab got there first, or someone else signed in since and
		// claimed the device (claimDevice), which forgot the copy itself.
		if (deviceOwner() !== user) return;
		await endedFor(user, leftUnsent);
	});
	return true;
}

/**
 * One tab at a time forgets an ended session's copy: one that went second
 * would otherwise drop what the first held.
 */
function oneTab(run: () => Promise<void>): Promise<void> {
	return navigator.locks ? navigator.locks.request('mila-ended', run) : run();
}

/**
 * The edits the app left unsent when it last ran here, as the engine's
 * start would find them: those in IndexedDB, then those the journal kept
 * on their way in.
 */
export async function leftUnsent(): Promise<Pending[]> {
	let edits: Pending[] = [];
	try {
		edits = await local.outbox.orderBy('n').toArray();
	} catch {
		// Storage blocked: nothing was kept there.
	}
	for (const e of unfinished()) {
		for (const op of e.ops) edits.push({ ws: e.ws, op, schema: e.schema });
	}
	return edits;
}

async function endedFor(user: string | undefined, unsent: () => Promise<Pending[]>) {
	const edits = user ? [...heldFor(user), ...(await unsent())] : [];
	// The person is likely back soon, to the workspace they were in.
	let workspace: string | null = null;
	try {
		workspace = localStorage.getItem(WORKSPACE_KEY);
	} catch {
		// Without storage there is none to keep.
	}
	await forgetDevice();
	try {
		if (workspace) localStorage.setItem(WORKSPACE_KEY, workspace);
	} catch {
		// As above.
	}
	if (!user || edits.length === 0) return;
	const n = changes(edits.length);
	const kept = hold(user, edits);
	endedNotice = toasts.show(
		kept
			? `You were signed out. Sign in again to send ${n} not sent yet.`
			: `You were signed out, and ${n} not sent yet could not be kept.`,
		{ tone: 'error', sticky: true, closable: true }
	);
}

/** Back in: what waited for this person goes with the engine's start. */
export async function releaseHeld(user: string, workspaces: string[]) {
	const n = await release(user, workspaces);
	if (endedNotice !== undefined) toasts.dismiss(endedNotice);
	endedNotice = undefined;
	if (n) toasts.show(`Sending ${changes(n)} from before you were signed out.`);
}

/**
 * Empties Cache Storage except for the app itself, which is nobody's data
 * and keeps the sign-in page opening offline. Deleting it too would leave
 * nothing to open offline until the service worker could fetch it again.
 */
async function clearCaches() {
	try {
		if (typeof caches === 'undefined') return;
		for (const key of await caches.keys()) if (key !== APP_CACHE) await caches.delete(key);
	} catch {
		// Storage blocked: there is nothing cached to clear.
	}
}
