// Comments as Markdown: what a comment may hold (a few of the notes' own nodes and
// marks, and mentions), how it reads and writes Markdown, and how it is drawn. The
// comment box (CommentEditor.svelte) and the comments as shown (CommentText.svelte)
// both build from this, so what is typed is what shows. Loaded only with them.
//
// Comments were plain text before they were Markdown, so they read the way GitHub
// reads comments: a line break is a line break, and nothing in them is HTML. Indented
// code and underlined headings, which plain text makes by accident, are read as text.
//
// A reference to a task or page is stored without its title, as [task](/?task=<id>)
// or [page](<page's address>): the title shows only to those who can open it, and
// always as it is now. Comments from before keep the titles they were sent with.
import {
	getSchema,
	mergeAttributes,
	Node,
	type AnyExtension,
	type JSONContent,
	type NodeViewRenderer
} from '@tiptap/core';
import Image from '@tiptap/extension-image';
import { TaskItem, TaskList } from '@tiptap/extension-list';
import { MarkdownManager } from '@tiptap/markdown';
import { DOMSerializer, Node as PMNode, type Schema } from '@tiptap/pm/model';
import StarterKit from '@tiptap/starter-kit';
import { Marked, Tokenizer, type marked, type Tokens } from 'marked';
import { linkTarget } from '../links';
import { SECTION_MARK, type Person } from '../mentions';
import { attachmentOf } from '../attachmentUrl';
import { Paragraph, SafeCodeBlock, SafeLink } from './extensions';
import { IMAGE_MARKER, imageExtras, imageSize } from './formatting';

/** A user ID as a mention may hold one (mentions.ts, notify.go). */
const USER_ID = /^[A-Za-z0-9-]{1,64}$/;

/** Matches a stored mention at the start: the name in group 1, the user ID in group 2 (mentions.ts). */
const MENTION_AT = /^@\[([^\]\n]{1,100})\]\(user:([A-Za-z0-9-]{1,64})\)/;

/** A name as a mention holds it: one line, no brackets, 100 characters (mentions.ts). */
const clean = (name: string) =>
	String(name)
		.replace(/[[\]\n]/g, ' ')
		.trim()
		.slice(0, 100) || 'Someone';

/**
 * Someone mentioned: stored as @[Name](user:<id>), which the server reads to tell
 * them. Drawn with the ID in data-user-id alone, so no ID becomes an element's own.
 */
