// A Mila CSV export, brought back: its spreadsheets (a project each, and
// one for the Inbox) made into one table with a Project column, Inbox.csv's
// rows naming none, and Mila's own columns matched for the CSV import
// (csvimport.ts). Time logged.csv stays out. Loaded only when such an
// export is chosen: Import and export, Bring back a Mila export, or From a
// spreadsheet or another app, A Mila CSV export.
import { ANY_CSV, type ChosenFile, type Dialect, type Reshaped } from './csvimport';

/** The first headings of every spreadsheet of a task in Mila's CSV export. */
const HEAD = ['ID', 'Title', 'Status', 'Status category'];
/** The first headings of its Time logged.csv. */
const TIME_HEAD = ['Day', 'Person', 'Minutes'];

const startsWith = (headers: string[], head: string[]) =>
	head.every((h, i) => (headers[i] ?? '').replace(/^\uFEFF/, '').trim() === h);

/** Whether a spreadsheet's headings are those of one of Mila's CSV export's projects. */
export const isMilaCsv = (headers: string[]) => startsWith(headers, HEAD);

/** Whether a spreadsheet is a Mila CSV export's Time logged.csv. */
export const isMilaTime = (headers: string[]) => startsWith(headers, TIME_HEAD);

/** The project a spreadsheet of the export holds: its name; none for the Inbox's. */
export const projectOf = (fileName: string) => {
	const name = fileName
		.replace(/^.*\//, '')
		.replace(/\.csv$/i, '')
		.trim();
	return name === 'Inbox' ? '' : name;
};

/** The spreadsheets as one table, each row naming its project; null when they are not Mila's. */
export function readMilaCsv(files: ChosenFile[]): Reshaped | null {
	const sheets = files.filter((f) => f.rows.length && !isMilaTime(f.rows[0]));
	if (!sheets.length || !sheets.every((f) => isMilaCsv(f.rows[0]))) return null;
	// The headings of all of them, in their order: each project's fields are its own.
	const headings: string[] = [];
	for (const f of sheets)
		for (const h of f.rows[0].map((x) => x.replace(/^\uFEFF/, '').trim()))
			if (!headings.includes(h)) headings.push(h);
	const rows: string[][] = [[...headings, 'Project']];
	const where = ['', 'Headings'];
	const several = sheets.length > 1;
	for (const f of sheets) {
		const at = new Map(f.rows[0].map((h, i) => [h.replace(/^\uFEFF/, '').trim(), i]));
		const project = projectOf(f.name);
		f.rows.slice(1).forEach((row, n) => {
			if (!row.some((c) => c.trim())) return;
			rows.push([...headings.map((h) => row[at.get(h) ?? -1] ?? ''), project]);
			where.push(several ? `${f.name}, row ${n + 2}` : `Row ${n + 2}`);
		});
	}
	const left = files
		.filter((f) => f.rows.length && isMilaTime(f.rows[0]))
		.map((f) => ({
			line: rows.length + 1,
			reason: `${f.name} holds time logged, which stays out.`
		}));
	return { rows, where, left };
}

const list = (s: string) =>
	s
		.split(';')
		.map((x) => x.trim())
		.filter(Boolean);

/** Mila's own CSV export, its columns matched to what they are. */
export const MILA_CSV: Dialect = {
	...ANY_CSV,
	app: 'Mila',
	headers: {
		id: 'key',
		parentid: 'parent',
		parent: 'skip',
		statuscategory: 'skip',
		repeat: 'skip',
		createdby: 'skip',
		estimateminutes: 'estimate',
		loggedminutes: 'skip',
		blockedby: 'blockedBy',
		completed: 'completed',
		project: 'project'
	},
	// Labels, people and the tasks one waits for are written "a; b".
	names: list,
	estimate: (s) => (/^\d+$/.test(s.trim()) ? Number(s.trim()) : undefined),
	behind:
		'Repeats and time logged are left out, and comments, checklists, attachments and wiki pages are not in a CSV export',
	reshape: readMilaCsv
};

/**
 * The same, for the export's zip as it downloaded: every spreadsheet in it
 * comes in (Bring back a Mila export lets you choose which).
 */
export const MILA_CSV_ZIP: Dialect = {
	...MILA_CSV,
	readFiles: async (files) => {
		const { readExport } = await import('./milaexport');
		const { parseCsv } = await import('./csv');
		const read = await readExport(new Uint8Array(await files[0].arrayBuffer()));
		if (read.kind !== 'csv') return null;
		const chosen = await Promise.all(
			read.sheets.map(async (s) => ({ name: s.name, rows: parseCsv(await s.file.text()) }))
		);
		return readMilaCsv(chosen);
	}
};
