// Images put in a document or a comment, each with a line after it: pasted,
// dropped, fetched from an address or chosen in Insert an image. An image
// goes in at its own size, at the left, and stays in its paragraph; what was
// after it moves to a new paragraph under it, where the next words go. Pure
// ProseMirror, so it can be tested without a page. Loaded with the editor.
import type { Node as PMNode, NodeType, Schema } from '@tiptap/pm/model';
import { canSplit } from '@tiptap/pm/transform';
import type { Transaction } from '@tiptap/pm/state';

/** An image to put in: its address and its words. */
export interface NewImage {
	src: string;
	alt: string;
}

/** Whether a node of this type may go at a place, among what is there. */
function fits(doc: PMNode, pos: number, type: NodeType): boolean {
	const $p = doc.resolve(pos);
	return $p.parent.canReplaceWith($p.index(), $p.index(), type);
}

/**
 * Where an image can go at or after pos: pos itself in text that takes
 * images, else right after the block holding it (in a new paragraph), or
 * null if neither.
 */
function placeFor(doc: PMNode, pos: number, schema: Schema): { at: number; wrap: boolean } | null {
	const $p = doc.resolve(pos);
	const image = schema.nodes.image;
	if ($p.parent.inlineContent && fits(doc, pos, image)) return { at: pos, wrap: false };
	const at = $p.parent.inlineContent && $p.depth > 0 ? $p.after() : pos;
	return fits(doc, at, schema.nodes.paragraph) ? { at, wrap: true } : null;
}

/**
 * The start of a new line right after an image that ends at pos: the rest
 * of its paragraph split off, or the empty paragraph after it, or one made
 * there. Null where no line can go (the image is in a heading cell, say).
 */
function lineAfter(tr: Transaction, pos: number): number | null {
	const paragraph = tr.doc.type.schema.nodes.paragraph;
	const $p = tr.doc.resolve(pos);
	if ($p.depth === 0) return null;
	if ($p.parentOffset < $p.parent.content.size) {
		if (!canSplit(tr.doc, pos, 1, [{ type: paragraph }])) return null;
		tr.split(pos, 1, [{ type: paragraph }]);
		return pos + 2;
	}
	const after = $p.after();
	const next = tr.doc.resolve(after).nodeAfter;
	if (next?.type === paragraph && next.content.size === 0) return after + 1;
	if (!fits(tr.doc, after, paragraph)) return null;
	tr.insert(after, paragraph.create());
	return after + 1;
}

/**
 * Puts images in at pos as part of tr, each followed by a line of its own:
 * text after pos moves to the line after the last image. The images have
 * no size or side. Returns the start of the line after the last image, for
 * the caret, or null when no image could go in (tr is then unchanged).
 */
export function putImageLines(tr: Transaction, pos: number, images: NewImage[]): number | null {
	const schema = tr.doc.type.schema;
	const image = schema.nodes.image;
	if (!image || !schema.nodes.paragraph || !images.length) return null;
	let at = Math.max(0, Math.min(pos, tr.doc.content.size));
	let line: number | null = null;
	for (const i of images) {
		const place = placeFor(tr.doc, at, schema);
		if (!place) break;
		const node = image.create({ src: i.src, alt: i.alt });
		if (place.wrap) {
			tr.insert(place.at, schema.nodes.paragraph.create(null, node));
			at = place.at + 1 + node.nodeSize;
		} else {
			tr.insert(place.at, node);
			at = place.at + node.nodeSize;
		}
		line = lineAfter(tr, at);
		// With no line after it, the next image goes beside this one.
		if (line != null) at = line;
	}
	return line ?? (tr.docChanged ? at : null);
}
