import { describe, expect, it } from 'vitest';
import { clampWidth, DETAIL, DETAIL_FLOOR, detailFit, LIST_MIN, SIDEBAR } from './layout.svelte';

describe('clampWidth', () => {
	it('keeps widths between their limits, in whole pixels', () => {
		expect(clampWidth(100, SIDEBAR)).toBe(SIDEBAR.min);
		expect(clampWidth(5000, DETAIL)).toBe(DETAIL.max);
		expect(clampWidth(300.4, SIDEBAR)).toBe(300);
	});
});

describe('detailFit', () => {
	it('lets the task panel go from 320px to whatever leaves the list 264px', () => {
		expect(DETAIL.min).toBe(320);
		expect(LIST_MIN).toBe(264);
		// A 1920px window less a 248px sidebar.
		expect(detailFit(460, 1672)).toEqual({ width: 460, min: 320, max: 1672 - 264 });
		expect(detailFit(1408, 1672).width).toBe(1408);
		expect(detailFit(320, 1672).width).toBe(320);
	});

	it('draws a saved width too wide for the window as wide as leaves the list its room', () => {
		// Saved on a wide monitor, shown in a 1280px window.
		expect(detailFit(1400, 1280 - 248)).toEqual({ width: 768, min: 320, max: 768 });
	});

	it('keeps the chosen width while a narrower window draws less of it', () => {
		const chosen = 700;
		expect(detailFit(chosen, 800).width).toBe(536);
		expect(detailFit(chosen, 1400).width).toBe(chosen);
	});

	it('draws the panel no narrower than its floor in a cramped window', () => {
		// 721px, just wider than a phone, with the sidebar at 248px.
		const fit = detailFit(460, 721 - 248);
		expect(fit.width).toBe(DETAIL_FLOOR);
		// The edge has no room to move either way.
		expect(fit.min).toBe(DETAIL_FLOOR);
		expect(fit.max).toBe(DETAIL_FLOOR);
	});

	it('draws whole pixels', () => {
		expect(detailFit(500.6, 2000).width).toBe(501);
	});
});
