// Highlighted words in a page: fixed colors, the same in every theme and
// scheme, like a highlighter pen, with the same dark text on each.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { HIGHLIGHTS } from './palette';
import { byName, RETIRED } from './tokens';

const css = readFileSync(join(import.meta.dirname, '../styles/tokens.css'), 'utf8').replace(
	/\/\*[\s\S]*?\*\//g,
	''
);

/** Every value tokens.css gives a custom property. */
const declared = (name: string) =>
	[...css.matchAll(new RegExp(`--${name}:\\s*([^;]+);`, 'g'))].map((m) => m[1].trim());

/** WCAG's contrast between two colors written as #rrggbb. */
function contrast(a: string, b: string): number {
	const lum = (hex: string) => {
		const [r, g, b] = [1, 3, 5].map((i) => {
			const c = parseInt(hex.slice(i, i + 2), 16) / 255;
			return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
		});
		return 0.2126 * r + 0.7152 * g + 0.0722 * b;
	};
	const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x);
	return (hi + 0.05) / (lo + 0.05);
}

describe('highlight colors', () => {
	it('are eight, in the order the bar offers them', () => {
		expect([...HIGHLIGHTS]).toEqual([
			'yellow',
			'green',
			'blue',
			'pink',
			'red',
			'orange',
			'purple',
			'gray'
		]);
	});

	it('are each one fixed color, set once for every theme and scheme, and no theme token', () => {
		for (const name of [...HIGHLIGHTS.map((c) => `highlight-${c}`), 'highlight-text']) {
			const values = declared(name);
			expect(values, name).toHaveLength(1);
			expect(values[0], name).toMatch(/^#[0-9a-f]{6}$/);
			expect(byName(name), name).toBeUndefined();
		}
		// The ones themes once set are retired, so themes that set them still load.
		for (const c of ['yellow', 'green', 'blue', 'pink', 'gray'])
			expect(Object.hasOwn(RETIRED, `highlight-${c}`)).toBe(true);
	});

	it('carry their dark text at 4.5:1 at least', () => {
		const [text] = declared('highlight-text');
		for (const c of HIGHLIGHTS) {
			const [bg] = declared(`highlight-${c}`);
			expect(contrast(text, bg), c).toBeGreaterThanOrEqual(4.5);
		}
	});
});