export const Mention = Node.create({
	name: 'mention',
	group: 'inline',
	inline: true,
	atom: true,
	selectable: false,
	addAttributes() {
		return {
			id: {
				default: '',
				parseHTML: (el) => {
					const id = el.getAttribute('data-user-id') ?? '';
					return USER_ID.test(id) ? id : '';
				},
				renderHTML: () => ({})
			},
			name: {
				default: '',
				parseHTML: (el) => (el.textContent ?? '').replace(/^@/, ''),
				renderHTML: () => ({})
			}
		};
	},
	parseHTML() {
		return [
			{
				tag: 'span[data-mention]',
				getAttrs: (el) => (USER_ID.test(el.getAttribute('data-user-id') ?? '') ? null : false)
			}
		];
	},
	renderHTML({ node, HTMLAttributes }) {
		const id = String(node.attrs.id ?? '');
		return [
			'span',
			mergeAttributes(HTMLAttributes, {
				class: 'mention',
				'data-mention': '',
				...(USER_ID.test(id) ? { 'data-user-id': id } : {})
			}),
			`@${node.attrs.name}`
		];
	},
	renderText: ({ node }) => `@${node.attrs.name}`,
	markdownTokenName: 'mention',
	markdownTokenizer: {
		name: 'mention',
		level: 'inline',
		start: (src) => src.indexOf('@['),
		tokenize(src) {
			const m = MENTION_AT.exec(src);
			if (!m) return undefined;
			return { type: 'mention', raw: m[0], name: m[1], id: m[2] };
		}
	},
	parseMarkdown(token, h) {
		return h.createNode('mention', { id: token.id, name: token.name });
	},
	renderMarkdown(node: JSONContent) {
		const id = String(node.attrs?.id ?? '');
		const name = clean(node.attrs?.name);
		// Without an ID it tells nobody: only the name stays, escaped as words.
		return USER_ID.test(id)
			? `@[${name}](user:${id})`
			: `@${name.replace(/([\\`*_[\]~<&])/g, '\\$1')}`;
	}
});

/**
 * An image in a comment: one of its task's or page's own files, at a size if
 * given one (the notes' marker after it, its width alone: no side or caption).
 * Any other image shows as the words written.
 */
const CommentImage = Image.extend({
	addAttributes() {
		return {
			src: { default: null },
			alt: { default: null },
			size: {
				default: null,
				parseHTML: (el) => imageSize(Number(el.getAttribute('data-size'))),
				renderHTML: (a) =>
					imageSize(a.size) ? { 'data-size': a.size, style: `width: ${a.size}%` } : {}
			}
		};
	},
	renderMarkdown(node, helpers, context) {
		const size = imageSize(node.attrs?.size);
		return this.parent!(node, helpers, context) + (size ? imageExtras({ size }) : '');
	}
});

/**
 * What a comment may hold: text with bold, italic, strikethrough, code and links;
 * headings, lists, checklists, quotes, code blocks and dividers; mentions; and
 * images of its task's or page's files. The notes' own nodes, so a comment looks
 * like notes do.
 */
export function commentExtensions(views: { image?: NodeViewRenderer } = {}): AnyExtension[] {
	return [
		StarterKit.configure({ codeBlock: false, paragraph: false, link: false, underline: false }),
		SafeLink.configure({ openOnClick: false, autolink: true }),
		Paragraph.configure({ captions: false }),
		SafeCodeBlock,
		TaskList,
		TaskItem.configure({
			nested: true,
			a11y: { checkboxLabel: (node) => node.textContent.trim() || 'Checklist item' }
		}),
		Mention,
		// In the box, an image is drawn with its handles to resize it (imageView.ts).
		(views.image
			? CommentImage.extend({ addNodeView: () => views.image! })
			: CommentImage
		).configure({ inline: true })
	];
}

const ENTITIES: Record<string, string> = { amp: '&', lt: '<', gt: '>', quot: '"', '#39': "'" };

/**
 * A Markdown reader of its own for comments (the notes' is shared): GitHub's
 * Markdown with a line break kept as one, and no HTML, tables, indented code,
 * underlined headings, or images but those of an attachment of this Mila,
 * which stay as the words typed. Whether an attachment's image shows is for
 * where the comment is (imagesShown).
 */
export function commentMarked(): typeof marked {
	const m = new Marked({ gfm: true, breaks: true });
	// An address written out has its & as &amp; in the Markdown, as words do; a
	// link goes to the address itself.
	const address = (t: Tokens.Link | undefined) => {
		if (t?.href) t.href = t.href.replace(/&(amp|lt|gt|quot|#39);/g, (_, e: string) => ENTITIES[e]);
		return t;
	};
	m.use({
		tokenizer: {
			url(src) {
				return address(Tokenizer.prototype.url.call(this, src) as Tokens.Link | undefined);
			},
			html: () => undefined,
			tag: () => undefined,
			table: () => undefined,
			lheading: () => undefined,
			code: () => undefined
		},
		extensions: [
			{
				// The notes' marker giving an image its size, read whole so that the
				// paragraph can take it up right after an image (imageMarkers); anywhere
				// else it stays the words written. No other HTML is read.
				name: 'imageMarker',
				level: 'inline',
				start: (src: string) => src.indexOf('<!-- mila:image '),
				tokenizer(src: string) {
					const m = IMAGE_MARKER.exec(src);
					return m ? { type: 'text', raw: m[0], text: m[0] } : undefined;
				}
			},
			{
				name: 'imageWords',
				level: 'inline',
				start: (src: string) => src.indexOf('!['),
				tokenizer(src: string) {
					const m = /^!\[[^\]\n]*\]\(([^)\n]*)\)/.exec(src);
					// An attachment's image is read as one; anything else as its words.
					if (!m || attachmentOf(m[1])) return undefined;
					return { type: 'text', raw: m[0], text: m[0] };
				}
			}
		]
	});
	// An instance of its own, which the Markdown reader takes in the global's place.
	return m as unknown as typeof marked;
}

let shared: { manager: MarkdownManager; schema: Schema; serializer: DOMSerializer } | null = null;
/** One reader and schema for every comment shown. */
function parts() {
	if (!shared) {
		const extensions = commentExtensions();
		const schema = getSchema(extensions);
		shared = {
			manager: new MarkdownManager({ marked: commentMarked(), extensions }),
			schema,
			serializer: DOMSerializer.fromSchema(schema)
		};
	}
	return shared;
}

/**
 * The most `*` and `_` a comment may have and still be read as Markdown. Reading
 * emphasis takes time that grows with the square of their count, and this many
 * take about 50 ms at worst; a comment with more shows as the words typed.
 */
export const MAX_EMPHASIS = 1000;

/** Whether a comment has more emphasis marks than are read as Markdown. */
export const tooBusy = (body: string) => {
	let n = 0;
	for (let i = 0; i < body.length; i++) {
		const c = body.charCodeAt(i);
		if ((c === 42 || c === 95) && ++n > MAX_EMPHASIS) return true;
	}
	return false;
};

/** A comment as its words alone: paragraphs at blank lines, its line breaks kept. */
export function plainDoc(body: string): JSONContent {
	const paragraphs = body
		.replace(/\r\n?/g, '\n')
		.split(/\n{2,}/)
		.map((p): JSONContent => {
			const content: JSONContent[] = [];
			p.split('\n').forEach((line, i) => {
				if (i > 0) content.push({ type: 'hardBreak' });
				if (line) content.push({ type: 'text', text: line });
			});
			return { type: 'paragraph', content };
		});
	return { type: 'doc', content: paragraphs };
}

const read = new Map<string, JSONContent>();
/**
 * A comment as a document, kept for the comments shown again. One that cannot be
 * read as Markdown (too many emphasis marks, quotes nested too deep for the reader)
 * is its words alone.
 */
export function parseComment(body: string): JSONContent {
	let doc = read.get(body);
	if (!doc) {
		if (tooBusy(body)) doc = plainDoc(body);
		else {
			try {
				doc = parts().manager.parse(body);
				parts().schema.nodeFromJSON(doc).check();
			} catch {
				doc = plainDoc(body);
			}
		}
		if (read.size > 500) read.clear();
		read.set(body, doc);
	}
	return doc;
}

/** A document as a comment's Markdown, without the blank lines an editor leaves at its end. */
export function serializeComment(doc: JSONContent): string {
	return parts()
		.manager.serialize(doc)
		.replace(/(\s|&nbsp;)+$/, '');
}

/**
 * The document with each image it may not show as the words written: a comment
 * shows only the images of its own task's or page's files (shows), never one
 * from another site, which would tell that site who reads it.
 */
export function imagesShown(doc: JSONContent, shows: (src: string) => boolean): JSONContent {
	const walk = (n: JSONContent): JSONContent => {
		if (!n.content) return n;
		let changed = false;
		const content = n.content.map((c): JSONContent => {
			if (c.type === 'image') {
				const src = String(c.attrs?.src ?? '');
				if (attachmentOf(src) && shows(src)) return c;
				changed = true;
				const size = imageSize(c.attrs?.size);
				return {
					type: 'text',
					text: `![${c.attrs?.alt ?? ''}](${src})${size ? imageExtras({ size }) : ''}`
				};
			}
			const next = walk(c);
			if (next !== c) changed = true;
			return next;
		});
		return changed ? { ...n, content } : n;
	};
	return walk(doc);
}

/**
 * A comment drawn as the notes are, by the same nodes: no HTML of its own
 * reaches the page. Its images show where shows says they may.
 */
export function renderComment(
	body: string,
	document: Document,
	shows: (src: string) => boolean = () => false
): DocumentFragment {
	const { schema, serializer } = parts();
	let node: PMNode;
	try {
		node = schema.nodeFromJSON(imagesShown(parseComment(body), shows));
		node.check();
	} catch {
		node = schema.nodeFromJSON(plainDoc(body));
	}
	return serializer.serializeFragment(node.content, { document }) as DocumentFragment;
}

/** Whether two documents say the same, as a comment would store them. */
export function sameComment(a: JSONContent, b: JSONContent): boolean {
	const { schema } = parts();
	try {
		return schema.nodeFromJSON(storeReferences(a)).eq(schema.nodeFromJSON(storeReferences(b)));
	} catch {
		return false;
	}
}

// References.

export type Target = { kind: 'page' | 'task'; id: string };

/** What a link refers to: a task or page of this Mila, by its path, as references are stored. */
export function referenceOf(href: string): Target | null {
	if (!href.startsWith('/') || href.startsWith('//') || /[\\\s]/.test(href)) return null;
	return linkTarget(href);
}

type Linked = { href: string };
const linkedTo = (n: JSONContent): Linked | null => {
	if (n.type !== 'text') return null;
	const mark = n.marks?.find((m) => m.type === 'link');
	const href = typeof mark?.attrs?.href === 'string' ? mark.attrs.href : '';
	return mark && referenceOf(href) ? { href } : null;
};

/**
 * The document with each reference's words given anew: the words linked to one
 * task or page, side by side, become one run of words, linked.
 */
export function labelReferences(
	doc: JSONContent,
	words: (target: Target, href: string, stored: string) => string
): JSONContent {
	const walk = (n: JSONContent): JSONContent => {
		if (!n.content) return n;
		const out: JSONContent[] = [];
		for (let i = 0; i < n.content.length; i++) {
			const link = linkedTo(n.content[i]);
			if (!link) {
				out.push(walk(n.content[i]));
				continue;
			}
			const marks = n.content[i].marks;
			let stored = '';
			while (i < n.content.length && linkedTo(n.content[i])?.href === link.href)
				stored += n.content[i++].text ?? '';
			i--;
			const text = words(referenceOf(link.href)!, link.href, stored) || stored || 'link';
			out.push({ type: 'text', text, marks });
		}
		return { ...n, content: out };
	};
	return walk(doc);
}

/** References as they are stored: "task" or "page" for words, never a title. */
export const storeReferences = (doc: JSONContent) => labelReferences(doc, (t) => t.kind);

/**
 * A reference's words for someone: the title now, with the section it goes to,
 * or null for what they cannot open. The section is the page's heading now, or
 * for a comment from before, the one it was sent with.
 */
export function referenceWords(
	target: Target,
	href: string,
	stored: string,
	titleOf: (t: Target) => string | undefined,
	sectionOf?: (pageId: string, slug: string) => string | undefined
): string | null {
	const title = titleOf(target);
	if (title === undefined) return null;
	const hash = href.includes('#') ? href.slice(href.indexOf('#') + 1) : '';
	if (!hash || target.kind !== 'page') return title;
	let slug = hash;
	try {
		slug = decodeURIComponent(hash);
	} catch {
		// As written.
	}
	const section =
		sectionOf?.(target.id, slug) ??
		(stored.includes(SECTION_MARK) ? stored.split(SECTION_MARK).pop() : undefined);
	return section ? title + SECTION_MARK + section : title;
}

// Mentions typed out.

/**
 * The document with each name typed out in full after @ made a mention, when
 * only one of the people has that name: in words only, never in code. Longer
 * names go first, so "@Dana Lee" is not taken for "@Dana".
 */
export function mentionTyped(doc: JSONContent, people: Person[]): JSONContent {
	const counts = new Map<string, number>();
	for (const p of people) counts.set(clean(p.name), (counts.get(clean(p.name)) ?? 0) + 1);
	const byName = new Map<string, Person>();
	for (const p of people) if (counts.get(clean(p.name)) === 1) byName.set(clean(p.name), p);
	if (!byName.size) return doc;
	const escape = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
	const names = [...byName.keys()].sort((a, b) => b.length - a.length);
	const pattern = new RegExp(
		`(^|[\\s(])@(${names.map(escape).join('|')})(?![\\p{L}\\p{N}_-])`,
		'gu'
	);
	const walk = (n: JSONContent): JSONContent => {
		if (!n.content || n.type === 'codeBlock') return n;
		const out: JSONContent[] = [];
		let before = '';
		for (const child of n.content) {
			if (child.type !== 'text' || child.marks?.some((m) => m.type === 'code')) {
				out.push(walk(child));
				before =
					child.type === 'hardBreak'
						? '\n'
						: child.type === 'text'
							? (child.text ?? '').slice(-1)
							: '\ufffc';
				continue;
			}
			const text = child.text ?? '';
			const src = before + text;
			let at = 0;
			for (const m of src.matchAll(pattern)) {
				const start = m.index + m[1].length - before.length;
				if (start < at) continue;
				if (start > at) out.push({ ...child, text: text.slice(at, start) });
				const p = byName.get(m[2])!;
				out.push({ type: 'mention', attrs: { id: p.userId, name: clean(p.name) } });
				at = start + 1 + m[2].length;
			}
			if (at < text.length) out.push(at ? { ...child, text: text.slice(at) } : child);
			before = text.slice(-1) || before;
		}
		return { ...n, content: out };
	};
	return walk(doc);
}

// Checklists.

/** How many checklist boxes a comment has, in order. */
export function checkCount(body: string): number {
	let n = 0;
	const walk = (c: JSONContent) => {
		if (c.type === 'taskItem') n++;
		c.content?.forEach(walk);
	};
	walk(parseComment(body));
	return n;
}

// A checklist line's box: a bullet, then [ ] or [x]. (A numbered line with a box
// is a numbered line, as GitHub has it.)
const BOX = /^((?:[ \t]*>)*[ \t]*[-*+][ \t]+)\[([ xX])\](?=[ \t]|$)/;
// A fence's line: its quote marks, the fence, and what follows it.
const FENCE = /^(?:[ \t]*>)*[ \t]*(`{3,}|~{3,})(.*)$/;

