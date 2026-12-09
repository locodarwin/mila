// Images put in a document or a comment other than through Insert an image:
// pasted (a screenshot, a copied picture, or another site's image address)
// or dropped as files, and images from other sites written or pasted in
// (`![](https://...)` in the Markdown view or a comment, a picture copied
// with a web page). Each goes into the task's or page's files first, so
// the document only ever shows images Mila serves: Mila's server fetches
// another site's image once (uploads.ts, fetchImage). Each goes in with a
// line after it (imageLines.ts). Loaded with the editor and the comment box.
import { Extension, type Editor } from '@tiptap/core';
import type { Node as PMNode } from '@tiptap/pm/model';
import {
	Plugin,
	PluginKey,
	TextSelection,
	type EditorState,
	type Transaction
} from '@tiptap/pm/state';
import { ySyncPluginKey } from '@tiptap/y-tiptap';
import type { DocTarget } from '../sync/docs';
import { toasts } from '../toasts.svelte';
import { imageSource } from '../attachmentUrl';
import { putImageLines, type NewImage } from './imageLines';
import { ownUndoStep } from './imageView';
import {
	altOf,
	fetchImage,
	fileUrl,
	imageAddress,
	offline,
	outsideImage,
	uploadImages
} from '../uploads';

export interface ImageInputOptions {
	ws: string;
	/** The task or page the images go to; none takes no images. */
	target: DocTarget | null;
}

/** A transaction this module made, which it never looks at again. */
const OWN = 'imageInput';

/**
 * A position that follows the edits made while an upload or fetch runs, and
 * the selection as the paste or drop left it, followed the same way. Both
 * stay before anything typed at them meanwhile.
 */
function follow(editor: Editor, pos: number, replaces = false) {
	let at = pos;
	let { anchor, head } = editor.state.selection;
	const moved = ({ transaction }: { transaction: Transaction }) => {
		const m = transaction.mapping;
		at = m.map(at, -1);
		anchor = m.map(anchor, -1);
		head = m.map(head, -1);
	};
	editor.on('transaction', moved);
	return {
		at: () => Math.min(at, editor.state.doc.content.size),
		/** Whether the selection is where the paste or drop left it: nothing typed or clicked since. */
		untouched: () => {
			const s = editor.state.selection;
			return s.anchor === anchor && s.head === head;
		},
		/** Whether the images take the place of the selection, when it is untouched. */
		replaces,
		stop: () => editor.off('transaction', moved)
	};
}

/**
 * Puts images in where a paste or drop was, each with a line after it, as
 * one step to undo. The caret goes to the line after the last one only if
 * the person left it where it was meanwhile.
 */
function insertAt(editor: Editor, place: ReturnType<typeof follow>, images: NewImage[]) {
	if (editor.isDestroyed || !editor.isEditable || !images.length) return;
	const tr = editor.state.tr;
	const untouched = place.untouched();
	// Pasted over a selection, they take its place, as pasted words do: only
	// now that they are here, so a paste that fails leaves the words.
	if (untouched && place.replaces && !tr.selection.empty) tr.deleteSelection();
	const caret = putImageLines(tr, tr.mapping.map(place.at(), -1), images);
	if (caret == null) return;
	if (untouched) tr.setSelection(TextSelection.create(tr.doc, caret)).scrollIntoView();
	editor.view.dispatch(ownUndoStep(editor.state, tr));
}

/** The image files among a paste's or drop's, and whether there were any files at all. */
function filesOf(data: DataTransfer | null): File[] {
	return Array.from(data?.files ?? []);
}

/**
 * Whether a paste is its files: a screenshot or a copied picture has nothing
 * else, or only the picture's own markup. An office program's paste carries
 * its words as well as a picture of them, and the words are what is meant.
 */
function pastesFiles(data: DataTransfer): boolean {
	if (!data.files.length) return false;
	const text = data.getData('text/plain').trim();
	const html = data.getData('text/html');
	return !text || /<img[\s>]/i.test(html);
}

/**
 * Uploads files to the target and puts the images in at pos; pasted, they
 * take the place of what is selected, if it still is.
 */
async function putFiles(
	editor: Editor,
	o: ImageInputOptions,
	files: File[],
	pos: number,
	pasted = false
) {
	if (!o.target) return;
	const place = follow(editor, pos, pasted);
	try {
		const done = await uploadImages(o.ws, o.target, files);
		insertAt(
			editor,
			place,
			done.map((d) => ({ src: fileUrl(o.ws, d.id), alt: altOf(d.name) }))
		);
	} finally {
		place.stop();
	}
}

/** Fetches another site's image into the target and puts it in at pos, or the address as a link. */
async function putAddress(editor: Editor, o: ImageInputOptions, address: string, pos: number) {
	if (!o.target) return;
	const place = follow(editor, pos);
	try {
		const img = await fetchImage(o.ws, o.target, address);
		insertAt(editor, place, [{ src: fileUrl(o.ws, img.id), alt: altOf(img.name) }]);
	} catch (err) {
		toasts.error(reason(err));
		if (!editor.isDestroyed)
			editor
				.chain()
				.insertContentAt(place.at(), {
					type: 'text',
					text: address,
					marks: [{ type: 'link', attrs: { href: address } }]
				})
				.run();
	} finally {
		place.stop();
	}
}

