import { getSchema, type JSONContent } from '@tiptap/core';
import type { DOMOutputSpec } from '@tiptap/pm/model';
import { describe, expect, it } from 'vitest';
import {
	checkCount,
	commentExtensions,
	imagesShown,
	labelReferences,
	MAX_EMPHASIS,
	mentionTyped,
	parseComment,
	referenceWords,
	sameComment,
	serializeComment,
	setCheck,
	storeReferences
} from './comments';

const schema = getSchema(commentExtensions());
/** How a comment's first block draws, as the schema says, without a page to draw in. */
const drawn = (body: string): DOMOutputSpec => {
	const node = schema.nodeFromJSON(parseComment(body)).firstChild!;
	return node.type.spec.toDOM!(node);
};
/** The first inline node of a comment's first block, as drawn. */
const drawnInline = (body: string): DOMOutputSpec => {
	const node = schema.nodeFromJSON(parseComment(body)).firstChild!.firstChild!;
	return node.type.spec.toDOM!(node);
};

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
		expect(setCheck('1. [ ] a', 0, true)).toBeNull();
	});

	it('closes a code block as CommonMark does, so the right box ticks', () => {
		const body = '````\n```\n- [ ] fake\n````\n- [ ] real';
		expect(checkCount(body)).toBe(1);
		expect(setCheck(body, 0, true)).toBe('````\n```\n- [ ] fake\n````\n- [x] real');
		// A tilde fence is not closed by backticks, nor by a fence with words after it.
		const tildes = '~~~\n```\n- [ ] fake\n~~~ not yet\n~~~\n- [ ] real';
		expect(setCheck(tildes, 0, true)).toBe(tildes.replace('- [ ] real', '- [x] real'));
	});

	it('refuses a tick it cannot place, and never writes the comment anew', () => {
		// The lines and the boxes disagree: a box in a numbered item nested in a
		// bullet is a box to the reader, which the lines do not see as one.
		const odd = '- a\n  1. [ ] b\n- [ ] c';
		const n = checkCount(odd);
		const lines = (odd.match(/^\s*[-*+]\s+\[[ xX]\]/gm) ?? []).length;
		if (n !== lines) expect(setCheck(odd, 0, true)).toBeNull();
		expect(setCheck('- [ ] a', 3, true)).toBeNull();
		expect(setCheck('*a '.repeat(MAX_EMPHASIS + 1) + '\n- [ ] a', 0, true)).toBeNull();
	});

	it('knows a comment saved unchanged, so it is not written again', () => {
		const old = 'Line one\nLine two with *words*\n\n- [ ] box';
		const again = structuredClone(parseComment(old));
		expect(sameComment(again, parseComment(old))).toBe(true);
		const changed = structuredClone(again);
		changed.content![0].content![0].text = 'Line 1';
		expect(sameComment(changed, parseComment(old))).toBe(false);
		// A reference shown with its title in the box is the same reference.
		const ref = 'See [Beds](/?task=0192f0a0-0000-7000-8000-000000000001)';
		const shown = labelReferences(parseComment(ref), () => 'Raised beds');
		expect(sameComment(shown, parseComment(ref))).toBe(true);
	});

	it("keeps only a plain name of a code block's language", () => {
		expect(parseComment('```x confetti\nhi\n```').content![0].attrs?.language).toBe('x');
		expect(parseComment('```x}{y\nhi\n```').content![0].attrs?.language).toBeNull();
		// However a block came to hold one, it is drawn with a language class alone.
		const node = schema.nodes.codeBlock.create({ language: 'x confetti' }, schema.text('hi'));
		expect(JSON.stringify(node.type.spec.toDOM!(node))).toContain('"language-x"');
		expect(JSON.stringify(drawn('```js\nhi\n```'))).toContain('"language-js"');
	});

	it("draws a mention's user ID as data alone, never an element's own ID", () => {
		const spec = JSON.stringify(drawnInline('@[x](user:main) hi'));
		expect(spec).toContain('"data-user-id":"main"');
		expect(spec).not.toMatch(/"id":/);
		expect(spec).not.toMatch(/"name":/);
		// An ID that is not one is no mention when written.
		expect(
			serializeComment({
				type: 'doc',
				content: [
					{
						type: 'paragraph',
						content: [{ type: 'mention', attrs: { id: 'a b"', name: 'Eve_X' } }]
					}
				]
			})
		).toBe('@Eve\\_X');
	});

	it('shows a comment with too much emphasis, or quotes too deep, as its words', () => {
		// The slowest kind of text for the reader, just past the limit, is quick.
		const slow = '*a '.repeat(MAX_EMPHASIS + 1);
		const t = performance.now();
		parseComment(slow);
		expect(performance.now() - t).toBeLessThan(200);
		// Past the limit, even emphasis that reads shows as the words typed.
		const busy = '*a* '.repeat(MAX_EMPHASIS / 2 + 1);
		expect(text(parseComment(busy)) === busy).toBe(true);
		expect(types('*a* '.repeat(MAX_EMPHASIS / 2 - 1))).toEqual(['paragraph']);
		expect(JSON.stringify(parseComment('*a* '.repeat(MAX_EMPHASIS / 2 - 1)))).toContain('italic');
		const deep = '>'.repeat(20000) + ' x\nline two';
		expect(() => parseComment(deep)).not.toThrow();
		expect(text(parseComment(deep))).toBe('>'.repeat(20000) + ' x\nline two');
	});
});

