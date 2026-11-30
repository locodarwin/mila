// What a zip is, read in the browser before it is imported (Import and
// export, Bring back a Mila export): a JSON export, with whose workspace it
// holds and what is in it; a CSV export, with its spreadsheets; a Markdown
// export; or none of Mila's. The server tells them apart the same way.
import { parseCsv } from './csv';
import { isMilaCsv, isMilaTime } from './milacsvimport';
import { inflate, readZip, ZipError } from './zip';

export interface Manifest {
	workspace: { id: string; name: string };
	exportedAt: string;
	counts: Record<string, number>;
}

/** One spreadsheet of a CSV export: its file, its rows, and whether it is the time logged. */
export interface Sheet {
	name: string;
	rows: number;
	time: boolean;
	file: File;
}

export type ExportRead =
	| { kind: 'json'; manifest: Manifest }
	| { kind: 'csv'; sheets: Sheet[] }
	| { kind: 'markdown' }
	| { kind: 'other'; why: string };

const MANIFEST_MAX = 1 << 20;
const SHEET_MAX = 20 << 20;
const decode = (b: Uint8Array) => new TextDecoder().decode(b);

/** What the bytes of a zip are. */
export async function readExport(bytes: Uint8Array): Promise<ExportRead> {
	let entries;
	try {
		entries = readZip(bytes);
	} catch (err) {
		const why =
			err instanceof ZipError && err.reason === 'password'
				? 'That zip has a password on it.'
				: "That isn't a zip file. Choose the zip an export made.";
		return { kind: 'other', why };
	}
	const manifest = entries.get('manifest.json');
	if (manifest) {
		try {
			const m = JSON.parse(decode(await inflate(bytes, manifest, MANIFEST_MAX)));
			if (m?.format === 'mila-export' && m.workspace?.id)
				return {
					kind: 'json',
					manifest: {
						workspace: { id: String(m.workspace.id), name: String(m.workspace.name ?? '') },
						exportedAt: String(m.exportedAt ?? ''),
						counts: typeof m.counts === 'object' && m.counts ? m.counts : {}
					}
				};
		} catch {
			// not Mila's manifest; read on
		}
	}
	const sheets: Sheet[] = [];
	let markdown = false;
	for (const [path, e] of entries) {
		const ext = path.toLowerCase().split('.').pop();
		if (ext === 'md' && !markdown) {
			try {
				const head = decode(await inflate(bytes, e, 1 << 20)).slice(0, 64);
				markdown = head.startsWith('---\nid: ');
			} catch {
				// unreadable; not Mila's
			}
		}
		if (ext !== 'csv' || path.includes('/')) continue;
		let text: string;
		try {
			text = decode(await inflate(bytes, e, SHEET_MAX)).replace(/^\uFEFF/, '');
		} catch {
			continue;
		}
		const rows = parseCsv(text);
		const headers = rows[0] ?? [];
		if (!isMilaCsv(headers) && !isMilaTime(headers)) continue;
		sheets.push({
			name: path,
			rows: rows.slice(1).filter((r) => r.some((c) => c.trim())).length,
			time: isMilaTime(headers),
			file: new File([text], path, { type: 'text/csv' })
		});
	}
	if (sheets.some((s) => !s.time))
		return { kind: 'csv', sheets: sheets.sort((a, b) => a.name.localeCompare(b.name)) };
	if (markdown) return { kind: 'markdown' };
	return {
		kind: 'other',
		why: "This zip isn't a Mila export. To bring in work from another app, use From a spreadsheet or another app."
	};
}