const reason = (err: unknown) =>
	`The image stays a link. ${err instanceof Error ? err.message : 'It could not be fetched.'}`;

/** The other sites' images in a document between two positions, by address. */
function outsideIn(doc: PMNode, from: number, to: number, out: Set<string>) {
	doc.nodesBetween(Math.max(0, from), Math.min(to, doc.content.size), (n) => {
		if (n.type.name === 'image' && typeof n.attrs.src === 'string' && outsideImage(n.attrs.src))
			out.add(n.attrs.src);
	});
}

/** Where the transactions changed the document they end in. */
function changed(trs: readonly Transaction[], doc: PMNode): [number, number][] {
	const ranges: [number, number][] = [];
	trs.forEach((tr, i) => {
		tr.mapping.maps.forEach((map, j) => {
			map.forEach((_a, _b, from, to) => {
				// Carried through the rest of this transaction and the ones after.
				let f = from;
				let t = to;
				for (const m of tr.mapping.maps.slice(j + 1)) {
					f = m.map(f, -1);
					t = m.map(t, 1);
				}
				for (const later of trs.slice(i + 1)) {
					f = later.mapping.map(f, -1);
					t = later.mapping.map(t, 1);
				}
				ranges.push([f, Math.min(t, doc.content.size)]);
			});
		});
	});
	return ranges;
}

/**
 * The image nodes holding src in a document, last first, so that replacing
 * one leaves the positions of the others as they were.
 */
function holding(doc: PMNode, src: string): { pos: number; node: PMNode }[] {
	const found: { pos: number; node: PMNode }[] = [];
	doc.descendants((node, pos) => {
		if (node.type.name === 'image' && node.attrs.src === src) found.push({ pos, node });
	});
	return found.reverse();
}

/** Fetches another site's image put in, and points the images holding it at Mila's copy. */
async function fetchOutside(editor: Editor, o: ImageInputOptions, src: string) {
	if (!o.target) return;
	let next: { src: string } | { error: string };
	try {
		const img = await fetchImage(o.ws, o.target, imageSource(src).href);
		next = { src: fileUrl(o.ws, img.id) };
	} catch (err) {
		next = { error: reason(err) };
	}
	if (editor.isDestroyed) return;
	const { state } = editor;
	const tr = state.tr.setMeta(OWN, true).setMeta('addToHistory', false);
	for (const { pos, node } of holding(state.doc, src)) {
		if ('src' in next) tr.setNodeMarkup(pos, undefined, { ...node.attrs, src: next.src });
		else {
			// The link stays a link, with its words.
			const link = state.schema.marks.link;
			const words = String(node.attrs.alt || '') || src;
			const href = imageSource(src).href;
			tr.replaceWith(
				pos,
				pos + node.nodeSize,
				state.schema.text(words, link && href ? [link.create({ href })] : [])
			);
		}
	}
	if (tr.docChanged) editor.view.dispatch(tr);
	if ('error' in next) toasts.error(next.error);
}

export const ImageInput = Extension.create<ImageInputOptions>({
	name: 'imageInput',
	addOptions() {
		return { ws: '', target: null };
	},
	addProseMirrorPlugins() {
		const editor = this.editor;
		const o = this.options;
		const fetching = new Set<string>();
		return [
			new Plugin({
				key: new PluginKey('imageInput'),
				props: {
					handlePaste(view, event) {
						const data = event.clipboardData;
						if (!data || !o.target || !view.editable) return false;
						if (pastesFiles(data)) {
							event.preventDefault();
							void putFiles(editor, o, filesOf(data), view.state.selection.from, true);
							return true;
						}
						const address = data.getData('text/html')
							? null
							: imageAddress(data.getData('text/plain'));
						if (!address) return false;
						if (offline()) {
							// Pasted as the address it is.
							toasts.error('The image stays a link: adding an image needs a connection.');
							return false;
						}
						event.preventDefault();
						const { from, to } = view.state.selection;
						if (from !== to) view.dispatch(view.state.tr.deleteSelection());
						void putAddress(editor, o, address, view.state.selection.from);
						return true;
					},
					handleDrop(view, event, _slice, moved) {
						const files = filesOf(event.dataTransfer);
						if (moved || !files.length || !o.target || !view.editable) return false;
						event.preventDefault();
						const at =
							view.posAtCoords({ left: event.clientX, top: event.clientY })?.pos ??
							view.state.selection.from;
						void putFiles(editor, o, files, at);
						return true;
					}
				},
				// Another site's image written or pasted in here is fetched once, and
				// what the document holds then points at Mila's copy. One that came
				// from someone else, or was already in the document, is left as it is.
				appendTransaction(trs, before: EditorState, after: EditorState) {
					if (!o.target || !trs.some((tr) => tr.docChanged)) return null;
					if (trs.some((tr) => tr.getMeta(OWN) || tr.getMeta(ySyncPluginKey))) return null;
					const found = new Set<string>();
					for (const [from, to] of changed(trs, after.doc)) outsideIn(after.doc, from, to, found);
					if (!found.size) return null;
					const had = new Set<string>();
					outsideIn(before.doc, 0, before.doc.content.size, had);
					for (const src of found) {
						if (had.has(src) || fetching.has(src)) continue;
						fetching.add(src);
						queueMicrotask(() => {
							void fetchOutside(editor, o, src).finally(() => fetching.delete(src));
						});
					}
					return null;
				}
			})
		];
	}
});
