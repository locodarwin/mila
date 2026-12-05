// How the editor draws an image: at the size and on the side it was given,
// with its caption under it, and while it is selected in an editor that can
// be changed, handles to drag it to any size. Task notes, wiki pages and the
// comment box all draw images with this. Loaded with the editor.
import type { Editor, NodeViewRenderer } from '@tiptap/core';
import { closeHistory } from '@tiptap/pm/history';
import { NodeSelection, type EditorState, type Transaction } from '@tiptap/pm/state';
import { announce } from '../announce.svelte';
import { imageSource } from '../attachmentUrl';
import { IMAGE_MIN, imageSize } from './formatting';
import { dragSize } from './imageResize';

/** Where a handle is: an edge, or one of the four corners. */
type Spot = 'edge' | 'nw' | 'ne' | 'sw' | 'se';
const SPOTS: Spot[] = ['edge', 'nw', 'ne', 'sw', 'se'];

/** The block an image sits in, whose width its size is a share of. */
function columnOf(el: HTMLElement): HTMLElement | null {
	for (let p = el.parentElement; p; p = p.parentElement) {
		const display = getComputedStyle(p).display;
		if (!display.startsWith('inline') && display !== 'contents') return p;
	}
	return null;
}

/** The width inside a block's padding: what a percent of it is a percent of. */
function inner(el: HTMLElement): number {
	const s = getComputedStyle(el);
	return el.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight);
}

/** How wide an image drawn here is, as a percent of its column (a fraction for one never sized). */
export function shownPercent(dom: Element | null): number | null {
	if (!(dom instanceof HTMLElement)) return null;
	const column = columnOf(dom);
	const width = column ? inner(column) : 0;
	return width > 0 ? (dom.getBoundingClientRect().width / width) * 100 : null;
}

/**
 * Makes the next change its own undo step, apart from whatever was typed
 * just before: the notes' history (Yjs) and a comment's alike.
 */
export function ownUndoStep(state: EditorState, tr: Transaction): Transaction {
	for (const p of state.plugins) {
		const s = p.getState(state) as { undoManager?: { stopCapturing?: () => void } } | undefined;
		s?.undoManager?.stopCapturing?.();
	}
	return closeHistory(tr);
}

/** The attributes that give an image a size, with a side where it has one (a comment's has none). */
export function sizedAttrs(attrs: Record<string, unknown>, size: number | null) {
	const next: Record<string, unknown> = { ...attrs, size };
	if ('side' in attrs) next.side = size == null ? null : (attrs.side ?? 'center');
	if (size == null && 'caption' in attrs) next.caption = null;
	return next;
}

