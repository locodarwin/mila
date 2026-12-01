// Putting a row at a new place among its siblings by its sort key alone,
// as the Labels page moves a label (by its arrows, Alt and the arrows, or
// dragged). Pure, so the rule is tested without a replica.
import { keyBetween } from './sync/sortkey';

interface Ordered {
	id: string;
	sortKey: string;
}

/**
 * The sort key that puts a row at place `to` (counted as if it were
 * already out of the list), or null when it is there already or not in
 * the list. Two neighbors with the same key put it after the first, as
 * moving a project does.
 */
export function keyToPlace(list: Ordered[], id: string, to: number): string | null {
	const from = list.findIndex((x) => x.id === id);
	if (from < 0) return null;
	const others = list.filter((x) => x.id !== id);
	const at = Math.max(0, Math.min(to, others.length));
	if (at === from) return null;
	const lo = others[at - 1]?.sortKey ?? null;
	const hi = others[at]?.sortKey ?? null;
	return lo !== null && hi !== null && lo >= hi ? keyBetween(lo, null) : keyBetween(lo, hi);
}

/**
 * Where a row dropped on another lands: before it when dropped on its
 * upper half, after it on the lower half, counted as keyToPlace counts.
 */
export function dropPlace(
	list: Ordered[],
	id: string,
	onto: string,
	lowerHalf: boolean
): number | null {
	const others = list.filter((x) => x.id !== id);
	const at = others.findIndex((x) => x.id === onto);
	if (at < 0) return null;
	return lowerHalf ? at + 1 : at;
}
