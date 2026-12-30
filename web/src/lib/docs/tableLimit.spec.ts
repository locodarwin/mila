import { expect, it } from 'vitest';
import { parseMarkdown } from './vectors';

const wide = (cols: number, rows: number) =>
	`${'a|'.repeat(cols)}\n${'-|'.repeat(cols)}\n${'b\n'.repeat(rows)}`;

it('leaves a table that asks for far more cells than it has words as words', () => {
	const start = performance.now();
	const read = JSON.stringify(parseMarkdown(`Before.\n\n${wide(3000, 6000)}\nAfter.`));
	expect(performance.now() - start).toBeLessThan(5000);
	expect(read).not.toContain('"table"');
	expect(read).toContain('After.');
	expect(JSON.stringify(parseMarkdown(wide(5, 200)))).toContain('"table"');
});