/** An image, at the size and on the side it was given, with its caption under it. */
export const imageView: NodeViewRenderer = ({ node, editor, getPos }) => {
	let current = node;
	const dom = document.createElement('span');
	dom.className = 'doc-image';
	// The picture and its handles; the caption goes under both.
	const frame = document.createElement('span');
	frame.className = 'doc-image-frame';
	const img = document.createElement('img');
	const caption = document.createElement('span');
	caption.className = 'doc-image-caption';
	// Another site's image is never loaded (it would tell the site who reads the
	// page): it shows as a link with its words, until Mila keeps a copy.
	const link = document.createElement('a');
	link.className = 'doc-image-link';
	link.target = '_blank';
	link.rel = 'noopener noreferrer nofollow';
	const words = document.createElement('span');
	words.className = 'doc-image-words';
	frame.append(img);
	dom.append(frame, caption);

	// Handles, made the first time the image is selected where it can be changed.
	let handles: HTMLElement | null = null;
	let percent: HTMLElement | null = null;
	let dragging: {
		id: number;
		x: number;
		start: number;
		column: number;
		left: boolean;
		centered: boolean;
		size: number;
		moved: boolean;
	} | null = null;

	const shown = () => img.parentNode === frame;
	const sided = () => 'side' in current.attrs;

	/** The size and side as they are drawn: the node's, or the drag's while it lasts. */
	const drawSize = (size: number | null, side: string | null) => {
		if (size == null) {
			dom.removeAttribute('data-size');
			dom.style.removeProperty('width');
		} else {
			dom.setAttribute('data-size', String(size));
			dom.style.width = `${size}%`;
		}
		if (side == null) dom.removeAttribute('data-side');
		else dom.setAttribute('data-side', side);
		if (handles)
			handles.querySelector('[data-at="edge"]')?.classList.toggle('left', side === 'right');
	};

	const draw = () => {
		const a = current.attrs;
		const src = String(a.src ?? '');
		const at = imageSource(src);
		if (at.kind === 'own') {
			if (link.parentNode === frame) link.replaceWith(img);
			if (words.parentNode === frame) words.replaceWith(img);
			img.src = at.href;
		} else {
			img.removeAttribute('src');
			// Another site's is a link to it; anything else, its words alone.
			const out = at.kind === 'outside' ? link : words;
			if (at.kind === 'outside') {
				link.href = at.href;
				link.title = `An image from another site, not shown: ${at.href}`;
			}
			out.textContent = String(a.alt || '') || src;
			for (const other of [img, link, words])
				if (other !== out && other.parentNode === frame) other.replaceWith(out);
		}
		img.alt = a.alt ?? '';
		if (a.title) img.title = a.title;
		else img.removeAttribute('title');
		if (!dragging) drawSize(imageSize(a.size), (a.side as string | null) ?? null);
		caption.textContent = a.caption ?? '';
		caption.hidden = !a.caption;
	};

	function makeHandles() {
		handles = document.createElement('span');
		handles.className = 'doc-image-handles';
		handles.contentEditable = 'false';
		for (const spot of SPOTS) {
			const h = document.createElement('span');
			h.className = 'doc-image-handle';
			h.dataset.at = spot;
			h.title = 'Drag to resize';
			h.addEventListener('pointerdown', (e) => begin(e, spot));
			h.addEventListener('pointermove', move);
			h.addEventListener('pointerup', end);
			h.addEventListener('pointercancel', cancel);
			h.addEventListener('lostpointercapture', cancel);
			handles.append(h);
		}
		percent = document.createElement('span');
		percent.className = 'doc-image-percent';
		percent.setAttribute('aria-hidden', 'true');
		handles.append(percent);
		frame.append(handles);
		drawSize(imageSize(current.attrs.size), (current.attrs.side as string | null) ?? null);
	}

	function begin(e: PointerEvent, spot: Spot) {
		if (e.button !== 0 || !editor.isEditable || !shown()) return;
		e.preventDefault();
		e.stopPropagation();
		const column = columnOf(dom);
		const width = column ? inner(column) : 0;
		if (!(width > 0)) return;
		const start = (dom.getBoundingClientRect().width / width) * 100;
		const size = imageSize(current.attrs.size);
		// An image never sized becomes one, in the middle, as the size tools make it.
		const side = sided() ? ((current.attrs.side as string | null) ?? 'center') : null;
		const left = spot === 'edge' ? side === 'right' : spot === 'nw' || spot === 'sw';
		(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
		dragging = {
			id: e.pointerId,
			x: e.clientX,
			start: size ?? start,
			column: width,
			left,
			centered: side === 'center',
			size: size ?? Math.min(100, Math.max(IMAGE_MIN, Math.round(start))),
			moved: false
		};
		dom.classList.add('resizing');
		drawSize(dragging.size, side);
		if (percent) percent.textContent = `${dragging.size}%`;
	}

	function move(e: PointerEvent) {
		if (!dragging || e.pointerId !== dragging.id) return;
		e.preventDefault();
		const size = dragSize(dragging.start, e.clientX - dragging.x, dragging.column, dragging);
		if (size === dragging.size) return;
		dragging.size = size;
		dragging.moved = true;
		dom.style.width = `${size}%`;
		dom.setAttribute('data-size', String(size));
		if (percent) percent.textContent = `${size}%`;
	}

	function finish() {
		dragging = null;
		dom.classList.remove('resizing');
	}

	function end(e: PointerEvent) {
		if (!dragging || e.pointerId !== dragging.id) return;
		const { size, moved } = dragging;
		finish();
		const pos = typeof getPos === 'function' ? getPos() : undefined;
		// A handle pressed and let go where it was changes nothing.
		if (pos == null || !moved || size === imageSize(current.attrs.size)) {
			draw();
			return;
		}
		// One write, and one step to undo, for the whole drag.
		resizeAt(editor, pos, current.attrs, size);
		announce(`Image size ${size}%`);
	}

	function cancel(e: PointerEvent) {
		if (!dragging || e.pointerId !== dragging.id) return;
		finish();
		draw();
	}

	draw();
	return {
		dom,
		update(next) {
			if (next.type !== current.type) return false;
			current = next;
			draw();
			return true;
		},
		selectNode() {
			dom.classList.add('ProseMirror-selectednode');
			if (editor.isEditable && !handles) makeHandles();
		},
		deselectNode() {
			dom.classList.remove('ProseMirror-selectednode');
		},
		// The handles are the image's own: the editor neither selects nor drags from them.
		stopEvent: (e) => !!handles && handles.contains(e.target as Node),
		ignoreMutation: (m) => m.type !== 'selection',
		destroy() {
			dragging = null;
		}
	};
};

/**
 * Gives the image at a place a size, as one write and one step to undo,
 * keeping it selected (a leaf's new attributes replace it, which would
 * otherwise leave the caret beside it).
 */
function resizeAt(editor: Editor, pos: number, attrs: Record<string, unknown>, size: number) {
	const { state } = editor.view;
	const tr = state.tr.setNodeMarkup(pos, undefined, sizedAttrs(attrs, size));
	if (state.selection instanceof NodeSelection && state.selection.from === pos)
		tr.setSelection(NodeSelection.create(tr.doc, pos));
	editor.view.dispatch(ownUndoStep(state, tr));
}

/** Gives the selected image a size, as one step to undo; false if no image is selected. */
export function resizeSelected(editor: Editor, size: number): boolean {
	const sel = editor.state.selection;
	if (!(sel instanceof NodeSelection) || sel.node.type.name !== 'image') return false;
	resizeAt(editor, sel.from, sel.node.attrs, size);
	return true;
}
