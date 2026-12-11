// Typing refused and taken back by the engine (#push): in a page that was
// locked before it reached the server, in a document too large to take
// more, or in a row the server refused for what it held (docRefusal.ts).
// The document's editor builds it again from its rows, and a message
// offers what was typed, as Markdown, to copy. Loaded only when that happens.
import { copyText } from '../clipboard';
import { toasts } from '../toasts.svelte';
import { resetDoc } from './docResets.svelte';

/**
 * docs are the documents (`page:<id>`, `task:<id>`) whose typing was
 * refused, each with its rows (base64 updates) as this device had them
 * before; why is the server's refusal.
 */
export function lockedOut(docs: Map<string, string[]>, why: string) {
	for (const key of docs.keys()) resetDoc(key);
	// One document's at a time: a push holds one document's typing, almost always.
	const updates = [...docs.values()][0] ?? [];
	toasts.show(`Your changes could not be saved. ${why}`, {
		tone: 'error',
		sticky: true,
		closable: true,
		action: {
			label: 'Copy my changes',
			run: () =>
				void import('../docs/docMarkdown')
					.then(({ markdownOfUpdates }) => copyText(markdownOfUpdates(updates)))
					.then(() => toasts.show('Your changes are copied, as Markdown'))
		}
	});
}
