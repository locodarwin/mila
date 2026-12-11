import { describe, expect, it } from 'vitest';
import { docRefusal } from './docRefusal';

describe('docRefusal', () => {
	it('builds a document again for a lock, its size, or a row refused for what it holds', () => {
		expect(docRefusal('doc_update', 'doc_full')).toBe('task');
		expect(docRefusal('page_update', 'doc_full')).toBe('page');
		expect(docRefusal('doc_update', 'doc_refused')).toBe('task');
		expect(docRefusal('page_update', 'doc_refused')).toBe('page');
		expect(docRefusal('page_update', 'page_locked')).toBe('page');
	});

	it('takes back only the row otherwise', () => {
		expect(docRefusal('doc_update', undefined)).toBe('');
		expect(docRefusal('doc_update', 'page_locked')).toBe('');
		expect(docRefusal('task', 'doc_refused')).toBe('');
		expect(docRefusal('page', 'page_locked')).toBe('');
	});
});
