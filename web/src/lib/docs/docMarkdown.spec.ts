import { describe, expect, it } from 'vitest';
import { markdownOfUpdates } from './docMarkdown';
import { yjsCases } from './vectors';

describe('a live document as Markdown', () => {
	it('writes what its rows hold, as the editor would', () => {
		const one = yjsCases().find((c) => c.name === 'one device')!;
		const md = markdownOfUpdates(one.updates);
		expect(md).toContain('## Plan');
		expect(md).toContain('Buy **cedar** long boards and *screws*.');
	});

	it('keeps what it can read of rows that do not', () => {
		const one = yjsCases().find((c) => c.name === 'one device')!;
		expect(markdownOfUpdates(['not a row', ...one.updates])).toContain('## Plan');
		expect(markdownOfUpdates([])).toBe('');
	});
});
