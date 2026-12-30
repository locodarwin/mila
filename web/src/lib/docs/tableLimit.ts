// A limit on what a table in Markdown may ask for. Each of its rows gets as many cells as it is
// wide, whatever is written there, so a few thousand characters could ask for millions and
// freeze the page. The package reads with the parser that everything shares, so it is set there.
import { marked } from 'marked';

/** How many cells the tables of one text may have together, as on the server (maxCells). */
const MAX_CELLS = 50_000;
const read = new WeakMap<object, number>();

marked.use({
	tokenizer: {
		/** False leaves the table to the parser's own reader; undefined leaves it as words. */
		table(src) {
			if (!this.rules.block.table.test(src)) return undefined;
			const end = src.search(/\n[ \t]*(?:\n|$)/);
			const lines = (end < 0 ? src : src.slice(0, end)).split('\n');
			const all = (read.get(this.lexer) ?? 0) + (lines[1] ?? '').split('|').length * lines.length;
			if (all > MAX_CELLS) return undefined;
			read.set(this.lexer, all);
			return false;
		}
	}
});