describe('references in comments', () => {
	const task = '0192f0a0-0000-7000-8000-000000000001';
	const page = '0192f0a0-0000-7000-8000-000000000002';
	it('are stored without a title, as "task" or "page"', () => {
		const doc = parseComment(
			`See **[Beds](/?task=${task})** and [Guide › Soil](/wiki?page=${page}#soil), [web](https://example.com)`
		);
		expect(serializeComment(storeReferences(doc))).toBe(
			`See [**task**](/?task=${task}) and [page](/wiki?page=${page}#soil), [web](https://example.com)`
		);
		// A path of another site is no reference.
		const away = parseComment(`[Beds](/\\evil.example/?task=${task})`);
		expect(serializeComment(storeReferences(away))).toContain('[Beds]');
	});

	it('show the title now, and the section it goes to, only to who can open it', () => {
		const titleOf = (t: { id: string }) => (t.id === page ? 'Planting guide' : undefined);
		const sectionOf = (_: string, slug: string) => (slug === 'soil' ? 'Soil' : undefined);
		const at = { kind: 'page' as const, id: page };
		expect(referenceWords(at, `/wiki?page=${page}#soil`, 'page', titleOf, sectionOf)).toBe(
			'Planting guide › Soil'
		);
		// From before: the section it was sent with, once the heading has gone.
		expect(referenceWords(at, `/wiki?page=${page}#gone`, 'Guide › Old', titleOf, sectionOf)).toBe(
			'Planting guide › Old'
		);
		expect(
			referenceWords({ kind: 'task', id: task }, `/?task=${task}`, 'Secret', titleOf)
		).toBeNull();
	});
});

describe('names typed out in full', () => {
	const people = [
		{ userId: 'u-dana', name: 'Dana_Lee' },
		{ userId: 'u-bo', name: 'Bo' },
		{ userId: 'u-sam', name: 'Sam' },
		{ userId: 'u-sam2', name: 'Sam' }
	];
	const para = (...content: JSONContent[]): JSONContent => ({
		type: 'doc',
		content: [{ type: 'paragraph', content }]
	});
	it('mention whoever alone has that name, in words, before the Markdown escapes them', () => {
		const doc = mentionTyped(
			para({ type: 'text', text: 'Ask @Dana_Lee and @Bo, not @Sam.' }),
			people
		);
		expect(serializeComment(doc)).toBe(
			'Ask @[Dana_Lee](user:u-dana) and @[Bo](user:u-bo), not @Sam.'
		);
	});
	it('never inside code', () => {
		const doc: JSONContent = {
			type: 'doc',
			content: [
				{
					type: 'paragraph',
					content: [{ type: 'text', text: '@Bo', marks: [{ type: 'code' }] }]
				},
				{ type: 'codeBlock', content: [{ type: 'text', text: '@Bo' }] }
			]
		};
		expect(serializeComment(mentionTyped(doc, people))).toBe('`@Bo`\n\n```\n@Bo\n```');
		// Nor straight after a word: an address is no mention.
		expect(serializeComment(mentionTyped(para({ type: 'text', text: 'me@Bo' }), people))).toBe(
			'me@Bo'
		);
	});
});

