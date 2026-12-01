import type { JSONContent } from '@tiptap/core';
import { describe, expect, it } from 'vitest';
import { checkCount, parseComment, serializeComment, setCheck } from './comments';

/** The nodes of a comment, top level first, as type names. */
const types = (body: string) => (parseComment(body).content ?? []).map((n) => n.type);

/** A comment's text as it shows, line breaks as "\n" and mentions as "@Name". */
function text(c: JSONContent): string {
	if (c.type === 'text') return c.text ?? '';
	if (c.type === 'hardBreak') return '\n';
	if (c.type === 'mention') return `@${c.attrs?.name}`;
	return (c.content ?? []).map(text).join(c.type === 'doc' ? '\n\n' : '');
}

/** Every text node's marks, by its text. */
function marks(body: string): Record<string, string[]> {
	const out: Record<string, string[]> = {};
	const walk = (c: JSONContent) => {
		if (c.type === 'text') out[c.text ?? ''] = (c.marks ?? []).map((m) => m.type);
		c.content?.forEach(walk);
	};
	walk(parseComment(body));
	return out;
}

describe('comments as Markdown', () => {
	it('shows a plain comment from before as it was, its line breaks kept', () => {
		const plain = 'Checked the beds.\nTwo need soil,\n  one needs a new frame.\n\nMore tomorrow.';
		expect(types(plain)).toEqual(['paragraph', 'paragraph']);
		expect(text(parseComment(plain))).toBe(
			'Checked the beds.\nTwo need soil,\n  one needs a new frame.\n\nMore tomorrow.'
		);
		// What plain text makes by accident stays words: indented lines, a line
		// over dashes, a table's pipes, an image's brackets, and HTML.
		for (const words of [
			'    four spaces in',
			'Totals\n---',
			'a | b\n--|--\n1 | 2',
			'See ![the plan](https://example.com/p.png)',
			'2 * 3 * 4 and snake_case_name'
		])
			expect(text(parseComment(words)).replace('\n\n', '\n')).toContain(
				words.split('\n')[0].trim()
			);
		expect(types('Totals\n---')).toEqual(['paragraph', 'horizontalRule']);
		expect(types('    four spaces in')).toEqual(['paragraph']);
		expect(text(parseComment('a | b\n--|--\n1 | 2'))).toBe('a | b\n--|--\n1 | 2');
		expect(text(parseComment('See ![the plan](https://example.com/p.png)'))).toBe(
			'See ![the plan](https://example.com/p.png)'
		);
		expect(text(parseComment('2 * 3 * 4 and snake_case_name'))).toBe(
			'2 * 3 * 4 and snake_case_name'
		);
	});

	it('holds no HTML: tags stay as the words typed', () => {
		const html = '<b>bold?</b> <script>alert(1)</script>\n\n<div onclick="x()">block</div>';
		const doc = parseComment(html);
		expect(types(html)).toEqual(['paragraph', 'paragraph']);
		expect(text(doc)).toBe(
			'<b>bold?</b> <script>alert(1)</script>\n\n<div onclick="x()">block</div>'
		);
		expect(Object.values(marks(html)).flat()).toEqual([]);
		// Written back, they are escaped, never tags.
		expect(serializeComment(doc)).not.toMatch(/<(b|script|div)\b/);
	});

	it('reads each kind of formatting the box makes', () => {
		expect(marks('**bold** *italic* ~~gone~~ `code` [site](https://example.com)')).toEqual({
			bold: ['bold'],
			' ': [],
			italic: ['italic'],
			gone: ['strike'],
			code: ['code'],
			site: ['link']
		});
		expect(types('# Big\n\n### Smaller')).toEqual(['heading', 'heading']);
		expect(types('- one\n- two')).toEqual(['bulletList']);
		expect(types('1. one\n2. two')).toEqual(['orderedList']);
		expect(types('- [ ] one\n- [x] two')).toEqual(['taskList']);
		expect(types('> said so')).toEqual(['blockquote']);
		expect(types('```\nlet x = 1\n```')).toEqual(['codeBlock']);
		const checks = parseComment('- [ ] one\n- [x] two').content![0].content!;
		expect(checks.map((i) => i.attrs?.checked)).toEqual([false, true]);
	});

	it('reads mentions and references, and writes them back the same', () => {
		const body = 'Ask @[Ana Lee](user:u-1) about [Beds](/?task=abc), **soon**';
		const doc = parseComment(body);
		const para = doc.content![0].content!;
		expect(para[1]).toEqual({ type: 'mention', attrs: { id: 'u-1', name: 'Ana Lee' } });
		expect(para.find((n) => n.text === 'Beds')?.marks?.[0]).toMatchObject({
			type: 'link',
			attrs: { href: '/?task=abc' }
		});
		expect(serializeComment(doc)).toBe(body);
		// A mention in a list and a quote too.
		expect(serializeComment(parseComment('- [ ] for @[Bo](user:b)\n\n> @[Cy](user:c) said'))).toBe(
			'- [ ] for @[Bo](user:b)\n\n> @[Cy](user:c) said'
		);
	});

	it('links a web address written out, its & as it was typed', () => {
		const body = serializeComment({
			type: 'doc',
			content: [
				{
					type: 'paragraph',
					content: [{ type: 'text', text: 'See https://example.com/?a=1&b=2 now' }]
				}
			]
		});
		expect(marks(body)['https://example.com/?a=1&b=2']).toEqual(['link']);
		const link = parseComment(body).content![0].content![1];
		expect(link.marks?.[0].attrs?.href).toBe('https://example.com/?a=1&b=2');
	});

	it('writes what the box made as Markdown that reads back the same', () => {
		const body =
			'## Plan\n\nFirst line  \nsecond line\n\n- a\n- b\n\n1. c\n\n- [ ] d\n- [x] e\n\n> f\n\n```\ng\n```';
		const doc = parseComment(body);
		expect(parseComment(serializeComment(doc))).toEqual(doc);
		// No blank lines from an editor's empty last paragraph.
		expect(
			serializeComment({
				type: 'doc',
				content: [
					{ type: 'paragraph', content: [{ type: 'text', text: 'Done' }] },
					{ type: 'paragraph' },
					{ type: 'paragraph' }
				]
			})
		).toBe('Done');
	});

	it('ticks one checklist box and leaves the rest as written', () => {
		const body =
			'Today:\n- [ ] water\n- [x] weed\n\n```\n- [ ] not a box\n```\n\n> - [ ] in a quote';
		expect(checkCount(body)).toBe(3);
		expect(setCheck(body, 0, true)).toBe(body.replace('- [ ] water', '- [x] water'));
		expect(setCheck(body, 1, false)).toBe(body.replace('- [x] weed', '- [ ] weed'));
		expect(setCheck(body, 2, true)).toBe(body.replace('> - [ ] in', '> - [x] in'));
		// Starred lists, nested ones too; a numbered line with a box has none.
		expect(setCheck('- [ ] a\n  * [ ] b', 1, true)).toBe('- [ ] a\n  * [x] b');
		expect(checkCount('1. [ ] a')).toBe(0);
		expect(setCheck('1. [ ] a', 0, true)).toBe('1. [ ] a');
	});
});
