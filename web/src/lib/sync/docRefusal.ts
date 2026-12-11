/**
 * Which document a push's refusal of a row takes the typing back from
 * (`page` or `task`), or '' when only the row itself is taken back: a
 * locked page (page_locked, LOCKED_CODE in pageLock.ts), a document too
 * large to take more (doc_full), or a row the server refused for what it
 * holds (doc_refused). The device's copy of the document holds the refused
 * row already, so every later row would build on it and be refused too
 * until the document is built again from its rows.
 */
export function docRefusal(entity: string, code: string | undefined): '' | 'page' | 'task' {
	const doc = entity === 'page_update' ? 'page' : entity === 'doc_update' ? 'task' : '';
	if (code === 'doc_full' || code === 'doc_refused' || (code === 'page_locked' && doc === 'page'))
		return doc;
	return '';
}
