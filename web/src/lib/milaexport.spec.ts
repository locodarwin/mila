import { describe, expect, it } from 'vitest';
import { zip } from '../../e2e/fixtures/zip';
import { readExport } from './milaexport';

const HEAD = 'ID,Title,Status,Status category,Priority\r\n';

describe('what an export is', () => {
	it('reads a JSON export by its manifest', async () => {
		const read = await readExport(
			zip({
				'manifest.json': JSON.stringify({
					format: 'mila-export',
					version: 3,
					workspace: { id: 'w1', name: 'Home' },
					exportedAt: '2026-11-29T10:00:00Z',
					counts: { task: 4 }
				}),
				'workspace.json': '{}'
			})
		);
		expect(read).toEqual({
			kind: 'json',
			manifest: {
				workspace: { id: 'w1', name: 'Home' },
				exportedAt: '2026-11-29T10:00:00Z',
				counts: { task: 4 }
			}
		});
	});

	it('reads a CSV export, its time logged apart', async () => {
		const read = await readExport(
			zip({
				'Garden.csv': `${HEAD}a,Plant beans,,,\r\nb,Water,,,\r\n`,
				'Inbox.csv': `${HEAD}c,Call the bank,,,\r\n`,
				'Time logged.csv': 'Day,Person,Minutes\r\n2026-11-01,Ada,30\r\n'
			})
		);
		expect(read.kind).toBe('csv');
		if (read.kind !== 'csv') return;
		expect(read.sheets.map((s) => [s.name, s.rows, s.time])).toEqual([
			['Garden.csv', 2, false],
			['Inbox.csv', 1, false],
			['Time logged.csv', 1, true]
		]);
		expect(await read.sheets[0].file.text()).toContain('Plant beans');
	});

	it('knows a Markdown export, and anything else', async () => {
		expect(
			(
				await readExport(
					zip({ 'Garden/Plant beans.md': '---\nid: "a"\ntitle: "Plant beans"\n---\n' })
				)
			).kind
		).toBe('markdown');
		const other = await readExport(zip({ 'notes.md': '# Notes', 'list.csv': 'a,b\r\n1,2\r\n' }));
		expect(other).toMatchObject({
			kind: 'other',
			why: expect.stringMatching(/isn't a Mila export/)
		});
		expect((await readExport(new Uint8Array([1, 2, 3]))).kind).toBe('other');
	});
});