describe('images in a comment', () => {
	const own = '/api/v1/workspaces/ws-1/attachments/att-1/file';
	it('reads an image of this Mila as one, and any other as the words typed', () => {
		const doc = parseComment(`Look ![the beds](${own}) and ![x](https://example.com/p.png)`);
		const inline = doc.content![0].content!;
		expect(inline.map((n) => n.type)).toEqual(['text', 'image', 'text']);
		expect(inline[1].attrs).toMatchObject({ src: own, alt: 'the beds' });
		expect(inline[2].text).toBe(' and ![x](https://example.com/p.png)');
		// A path of this Mila that is no attachment is words too.
		expect(types('![x](/api/v1/me)')).toEqual(['paragraph']);
		expect(parseComment('![x](/api/v1/me)').content![0].content![0].type).toBe('text');
		expect(serializeComment(doc)).toContain(`![the beds](${own})`);
	});

	it("shows only its task's or page's own files, the rest as their words", () => {
		const doc = parseComment(`![the beds](${own})`);
		const shown = imagesShown(doc, (src) => src === own);
		expect(shown).toBe(doc);
		const hidden = imagesShown(doc, () => false);
		expect(hidden.content![0].content).toEqual([{ type: 'text', text: `![the beds](${own})` }]);
		// Another workspace's attachment never shows, whatever the rule says.
		const odd: JSONContent = {
			type: 'doc',
			content: [
				{
					type: 'paragraph',
					content: [{ type: 'image', attrs: { src: 'https://x.test/a.png', alt: 'a' } }]
				}
			]
		};
		expect(imagesShown(odd, () => true).content![0].content![0].type).toBe('text');
	});

	it("takes the notes' size marker right after an image, and writes it back", () => {
		for (const size of [10, 37, 50, 100]) {
			const body = `Look ![the beds](${own})<!-- mila:image ${size} --> here`;
			const inline = parseComment(body).content![0].content!;
			expect(inline.map((n) => n.type)).toEqual(['text', 'image', 'text']);
			expect(inline[1].attrs).toMatchObject({ src: own, size });
			expect(inline[2].text).toBe(' here');
			expect(serializeComment(parseComment(body))).toBe(body);
			// The marker from before, with a side, reads the same.
			const before = `Look ![the beds](${own})<!-- mila:image ${size} center --> here`;
			expect(serializeComment(parseComment(before))).toBe(body);
		}
		// Its width alone: a side is read and left, written back without one.
		const side = parseComment(`![b](${own})<!-- mila:image 40 right -->`);
		expect(schema.nodeFromJSON(side).firstChild!.firstChild!.attrs).toEqual({
			src: own,
			alt: 'b',
			size: 40
		});
		expect(serializeComment(side)).toBe(`![b](${own})<!-- mila:image 40 -->`);
		// Neither a size nor a side: nothing to write.
		expect(serializeComment(parseComment(`![b](${own})<!-- mila:image auto left -->`))).toBe(
			`![b](${own})`
		);
		// Drawn at that share of the comment's width.
		expect(drawnInline(`![b](${own})<!-- mila:image 40 center -->`)).toEqual([
			'img',
			{ src: own, alt: 'b', 'data-size': 40, style: 'width: 40%' }
		]);
		expect(drawnInline(`![b](${own})`)).toEqual(['img', { src: own, alt: 'b' }]);
	});

	it('leaves the marker as words anywhere else, with odd sizes, and with any other HTML', () => {
		const words = (body: string) => {
			const doc = parseComment(body);
			expect(JSON.stringify(doc)).not.toContain('"size":');
			return text(doc);
		};
		expect(words('Text <!-- mila:image 25 left --> here')).toBe(
			'Text <!-- mila:image 25 left --> here'
		);
		// After an image that shows as its words, and before one.
		expect(words('![x](https://example.com/p.png)<!-- mila:image 50 center -->')).toBe(
			'![x](https://example.com/p.png)<!-- mila:image 50 center -->'
		);
		expect(text(parseComment(`<!-- mila:image 50 center -->![b](${own})`))).toBe(
			'<!-- mila:image 50 center -->'
		);
		for (const odd of ['0', '9', '101', '50.5', 'half', '050']) {
			const body = `![b](${own})<!-- mila:image ${odd} center -->`;
			const inline = parseComment(body).content![0].content!;
			expect(inline[0].attrs?.size ?? null).toBeNull();
			expect(inline[1].text).toBe(`<!-- mila:image ${odd} center -->`);
		}
		for (const html of ['<!-- mila:columns -->', '<!-- note -->', '<b>x</b>', '<img src=x>']) {
			const inline = parseComment(`![b](${own})${html}`).content![0].content!;
			expect(inline[0].attrs?.size ?? null).toBeNull();
			expect(inline[1].text).toBe(html);
		}
		// The line under it stays words: a comment's image has no caption.
		const under = parseComment(`![b](${own})<!-- mila:image 50 center -->\n*Beds*`);
		expect(under.content![0].content!.map((n) => n.type)).toEqual(['image', 'hardBreak', 'text']);
		expect(marks(`![b](${own})<!-- mila:image 50 center -->\n*Beds*`).Beds).toEqual(['italic']);
	});

	it('keeps the size in the words of an image it may not show', () => {
		const doc = parseComment(`![b](${own})<!-- mila:image 30 center -->`);
		expect(imagesShown(doc, () => false).content![0].content).toEqual([
			{ type: 'text', text: `![b](${own})<!-- mila:image 30 -->` }
		]);
	});
});

describe('page comments from before', () => {
	it('keep their references to pages, with the title now', () => {
		// A page's comment was plain text, its references stored with their titles.
		const body =
			'See [Old title](/wiki?ws=w1&page=0192f0a0-0000-7000-8000-00000000000a#soil) and @[Ana](user:u-1)\nthanks';
		const doc = parseComment(body);
		const shown = labelReferences(doc, (t, href, stored) =>
			t.kind === 'page' && t.id === '0192f0a0-0000-7000-8000-00000000000a'
				? (referenceWords(
						t,
						href,
						stored,
						() => 'Beds',
						() => 'Soil'
					) ?? '')
				: stored
		);
		expect(text(shown)).toBe('See Beds › Soil and @Ana\nthanks');
	});
});
