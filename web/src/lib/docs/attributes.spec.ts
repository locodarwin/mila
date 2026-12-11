import type { JSONContent } from '@tiptap/core';
import { describe, expect, it } from 'vitest';
import { linkRuns } from './linkview';
import { schema, writeMarkdown } from './vectors';

// A hand-made update can give any attribute any value. Whatever a document
// holds, drawing it and writing it as Markdown must not fail, or the document
// would show to nobody.
const odd: unknown[] = [123, -1, 1.5, true, {}, { a: 1 }, [], ['x'], '', 'x'.repeat(50), null];

describe('attributes of any type', () => {
	it('draw every node and mark', () => {
		const failed: string[] = [];
		for (const value of odd) {
			for (const type of Object.values(schema.nodes)) {
				if (type.isText) continue;
				const attrs = Object.fromEntries(Object.keys(type.spec.attrs ?? {}).map((k) => [k, value]));
				try {
					type.spec.toDOM?.(type.create(attrs));
				} catch (e) {
					failed.push(`${type.name} ${JSON.stringify(value)}: ${e}`);
				}
			}
			for (const type of Object.values(schema.marks)) {
				const attrs = Object.fromEntries(Object.keys(type.spec.attrs ?? {}).map((k) => [k, value]));
				try {
					type.spec.toDOM?.(type.create(attrs), true);
				} catch (e) {
					failed.push(`${type.name} ${JSON.stringify(value)}: ${e}`);
				}
			}
		}
		expect(failed).toEqual([]);
	});

	it('write every node and mark as Markdown', () => {
		const failed: string[] = [];
		for (const value of odd) {
			const marked: JSONContent = {
				type: 'paragraph',
				content: Object.values(schema.marks).map((type) => ({
					type: 'text',
					text: type.name,
					marks: [
						{
							type: type.name,
							attrs: Object.fromEntries(Object.keys(type.spec.attrs ?? {}).map((k) => [k, value]))
						}
					]
				}))
			};
			const blocks: JSONContent[] = [marked];
			for (const type of Object.values(schema.nodes)) {
				if (type.isText || type.name === 'doc') continue;
				const attrs = Object.fromEntries(Object.keys(type.spec.attrs ?? {}).map((k) => [k, value]));
				const node = type.createAndFill(attrs);
				if (node?.isBlock) blocks.push(node.toJSON());
			}
			for (const block of blocks) {
				try {
					writeMarkdown({ type: 'doc', content: [block] });
				} catch (e) {
					failed.push(`${block.type} ${JSON.stringify(value)}: ${e}`);
				}
			}
		}
		expect(failed).toEqual([]);
	});

	it('draw a link whose address is not words as a link to nowhere', () => {
		const spec = schema.marks.link.spec.toDOM!(schema.marks.link.create({ href: 123 }), true);
		expect(JSON.stringify(spec)).toContain('"href":""');
	});
});

describe('the notes after links', () => {
	it('are for addresses that are words alone', () => {
		const block = schema.nodeFromJSON({
			type: 'paragraph',
			content: [
				{ type: 'text', text: 'a', marks: [{ type: 'link', attrs: { href: 123 } }] },
				{ type: 'text', text: 'b' },
				{ type: 'text', text: 'c', marks: [{ type: 'link', attrs: { href: '/?task=x' } }] }
			]
		});
		expect(linkRuns(block, 0)).toEqual([{ href: '/?task=x', end: 3 }]);
	});
});
