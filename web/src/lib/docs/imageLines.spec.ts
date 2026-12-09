import { getSchema, type JSONContent } from '@tiptap/core';
import { EditorState } from '@tiptap/pm/state';
import { describe, expect, it } from 'vitest';
import { commentExtensions } from './comments';
import { putImageLines } from './imageLines';
import { schema } from './vectors';

const img = (src: string): JSONContent => ({
	type: 'image',
	attrs: {
		src,
		alt: src,
		title: null,
		width: null,
		height: null,
		size: null,
		side: null,
		caption: null
	}
});
const t = (text: string): JSONContent => ({ type: 'text', text });
const p = (...content: JSONContent[]): JSONContent =>
	content.length ? { type: 'paragraph', content } : { type: 'paragraph' };

/** A document of these blocks, with the images at a place, and where the caret goes. */
function put(blocks: JSONContent[], at: number, srcs: string[], s = schema) {
	const state = EditorState.create({ doc: s.nodeFromJSON({ type: 'doc', content: blocks }) });
	const tr = state.tr;
	const caret = putImageLines(
		tr,
		at,
		srcs.map((src) => ({ src, alt: src }))
	);
	return { doc: tr.doc.toJSON().content as JSONContent[], caret, tr };
}

describe('images put in, each with a line after it', () => {
	it('moves the words after the place to a new line, with the caret at its start', () => {
		// "abc|def": the place is after "abc".
		const { doc, caret, tr } = put([p(t('abcdef'))], 4, ['/a.png']);
		expect(doc).toEqual([p(t('abc'), img('/a.png')), p(t('def'))]);
		expect(tr.doc.resolve(caret!).parent.textContent).toBe('def');
		expect(tr.doc.resolve(caret!).parentOffset).toBe(0);
	});

	it('gives the image no size or side', () => {
		const { tr } = put([p(t('abc'))], 4, ['/a.png']);
		const image = tr.doc.firstChild!.lastChild!;
		expect(image.attrs.size).toBeNull();
		expect(image.attrs.side).toBeNull();
	});

	it('puts several images each on its own line', () => {
		const { doc, caret, tr } = put([p(t('abcdef'))], 4, ['/a.png', '/b.png', '/c.png']);
		expect(doc).toEqual([
			p(t('abc'), img('/a.png')),
			p(img('/b.png')),
			p(img('/c.png')),
			p(t('def'))
		]);
		expect(tr.doc.resolve(caret!).parent.textContent).toBe('def');
	});

	it('makes a new empty line after an image at the end', () => {
		const { doc, caret, tr } = put([p(t('abc'))], 4, ['/a.png']);
		expect(doc).toEqual([p(t('abc'), img('/a.png')), p()]);
		expect(tr.doc.resolve(caret!).index(0)).toBe(1);
	});

	it('uses an empty line already after it rather than making another', () => {
		const { doc, caret, tr } = put([p(t('abc')), p(), p(t('next'))], 4, ['/a.png']);
		expect(doc).toEqual([p(t('abc'), img('/a.png')), p(), p(t('next'))]);
		expect(tr.doc.resolve(caret!).index(0)).toBe(1);
	});

	it('puts an image in an empty line alone, with a line after it', () => {
		const { doc } = put([p(t('abc')), p()], 6, ['/a.png']);
		expect(doc).toEqual([p(t('abc')), p(img('/a.png')), p()]);
	});

	it('puts an image after a block that takes none, in a paragraph of its own', () => {
		const code = { type: 'codeBlock', attrs: { language: null }, content: [t('x = 1')] };
		const { doc } = put([code, p(t('after'))], 3, ['/a.png']);
		expect(doc.map((b) => b.type)).toEqual(['codeBlock', 'paragraph', 'paragraph', 'paragraph']);
		expect(doc[1]).toEqual(p(img('/a.png')));
		expect(doc[2]).toEqual(p());
	});

	it('does the same in a comment, with a paragraph for the new line', () => {
		const comment = getSchema(commentExtensions());
		const { doc } = put([p(t('abcdef'))], 4, ['/a.png'], comment);
		expect(doc.map((b) => b.type)).toEqual(['paragraph', 'paragraph']);
		expect(doc[0].content!.map((n) => n.type)).toEqual(['text', 'image']);
		expect(doc[1]).toEqual(p(t('def')));
	});

	it('changes nothing with no images', () => {
		const { caret, tr } = put([p(t('abc'))], 2, []);
		expect(caret).toBeNull();
		expect(tr.docChanged).toBe(false);
	});
});