/** The lines that hold checklist boxes, in order, leaving out code blocks as CommonMark closes them. */
function boxLines(lines: string[]): number[] {
	const boxes: number[] = [];
	let open: string | null = null;
	lines.forEach((line, i) => {
		const f = FENCE.exec(line);
		if (open) {
			// A fence closes with the same mark, at least as long, and nothing after it.
			if (f && f[1][0] === open[0] && f[1].length >= open.length && !f[2].trim()) open = null;
			return;
		}
		// A fence of backticks has none after them.
		if (f && !(f[1][0] === '`' && f[2].includes('`'))) {
			open = f[1];
			return;
		}
		if (BOX.test(line)) boxes.push(i);
	});
	return boxes;
}

/**
 * The comment with its index-th checklist box ticked or not, or null when that
 * cannot be done safely. Only that box's mark changes, so the rest stays as its
 * author wrote it; should the lines and the boxes ever not agree, it is refused
 * rather than the comment written anew.
 */
export function setCheck(body: string, index: number, checked: boolean): string | null {
	if (tooBusy(body)) return null;
	const lines = body.split('\n');
	const boxes = boxLines(lines);
	if (boxes.length !== checkCount(body) || index < 0 || index >= boxes.length) return null;
	const at = boxes[index];
	lines[at] = lines[at].replace(BOX, (_, lead: string) => `${lead}[${checked ? 'x' : ' '}]`);
	return lines.join('\n');
}
