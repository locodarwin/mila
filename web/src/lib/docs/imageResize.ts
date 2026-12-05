// An image's size as it is dragged or stepped: a whole percent of the column
// it sits in, from IMAGE_MIN to 100, pulled to a quick size when close to
// one. Pure, so the arithmetic can be tested without a page.
import { IMAGE_MIN, IMAGE_SIZES } from './formatting';

/** How close, in points, a dragged size comes to a quick size before it takes it. */
export const SNAP_WITHIN = 2;
/** How many points the keys grow or shrink an image by. */
export const SIZE_STEP = 5;

const clamp = (n: number) => Math.min(100, Math.max(IMAGE_MIN, n));

/** A size dragged to: within SNAP_WITHIN of a quick size, that size; else the whole percent. */
export function snapSize(percent: number): number {
	if (!Number.isFinite(percent)) return 100;
	const near = IMAGE_SIZES.find((s) => Math.abs(s - percent) <= SNAP_WITHIN);
	return near ?? clamp(Math.round(percent));
}

/**
 * The size an image is dragged to: from where it started (a percent of the
 * column, which may be a fraction for an image never sized), by how far the
 * pointer moved across a column so wide. A handle on the left grows it
 * leftward, and an image in the middle grows on both sides at once.
 */
export function dragSize(
	start: number,
	moved: number,
	column: number,
	how: { left: boolean; centered: boolean }
): number {
	if (!(column > 0)) return snapSize(start);
	const across = (how.left ? -moved : moved) * (how.centered ? 2 : 1);
	return snapSize(start + (across / column) * 100);
}

/** The size SIZE_STEP points bigger (up) or smaller, from a size that may be a fraction. */
export function stepSize(current: number, up: boolean): number {
	const from = clamp(Math.round(current));
	return clamp(from + (up ? SIZE_STEP : -SIZE_STEP));
}

/** A size typed in the Size field, rounded and kept from IMAGE_MIN to 100, or null for no number. */
export function typedSize(text: string): number | null {
	const t = text.trim().replace(/%$/, '').trim();
	if (!/^\d+(?:\.\d*)?$/.test(t)) return null;
	return clamp(Math.round(Number(t)));
}
