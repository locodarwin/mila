// Typing in a page that was locked before it reached the server: refused,
// and taken back by the engine (#push). The page's editor builds its
// document again from the rows, and a message offers what was typed, as
// Markdown, to copy. Loaded only when that happens.
import { copyText } from '../clipboard';
import { toasts } from '../toasts.svelte';
import { resetDoc } from './docResets.svelte';

/**
 * pages are the pages whose typing was refused, each with its document's
 * rows (base64 updates) as this device had them before; why is the
 * server's refusal.
 */
export function lockedOut(pages: Map<string, string[]>, why: string) {
	for (const page of pages.keys()) resetDoc(`page:${page}`);
	// One page's at a time: a push holds one page's typing, almost always.
	const updates = [...pages.values()][0] ?? [];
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
