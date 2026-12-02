import { describe, expect, it } from 'vitest';
import { placeMenu } from './placement';

const area = { top: 0, left: 0, bottom: 800, right: 1000 };
const caretAt = (top: number, left = 100) => ({ top, bottom: top + 20, left, right: left });

describe('a menu at the caret', () => {
	it('opens under the caret while it fits there', () => {
		const p = placeMenu(caretAt(100), area, { width: 200, height: 240 });
		expect(p).toEqual({ top: 124, left: 100, maxHeight: 280, above: false });
	});

	it('opens over the caret near the bottom, all of it showing', () => {
		// A comment's box at the bottom of the task panel: 8 items, 248px.
		const p = placeMenu(caretAt(700), area, { width: 200, height: 248 });
		expect(p.above).toBe(true);
		expect(p.top).toBe(700 - 4 - 248);
		expect(p.maxHeight).toBeGreaterThanOrEqual(248);
	});

	it('stays under the caret when there is more room there, and scrolls inside itself', () => {
		const p = placeMenu(caretAt(150), { ...area, bottom: 400 }, { width: 200, height: 400 });
		expect(p.above).toBe(false);
		expect(p.top).toBe(174);
		expect(p.maxHeight).toBe(400 - 8 - 174);
	});

	it('is never taller than the room on its side, nor its own longest', () => {
		const p = placeMenu(caretAt(200), { ...area, bottom: 400 }, { width: 200, height: 900 });
		// 188 over the caret, 168 under it: over, and no taller than that.
		expect(p.above).toBe(true);
		expect(p.maxHeight).toBe(200 - 4 - 8);
		expect(p.top).toBe(8);
		expect(placeMenu(caretAt(100), area, { width: 200, height: 900 }).maxHeight).toBe(280);
	});

	it('keeps inside the visible area, left and right', () => {
		expect(placeMenu(caretAt(100, 950), area, { width: 200, height: 100 }).left).toBe(792);
		expect(
			placeMenu(caretAt(100, 20), { ...area, left: 60 }, { width: 200, height: 100 }).left
		).toBe(68);
	});

	it('counts the area from what clips it, not the window', () => {
		// A scrolled panel showing 300 to 600: the caret near its bottom.
		const panel = { top: 300, left: 0, bottom: 600, right: 1000 };
		const p = placeMenu(caretAt(560), panel, { width: 200, height: 200 });
		expect(p.above).toBe(true);
		expect(p.top).toBe(560 - 4 - 200);
		expect(p.top).toBeGreaterThanOrEqual(308);
	});
});
