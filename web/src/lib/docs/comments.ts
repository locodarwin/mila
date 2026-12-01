// Comments as Markdown: what a comment may hold (a few of the notes' own nodes and
// marks, and mentions), how it reads and writes Markdown, and how it is drawn. The
// comment box (CommentEditor.svelte) and the comments as shown (CommentText.svelte)
// both build from this, so what is typed is what shows. Loaded only with them.
//
// Comments were plain text before they were Markdown, so they read the way GitHub
// reads comments: a line break is a line break, and nothing in them is HTML. Indented
// code and underlined headings, which plain text makes by accident, are read as text.
import {
	getSchema,
	mergeAttributes,
	Node,
	type AnyExtension,
	type JSONContent
} from '@tiptap/core';
import { TaskItem, TaskList } from '@tiptap/extension-list';
import { MarkdownManager } from '@tiptap/markdown';
import { DOMSerializer, Node as PMNode, type Schema } from '@tiptap/pm/model';
import StarterKit from '@tiptap/starter-kit';
import { Marked, Tokenizer, type marked, type Tokens } from 'marked';
import CodeBlockLowlight from '@tiptap/extension-code-block-lowlight';
import { lowlight, Paragraph, SafeLink } from './extensions';

/** Matches a stored mention at the start: the name in group 1, the user ID in group 2 (mentions.ts). */
const MENTION_AT = /^@\[([^\]\n]{1,100})\]\(user:([A-Za-z0-9-]{1,64})\)/;

/** A name as a mention holds it: one line, no brackets, 100 characters (mentions.ts). */
const clean = (name: string) =>
	String(name)
		.replace(/[[\]\n]/g, ' ')
		.trim()
		.slice(0, 100) || 'Someone';

/** Someone mentioned: stored as @[Name](user:<id>), which the server reads to tell them. */
export const Mention = Node.create({
	name: 'mention',
	group: 'inline',
	inline: true,
	atom: true,
	selectable: false,
	addAttributes() {
		return {
			id: { default: '', parseHTML: (el) => el.getAttribute('data-user-id') ?? '' },
			name: { default: '', parseHTML: (el) => (el.textContent ?? '').replace(/^@/, '') }
		};
	},
	parseHTML() {
		return [{ tag: 'span[data-mention]' }];
	},
	renderHTML({ node, HTMLAttributes }) {
		return [
			'span',
			mergeAttributes(HTMLAttributes, {
				class: 'mention',
				'data-mention': '',
				'data-user-id': node.attrs.id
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
		return `@[${clean(node.attrs?.name)}](user:${node.attrs?.id ?? ''})`;
	}
});

/**
 * What a comment may hold: text with bold, italic, strikethrough, code and links;
 * headings, lists, checklists, quotes, code blocks and dividers; and mentions. The
 * notes' own nodes, so a comment looks like notes do.
 */
export function commentExtensions(): AnyExtension[] {
	return [
		StarterKit.configure({ codeBlock: false, paragraph: false, link: false, underline: false }),
		SafeLink.configure({ openOnClick: false, autolink: true }),
		Paragraph,
		CodeBlockLowlight.configure({ lowlight }),
		TaskList,
		TaskItem.configure({
			nested: true,
			a11y: { checkboxLabel: (node) => node.textContent.trim() || 'Checklist item' }
		}),
		Mention
	];
}

const ENTITIES: Record<string, string> = { amp: '&', lt: '<', gt: '>', quot: '"', '#39': "'" };

/**
 * A Markdown reader of its own for comments (the notes' is shared): GitHub's
 * Markdown with a line break kept as one, and no HTML, tables, indented code,
 * underlined headings or images, which stay as the words typed.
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
				name: 'imageWords',
				level: 'inline',
				start: (src: string) => src.indexOf('!['),
				tokenizer(src: string) {
					const m = /^!\[[^\]\n]*\]\([^)\n]*\)/.exec(src);
					return m ? { type: 'text', raw: m[0], text: m[0] } : undefined;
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

const read = new Map<string, JSONContent>();
/** A comment as a document, kept for the comments shown again. */
export function parseComment(body: string): JSONContent {
	let doc = read.get(body);
	if (!doc) {
		try {
			doc = parts().manager.parse(body);
		} catch {
			doc = {
				type: 'doc',
				content: [{ type: 'paragraph', content: [{ type: 'text', text: body }] }]
			};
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

/** A comment drawn as the notes are, by the same nodes: no HTML of its own reaches the page. */
export function renderComment(body: string, document: Document): DocumentFragment {
	const { schema, serializer } = parts();
	let node: PMNode;
	try {
		node = schema.nodeFromJSON(parseComment(body));
		node.check();
	} catch {
		node = schema.node('doc', null, [
			schema.node('paragraph', null, body ? schema.text(body) : [])
		]);
	}
	return serializer.serializeFragment(node.content, { document }) as DocumentFragment;
}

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

// A checklist line's box, outside code: a bullet, then [ ] or [x]. (A numbered
// line with a box is a numbered line, as GitHub has it.)
const BOX = /^((?:[ \t]*>)*[ \t]*[-*+][ \t]+)\[([ xX])\](?=[ \t]|$)/;

/**
 * The comment with its index-th checklist box ticked or not. Only that box's
 * mark changes, so the rest stays as its author wrote it; should the lines and
 * the boxes ever not agree, the comment is written anew from its document.
 */
export function setCheck(body: string, index: number, checked: boolean): string {
	const lines = body.split('\n');
	const boxes: number[] = [];
	let fence: string | null = null;
	lines.forEach((line, i) => {
		const f = /^[ \t]*(?:>[ \t]*)*(`{3,}|~{3,})/.exec(line);
		if (f) {
			if (!fence) fence = f[1][0];
			else if (f[1][0] === fence) fence = null;
			return;
		}
		if (!fence && BOX.test(line)) boxes.push(i);
	});
	if (boxes.length === checkCount(body) && index < boxes.length) {
		const at = boxes[index];
		lines[at] = lines[at].replace(BOX, (_, lead: string) => `${lead}[${checked ? 'x' : ' '}]`);
		return lines.join('\n');
	}
	if (index >= checkCount(body)) return body;
	const doc = structuredClone(parseComment(body));
	let n = 0;
	const walk = (c: JSONContent) => {
		if (c.type === 'taskItem' && n++ === index) c.attrs = { ...c.attrs, checked };
		c.content?.forEach(walk);
	};
	walk(doc);
	return serializeComment(doc);
}
