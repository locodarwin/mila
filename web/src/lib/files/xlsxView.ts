// An Excel workbook as Files shows it (XlsxView.svelte): each visible
// sheet's cells as last saved, a formula's result as Excel kept it, with
// bold, merged cells, column widths and the common number formats, and
// hidden rows, columns and sheets left out. It reads the zip and the XML
// with xlsx.ts, the import's own reader, so nothing is loaded from outside.
// The file is untrusted: parts are inflated up to a limit, and what is drawn
// is capped.

import {
	XlsxError,
	clean,
	columnOf,
	excelDate,
	inflate,
	relations,
	sharedStrings,
	walk,
	zipOf
} from '../xlsx';

export { XlsxError };

/** No part is inflated past this. */
const PART_LIMIT = 50 << 20;
/** What one sheet draws at most. */
export const SHOWN_ROWS = 2_000;
export const SHOWN_COLUMNS = 200;
/** How far a sheet is read at all. */
const MAX_ROWS = 1_048_576;
const MAX_COLUMNS = 16_384;

export interface ViewCell {
	text: string;
	bold: boolean;
	/** Numbers line up on the right, as Excel puts them. */
	number: boolean;
	colspan: number;
	rowspan: number;
}

export interface ViewSheet {
	name: string;
	/** The columns drawn, by their place in the sheet, with their widths in pixels. */
	columns: { index: number; width: number }[];
	/** The rows drawn, by their place; a cell is null where a merged cell covers it. */
	rows: { index: number; cells: (ViewCell | null)[] }[];
	/** How many rows and columns the sheet has with anything in them, hidden ones left out. */
	totalRows: number;
	totalColumns: number;
}

/** A column's letters: 0 is A, 26 is AA. */
export function columnName(i: number): string {
	let s = '';
	for (let n = i + 1; n > 0; n = Math.floor((n - 1) / 26))
		s = String.fromCharCode(65 + ((n - 1) % 26)) + s;
	return s;
}

/** A width in Excel's characters, as pixels. */
const pixels = (chars: number) => Math.max(16, Math.round(chars * 7 + 5));

/** How a cell style shows a number. */
interface Format {
	date: boolean;
	percent: boolean;
	decimals: number | null;
	thousands: boolean;
}

const GENERAL: Format = { date: false, percent: false, decimals: null, thousands: false };

// Excel's own formats that are dates or times.
const DATE_FORMATS = new Set([
	14, 15, 16, 17, 18, 19, 20, 21, 22, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 45, 46, 47, 50, 51,
	52, 53, 54, 55, 56, 57, 58
]);
const BUILT_IN: Record<number, string> = {
	1: '0',
	2: '0.00',
	3: '#,##0',
	4: '#,##0.00',
	9: '0%',
	10: '0.00%',
	37: '#,##0',
	38: '#,##0',
	39: '#,##0.00',
	40: '#,##0.00'
};

