// Locked wiki pages, as the server has them (server/internal/syncer/locks.go):
// a page is locked against accidents while it names who locked it. Nobody
// changes its title, text, font, place or files, deletes it, or comments on
// it until it is unlocked; anyone who may edit it may lock or unlock it. A
// subpage may still be made under it, but a page with a locked page
// anywhere under it is not moved or deleted. Small: the wiki and the tree
// load it.
import type { Page } from './sync/entities';

/** What the server refuses a change to a locked page with, everywhere. */
export const LOCKED_MESSAGE = 'This page is locked. Unlock it to change it.';

/** The code of that refusal, in a push's results and a REST error. */
export const LOCKED_CODE = 'page_locked';

export const isLocked = (page: Pick<Page, 'lockedBy'> | null | undefined): boolean =>
	!!page?.lockedBy;

/** The first locked page under a page, at any depth, among those not in the trash. */
export function lockedUnder(pages: Page[], id: string): Page | null {
	const kids = new Map<string, Page[]>();
	for (const p of pages) {
		if (p.deletedAt || !p.parentId) continue;
		const list = kids.get(p.parentId);
		if (list) list.push(p);
		else kids.set(p.parentId, [p]);
	}
	const seen = new Set<string>([id]);
	const queue = [...(kids.get(id) ?? [])];
	while (queue.length) {
		const p = queue.shift()!;
		if (seen.has(p.id)) continue;
		seen.add(p.id);
		if (p.lockedBy) return p;
		queue.push(...(kids.get(p.id) ?? []));
	}
	return null;
}

/** What may not be done to a locked page, in the words its reason uses. */
export type LockedAction = 'rename' | 'move' | 'delete';

/**
 * Why a page cannot be renamed, moved or deleted for a lock, or null if it
 * can: its own lock, or for a move or delete, one on a page under it.
 */
export function lockReason(pages: Page[], id: string, action: LockedAction): string | null {
	const page = pages.find((p) => p.id === id);
	if (isLocked(page)) return `This page is locked. Unlock it to ${action} it.`;
	if (action === 'rename') return null;
	const under = lockedUnder(pages, id);
	if (!under) return null;
	return `The page "${under.title.trim() || 'Untitled'}" under this one is locked. Unlock it to ${action} this page.`;
}
