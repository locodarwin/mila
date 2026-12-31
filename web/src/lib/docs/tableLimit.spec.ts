import { expect, it } from 'vitest';
import { parseMarkdown } from './vectors';

const wide = (cols: number, rows: number) =>
	`${'a|'.repeat(cols)}\n${'-|'.repeat(cols)}\n${'b\n'.repeat(rows)}`;

it('leaves a table that asks for far more cells than it has words as words', () => {
	const read = JSON.stringify(parseMarkdown(`Before.\n\n${wide(3000, 6000)}\nAfter.`));
	expect(read).not.toContain('"table"');
	expect(read).toContain('After.');
	expect(JSON.stringify(parseMarkdown(wide(5, 200)))).toContain('"table"');
});

it('reads a long text with such a table, or one that is no table, without going over it again and again', () => {
	const uneven = `${'a|'.repeat(20_000)}\n${'-|'.repeat(19_000)}\n${'b\n'.repeat(40_000)}`;
	for (const text of [wide(20_000, 40_000), uneven]) {
		const start = performance.now();
		const read = JSON.stringify(parseMarkdown(`${text}\nAfter.`));
		// Read once for each letter of the header, it takes minutes.
		expect(performance.now() - start).toBeLessThan(10_000);
		expect(read).not.toContain('"table"');
		expect(read).toContain('After.');
	}
});