/** A format code read for what the view shows: dates, percent, decimals, thousands. */
export function readFormat(code: string): Format {
	const bare = code
		.split(';')[0]
		.replace(/"[^"]*"/g, '')
		.replace(/\[[^\]]*\]/g, '')
		.replace(/\\./g, '');
	if (/[dmyhs]/i.test(bare)) return { ...GENERAL, date: true };
	if (!/[0#?]/.test(bare)) return GENERAL;
	const dot = bare.indexOf('.');
	const decimals = dot < 0 ? 0 : (bare.slice(dot + 1).match(/[0#?]/g) ?? []).length;
	return { date: false, percent: bare.includes('%'), decimals, thousands: bare.includes(',') };
}

/** A number as its format shows it. */
export function formatNumber(n: number, f: Format): string {
	if (f.decimals === null) {
		// General: as many digits as matter, as Excel shows them.
		return String(Number(n.toPrecision(11)));
	}
	const v = f.percent ? n * 100 : n;
	const out = v.toLocaleString('en-US', {
		minimumFractionDigits: f.decimals,
		maximumFractionDigits: f.decimals,
		useGrouping: f.thousands
	});
	return f.percent ? `${out}%` : out;
}

interface Styles {
	formats: Format[];
	bold: boolean[];
}

function readStyles(xml: string): Styles {
	const custom = new Map<number, Format>();
	const fonts: boolean[] = [];
	const formats: Format[] = [];
	const bold: boolean[] = [];
	let inFonts = false;
	let inXfs = false;
	let font: boolean | null = null;
	walk(xml, {
		open(name, a) {
			if (name === 'numFmt' && a.numFmtId)
				custom.set(Number(a.numFmtId), readFormat(a.formatCode ?? ''));
			else if (name === 'fonts') inFonts = true;
			else if (name === 'font' && inFonts) font = false;
			else if (name === 'b' && font !== null) font = a.val !== '0' && a.val !== 'false';
			else if (name === 'cellXfs') inXfs = true;
			else if (name === 'xf' && inXfs) {
				const id = Number(a.numFmtId ?? 0);
				formats.push(
					custom.get(id) ??
						(DATE_FORMATS.has(id)
							? { ...GENERAL, date: true }
							: BUILT_IN[id]
								? readFormat(BUILT_IN[id])
								: GENERAL)
				);
				bold.push(fonts[Number(a.fontId ?? 0)] ?? false);
			}
		},
		close(name) {
			if (name === 'font' && font !== null) {
				fonts.push(font);
				font = null;
			} else if (name === 'fonts') inFonts = false;
			else if (name === 'cellXfs') inXfs = false;
		}
	});
	return { formats, bold };
}

/** The visible sheets of a workbook, each as the view draws it. */
export async function readWorkbook(
	data: ArrayBuffer | Uint8Array,
	{ limit = PART_LIMIT } = {}
): Promise<ViewSheet[]> {
	const bytes = data instanceof Uint8Array ? data : new Uint8Array(data);
	const zip = zipOf(bytes);
	const part = async (path: string): Promise<string | null> => {
		const entry = zip.get(path.replace(/^\/+/, ''));
		if (!entry) return null;
		return new TextDecoder().decode(await inflate(bytes, entry, limit));
	};
	const workbook = await part('xl/workbook.xml');
	if (workbook === null) throw new XlsxError('That file could not be read as an Excel workbook.');
	const rels = relations((await part('xl/_rels/workbook.xml.rels')) ?? '', 'xl/');
	const ofType = (kind: string) =>
		[...rels.values()].find((r) => r.type.endsWith(`/${kind}`))?.target;
	let date1904 = false;
	const sheets: { name: string; target: string }[] = [];
	walk(workbook, {
		open(name, a) {
			if (name === 'workbookPr') date1904 = a.date1904 === '1' || a.date1904 === 'true';
			if (name !== 'sheet' || a.state === 'hidden' || a.state === 'veryHidden') return;
			const id = a['r:id'] ?? Object.entries(a).find(([k]) => k.endsWith(':id'))?.[1];
			const target = id ? rels.get(id)?.target : undefined;
			if (target) sheets.push({ name: clean(a.name ?? ''), target });
		}
	});
	const shared = sharedStrings(
		(await part(ofType('sharedStrings') ?? 'xl/sharedStrings.xml')) ?? ''
	);
	const styles = readStyles((await part(ofType('styles') ?? 'xl/styles.xml')) ?? '');
	const out: ViewSheet[] = [];
	for (const s of sheets) {
		const xml = await part(s.target);
		if (xml !== null) out.push(readSheet(s.name, xml, shared, styles, date1904));
	}
	return out;
}

interface Raw {
	text: string;
	bold: boolean;
	number: boolean;
}

/** A sheet's cells, merges and widths, cut to what is drawn. */
export function readSheet(
	name: string,
	xml: string,
	shared: string[],
	styles: Styles,
	date1904 = false
): ViewSheet {
	const cells = new Map<number, Map<number, Raw>>();
	const hiddenRows = new Set<number>();
	const hiddenCols = new Set<number>();
	const widths = new Map<number, number>();
	const merges: { r0: number; c0: number; r1: number; c1: number }[] = [];
	let defaultWidth = pixels(8.43);
	let lastRow = -1;
	let lastCol = -1;
	let row = -1;
	let next = 0;
	let cell: { col: number; type: string; style: number; value: string } | null = null;
	let inValue = false;
	let inline = false;
	let inText = false;
	let phonetic = 0;
	const bad = () => new XlsxError('That sheet could not be read.');
	walk(xml, {
		open(tag, a) {
			switch (tag) {
				case 'sheetFormatPr':
					if (a.defaultColWidth) defaultWidth = pixels(Number(a.defaultColWidth) || 8.43);
					else if (a.baseColWidth) defaultWidth = pixels((Number(a.baseColWidth) || 8) + 0.71);
					break;
				case 'col': {
					const min = Number(a.min) - 1;
					const max = Math.min(Number(a.max) - 1, MAX_COLUMNS - 1, min + SHOWN_COLUMNS * 4);
					if (!Number.isInteger(min) || min < 0 || !Number.isFinite(max)) break;
					for (let c = min; c <= max; c++) {
						if (a.hidden === '1' || a.hidden === 'true') hiddenCols.add(c);
						else if (a.width) widths.set(c, pixels(Number(a.width) || 0));
					}
					break;
				}
				case 'row':
					row = a.r ? Number(a.r) - 1 : row + 1;
					if (!Number.isInteger(row) || row < 0 || row >= MAX_ROWS) throw bad();
					if (a.hidden === '1' || a.hidden === 'true') hiddenRows.add(row);
					next = 0;
					break;
				case 'c': {
					const col = a.r ? columnOf(a.r) : next;
					if (col < 0 || col >= MAX_COLUMNS) throw bad();
					next = col + 1;
					cell = { col, type: a.t ?? 'n', style: Number(a.s ?? 0), value: '' };
					break;
				}
				case 'v':
					inValue = true;
					break;
				case 'is':
					inline = true;
					break;
				case 't':
					inText = true;
					break;
				case 'rPh':
					phonetic++;
					break;
				case 'mergeCell': {
					const [from, to = from] = (a.ref ?? '').split(':');
					const r0 = Number(from.replace(/^[A-Za-z]+/, '')) - 1;
					const r1 = Number(to.replace(/^[A-Za-z]+/, '')) - 1;
					const c0 = columnOf(from);
					const c1 = columnOf(to);
					if ([r0, r1, c0, c1].every((n) => Number.isInteger(n) && n >= 0) && r1 >= r0 && c1 >= c0)
						merges.push({ r0, c0, r1, c1 });
					break;
				}
			}
		},
		close(tag) {
			if (tag === 'v') inValue = false;
			else if (tag === 'is') inline = false;
			else if (tag === 't') inText = false;
			else if (tag === 'rPh') phonetic--;
			else if (tag === 'c' && cell) {
				const c = cell;
				cell = null;
				if (row < 0) return;
				const shown = cellOf(c, shared, styles, date1904);
				if (!shown.text) return;
				lastRow = Math.max(lastRow, row);
				lastCol = Math.max(lastCol, c.col);
				// Beyond what is drawn only counts.
				if (row >= SHOWN_ROWS * 4 || c.col >= SHOWN_COLUMNS * 4) return;
				let r = cells.get(row);
				if (!r) cells.set(row, (r = new Map()));
				r.set(c.col, shown);
			}
		},
		text(s) {
			if (!cell) return;
			if (inValue || (inline && inText && !phonetic)) cell.value += s;
		}
	});
	for (const m of merges) {
		// A merge reaches as far as it goes, within what is drawn.
		lastRow = Math.max(lastRow, Math.min(m.r1, m.r0 + SHOWN_ROWS));
		lastCol = Math.max(lastCol, Math.min(m.c1, m.c0 + SHOWN_COLUMNS));
	}
	const rowIndexes: number[] = [];
	let totalRows = 0;
	for (let r = 0; r <= lastRow; r++) {
		if (hiddenRows.has(r)) continue;
		totalRows++;
		if (rowIndexes.length < SHOWN_ROWS) rowIndexes.push(r);
	}
	const colIndexes: number[] = [];
	let totalColumns = 0;
	for (let c = 0; c <= lastCol; c++) {
		if (hiddenCols.has(c)) continue;
		totalColumns++;
		if (colIndexes.length < SHOWN_COLUMNS) colIndexes.push(c);
	}
	const rowAt = new Map(rowIndexes.map((r, i) => [r, i]));
	const colAt = new Map(colIndexes.map((c, i) => [c, i]));
	const grid: (ViewCell | null)[][] = rowIndexes.map((r) =>
		colIndexes.map((c) => {
			const raw = cells.get(r)?.get(c);
			return {
				text: raw?.text ?? '',
				bold: raw?.bold ?? false,
				number: raw?.number ?? false,
				colspan: 1,
				rowspan: 1
			};
		})
	);
	for (const m of merges) {
		const at = (lo: number, hi: number, places: Map<number, number>) => {
			const found: number[] = [];
			for (let i = lo; i <= Math.min(hi, lo + SHOWN_ROWS * 4); i++) {
				const p = places.get(i);
				if (p !== undefined) found.push(p);
			}
			return found;
		};
		const rs = at(m.r0, m.r1, rowAt);
		const cs = at(m.c0, m.c1, colAt);
		if (!rs.length || !cs.length || (rs.length === 1 && cs.length === 1)) continue;
		const anchor = grid[rs[0]][cs[0]];
		if (!anchor) continue; // inside another merge
		anchor.rowspan = rs.length;
		anchor.colspan = cs.length;
		for (const r of rs) for (const c of cs) if (r !== rs[0] || c !== cs[0]) grid[r][c] = null;
	}
	return {
		name,
		columns: colIndexes.map((index) => ({ index, width: widths.get(index) ?? defaultWidth })),
		rows: rowIndexes.map((index, i) => ({ index, cells: grid[i] })),
		totalRows,
		totalColumns
	};
}

function cellOf(
	c: { type: string; style: number; value: string },
	shared: string[],
	styles: Styles,
	date1904: boolean
): Raw {
	const bold = styles.bold[c.style] ?? false;
	const v = c.value;
	switch (c.type) {
		case 's':
			return { text: shared[Number(v)] ?? '', bold, number: false };
		case 'str':
		case 'inlineStr':
			return { text: clean(v), bold, number: false };
		case 'b':
			return { text: v.trim() === '1' ? 'TRUE' : v.trim() ? 'FALSE' : '', bold, number: false };
		case 'e':
			// An error Excel kept, such as #DIV/0!, shows as it did there.
			return { text: clean(v).trim(), bold, number: false };
		case 'd':
			return { text: clean(v).trim(), bold, number: false };
		default: {
			const t = v.trim();
			const n = Number(t);
			if (!t || !Number.isFinite(n)) return { text: clean(t), bold, number: false };
			const f = styles.formats[c.style] ?? GENERAL;
			if (f.date) return { text: excelDate(n, date1904) ?? t, bold, number: true };
			return { text: formatNumber(n, f), bold, number: true };
		}
	}
}
