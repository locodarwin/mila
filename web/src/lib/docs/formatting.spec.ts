import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { FONTS } from '../theme/document';
import {
	COLUMN_LAYOUTS,
	FONT_NAMES,
	FONT_STACKS,
	HIGHLIGHT_COLORS,
	IMAGE_SIDES,
	IMAGE_MIN,
	IMAGE_SIZES,
	imageExtras,
	imageMarkers,
	imageSize,
	PAGE_FONTS,
	PAGE_SIZES,
	WORD_SIZES
} from './formatting';
import { parseMarkdown, writeMarkdown } from './vectors';

describe('the formatting beyond Markdown', () => {
	it("offers the fonts themes pick from, as they're written there", () => {
		expect(Object.fromEntries(PAGE_FONTS.map((f) => [f, FONT_STACKS[f]]))).toEqual(FONTS);
		for (const f of PAGE_FONTS) expect(FONT_NAMES[f]).toBeTruthy();
	});

	it("names what the server's Markdown names (ydoc/formatting.go)", () => {
		const go = readFileSync(
			new URL('../../../../server/internal/ydoc/formatting.go', import.meta.url),
			'utf8'
		);
		const list = (name: string) => {
			const m = new RegExp(`${name}\\s*=\\s*\\[\\][a-z0-9]+\\{([^}]*)\\}`).exec(go);
			return m ? [...m[1].matchAll(/"([^"]+)"|(\d+)/g)].map((x) => x[1] ?? Number(x[2])) : null;
		};
		expect(list('HighlightColors')).toEqual([...HIGHLIGHT_COLORS]);
		expect(list('PageFonts')).toEqual([...PAGE_FONTS]);
		expect(list('WordSizes')).toEqual([...WORD_SIZES]);
		expect(list('PageSizes')).toEqual([...PAGE_SIZES]);
		expect(list('ImageSizes')).toEqual([...IMAGE_SIZES]);
		expect(list('ImageSides')).toEqual([...IMAGE_SIDES]);
		expect(go).toContain(`const ImageMin = ${IMAGE_MIN}`);
		expect(go).toContain(
			`2: {"${COLUMN_LAYOUTS[2].join('", "')}"}, 3: {"${COLUMN_LAYOUTS[3].join('", "')}"}`
		);
	});

	it('takes up an image marker only right after an image, and a caption only under one alone', () => {
		const img = { type: 'image', attrs: { src: '/a.png' } };
		const marker = { type: 'text', text: '<!-- mila:image 50 right -->' };
		expect(imageMarkers([img, marker])).toEqual([
			{ ...img, attrs: { src: '/a.png', size: 50, side: 'right' } }
		]);
		expect(imageMarkers([marker])).toEqual([marker]);
		const caption = [
			img,
			{ type: 'text', text: '<!-- mila:image 25 left -->\n' },
			{ type: 'text', text: 'Beds', marks: [{ type: 'italic' }] }
		];
		expect(imageMarkers(caption)).toEqual([
			{ ...img, attrs: { src: '/a.png', size: 25, side: 'left', caption: 'Beds' } }
		]);
		const noMarker = [
			img,
			{ type: 'text', text: '\n' },
			{ type: 'text', text: 'Beds', marks: [{ type: 'italic' }] }
		];
		expect(imageMarkers(noMarker)).toEqual(noMarker);
	});

	it('gives an image any whole percent from 10 to 100, and the whole width for anything else', () => {
		for (const n of [10, 11, 37, 50, 99, 100]) {
			expect(imageSize(n)).toBe(n);
			const md = imageExtras({ size: n, side: 'left' });
			expect(md).toBe(`<!-- mila:image ${n} left -->`);
			const img = { type: 'image', attrs: { src: '/a.png' } };
			expect(imageMarkers([img, { type: 'text', text: md }])).toEqual([
				{ ...img, attrs: { src: '/a.png', size: n, side: 'left' } }
			]);
		}
		for (const odd of [0, 9, 101, 50.5, -20, '50', 'half', NaN, null, undefined]) {
			expect(imageSize(odd)).toBeNull();
			if (odd != null)
				expect(imageExtras({ size: odd, side: 'center' })).toBe('<!-- mila:image 100 center -->');
		}
		for (const odd of ['0', '9', '101', '50.5', 'half', '050', '']) {
			const text = `<!-- mila:image ${odd} center -->`;
			const content = [
				{ type: 'image', attrs: { src: '/a.png' } },
				{ type: 'text', text }
			];
			expect(imageMarkers(content)).toEqual(content);
		}
	});

	it('writes a size or a side alone, and auto for an image as it is', () => {
		expect(imageExtras({ size: null, side: null })).toBe('');
		expect(imageExtras({})).toBe('');
		expect(imageExtras({ size: 50, side: null })).toBe('<!-- mila:image 50 -->');
		expect(imageExtras({ size: null, side: 'left' })).toBe('<!-- mila:image auto left -->');
		expect(imageExtras({ size: null, side: null, caption: 'Beds' })).toBe(
			'<!-- mila:image auto -->'
		);
		expect(imageExtras({ size: null, side: null, caption: '  ' })).toBe('');
		// Both set: the full form, as every document had it before.
		expect(imageExtras({ size: 50, side: 'center' })).toBe('<!-- mila:image 50 center -->');
		const img = { type: 'image', attrs: { src: '/a.png' } };
		for (const [text, size, side] of [
			['<!-- mila:image 50 -->', 50, null],
			['<!-- mila:image auto right -->', null, 'right'],
			['<!-- mila:image auto -->', null, null]
		] as const)
			expect(imageMarkers([img, { type: 'text', text }])).toEqual([
				{ ...img, attrs: { src: '/a.png', size, side } }
			]);
	});

	it('keeps every size, side and caption an image can have through Markdown', () => {
		const sizes: (number | null)[] = [null];
		for (let n = IMAGE_MIN; n <= 100; n++) sizes.push(n);
		const content = [];
		for (const size of sizes)
			for (const side of [null, ...IMAGE_SIDES])
				for (const caption of [null, 'A caption'])
					content.push({
						type: 'paragraph',
						content: [
							{
								type: 'image',
								attrs: { src: `/i${size}${side}.png`, alt: 'A', title: null, size, side, caption }
							}
						]
					});
		const doc = { type: 'doc', content };
		const back = parseMarkdown(writeMarkdown(doc));
		const attrs = (d: typeof doc) =>
			d.content.map((p) => {
				const a = p.content[0].attrs;
				return [a.size ?? null, a.side ?? null, a.caption ?? null];
			});
		expect(attrs(back as typeof doc)).toEqual(attrs(doc));
	});
});
