// A live document's rows as Markdown, as the editor would write it: what a
// device had typed into a page, kept for the person to copy when the
// server took it back (a page locked meanwhile). Loaded only when asked.
import { MarkdownManager } from '@tiptap/markdown';
import { yXmlFragmentToProsemirrorJSON } from '@tiptap/y-tiptap';
import * as Y from 'yjs';
import { fromBase64 } from '../sync/docs';
import { FRAGMENT } from '../sync/liveNotes';
import { docExtensions } from './extensions';

/** The Markdown of a document made of these rows' updates (base64), in order. */
export function markdownOfUpdates(updates: string[]): string {
	const extensions = docExtensions();
	const doc = new Y.Doc();
	for (const u of updates) {
		try {
			Y.applyUpdate(doc, fromBase64(u));
		} catch {
			// A row that does not read leaves the rest as they are.
		}
	}
	const json = yXmlFragmentToProsemirrorJSON(doc.getXmlFragment(FRAGMENT));
	doc.destroy();
	return new MarkdownManager({ extensions }).serialize(json).replace(/\n+$/, '');
}
