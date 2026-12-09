import { describe, expect, it } from 'vitest';
import { sizedAttrs } from './imageView';

describe('sizing an image', () => {
	it('keeps its side as it is, none included', () => {
		expect(sizedAttrs({ src: '/a.png', size: null, side: null }, 50)).toEqual({
			src: '/a.png',
			size: 50,
			side: null
		});
		expect(sizedAttrs({ src: '/a.png', size: 50, side: 'right' }, 30)).toEqual({
			src: '/a.png',
			size: 30,
			side: 'right'
		});
		// A comment's image has no side, and gets none.
		expect(sizedAttrs({ src: '/a.png', size: null }, 40)).toEqual({ src: '/a.png', size: 40 });
	});

	it('keeps its side and caption when it goes back to as it is', () => {
		expect(sizedAttrs({ src: '/a.png', size: 50, side: 'left', caption: 'Beds' }, null)).toEqual({
			src: '/a.png',
			size: null,
			side: 'left',
			caption: 'Beds'
		});
	});
});
