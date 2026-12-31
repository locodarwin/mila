// A limit on what a table in Markdown may ask for. Each of its rows gets as many cells as it is
// wide, whatever is written there, so a few thousand characters could ask for millions and
// freeze the page. The package reads with the parser that everything shares, so it is set there.
import { marked, Tokenizer, type Tokens } from 'marked';

/** How many cells the tables of one text may have together, as on the server (maxCells). */
const MAX_CELLS = 50_000;
/** A header this long that makes no table is taken as words at once. */
const LONG = 1000;
const read = new WeakMap<object, number>();

marked.use({
	tokenizer: {
		table(src) {
			if (!this.rules.block.table.test(src)) return undefined;
			const end = src.search(/\n[ \t]*(?:\n|$)/);
			const raw = end < 0 ? src : src.slice(0, end);
			const lines = raw.split('\n');
			const all = (read.get(this.lexer) ?? 0) + (lines[1] ?? '').split('|').length * lines.length;
			const table = all > MAX_CELLS ? undefined : Tokenizer.prototype.table.call(this, src);
			if (table) read.set(this.lexer, all);
			if (table || (all <= MAX_CELLS && lines[0].length < LONG)) return table;
			// As words, all of it: left to the parser, each letter of the header would be tried as
			// the start of a table again, reading the rest of the text every time.
			const words = { type: 'paragraph', raw, text: raw, tokens: this.lexer.inline(raw) };
			return words as Tokens.Generic as Tokens.Table;
		}
	}
});
