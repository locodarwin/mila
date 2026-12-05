import { describe, expect, it } from 'vitest';
import { dragSize, snapSize, stepSize, typedSize } from './imageResize';

describe("an image's size as it is dragged, stepped or typed", () => {
	it('is a whole percent from 10 to 100, pulled to a quick size within 2 points', () => {
		expect(snapSize(37.4)).toBe(37);
		expect(snapSize(37.6)).toBe(38);
		expect(snapSize(48)).toBe(50);
		expect(snapSize(52)).toBe(50);
		expect(snapSize(52.1)).toBe(52);
		expect(snapSize(23)).toBe(25);
		expect(snapSize(98.5)).toBe(100);
		expect(snapSize(140)).toBe(100);
		expect(snapSize(4)).toBe(10);
		expect(snapSize(-20)).toBe(10);
		expect(snapSize(NaN)).toBe(100);
	});

	it('follows the pointer across the column, both ways at once for an image in the middle', () => {
		const right = { left: false, centered: false };
		expect(dragSize(40, 100, 1000, right)).toBe(50);
		expect(dragSize(40, -130, 1000, right)).toBe(25);
		expect(dragSize(40, -180, 1000, right)).toBe(22);
		expect(dragSize(40, 100, 1000, { left: true, centered: false })).toBe(30);
		expect(dragSize(40, 70, 1000, { left: false, centered: true })).toBe(54);
		expect(dragSize(40, -2000, 1000, right)).toBe(10);
		expect(dragSize(40, 2000, 1000, right)).toBe(100);
		// No column to measure: as it started.
		expect(dragSize(33.3, 100, 0, right)).toBe(33);
	});

	it('steps 5 points, kept from 10 to 100', () => {
		expect(stepSize(37, true)).toBe(42);
		expect(stepSize(37, false)).toBe(32);
		expect(stepSize(41.6, true)).toBe(47);
		expect(stepSize(98, true)).toBe(100);
		expect(stepSize(12, false)).toBe(10);
		expect(stepSize(100, true)).toBe(100);
	});

	it('takes a typed number, rounded and kept from 10 to 100, and nothing else', () => {
		expect(typedSize('37')).toBe(37);
		expect(typedSize(' 37 % ')).toBe(37);
		expect(typedSize('50.5')).toBe(51);
		expect(typedSize('5')).toBe(10);
		expect(typedSize('250')).toBe(100);
		for (const odd of ['', 'half', '-5', '1e2', '0x20']) expect(typedSize(odd)).toBeNull();
	});
});
