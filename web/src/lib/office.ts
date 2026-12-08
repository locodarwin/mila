// Editing Word and Excel files in Files: the editors a server may offer on
// an origin of their own (MILA_EDITOR=wordcraft, off by default), WordCraft for
// .docx and GridCraft for .xlsx, and the rules for their messages.
//
// The app frames the editors' relay page (<origin>/relay.html), cross-origin.
// The relay frames the editor, same origin with it, with ?host=parent, and
// passes on the bridge's messages, only these, only between the app and
// that editor. The editor's side of the bridge is craft-web-host
// (storytold/craft-libs), with the app's name as the prefix of each type:
//
// - `<app>:ready` {version, appVersion, file}: it listens; send the file.
// - `<app>:open` {name, bytes} (from the page): open these bytes as a file.
// - `<app>:save` {name, bytes, saveAs, export?}: every file the app would
//   otherwise download. WordCraft's Save of the opened file is saveAs false
//   under the name it was opened as; Save As (and export to .docx, .odt,
//   .rtf) is saveAs true, and after it the document is that other file;
//   exports to PDF, Markdown, text or PNG are saveAs false under another
//   name. GridCraft always says saveAs false and marks anything but an .xlsx
//   with export true.
// - `<app>:dirty` {dirty}: unsaved changes appeared or went away.
// - `<app>:failed` {error}: the app couldn't start, or couldn't take a file.
//
// Neither app sends a save `id`, so the page never answers `saved`: the
// apps count a save as done once it is posted.

import { extensionOf, type FileKind } from './files';

export type OfficeApp = 'wordcraft' | 'gridcraft';

/** The editor for a kind of file, or null when there is none. */
export function officeAppOf(kind: FileKind): OfficeApp | null {
	if (kind === 'word') return 'wordcraft';
	if (kind === 'excel') return 'gridcraft';
	return null;
}

/** The extension each editor saves its own files as. */
const OWN_EXTENSION: Record<OfficeApp, string> = { wordcraft: 'docx', gridcraft: 'xlsx' };

/** What each editor is called, for the page. */
export const OFFICE_NAMES: Record<OfficeApp, string> = {
	wordcraft: 'WordCraft',
	gridcraft: 'GridCraft'
};

/** The relay page for an editor, framed by the file viewer. */
export function editorUrl(origin: string, app: OfficeApp, author: string): string {
	const q = new URLSearchParams({ app });
	const name = author.trim();
	if (name) q.set('author', name);
	return `${origin}/relay.html?${q}`;
}

/** A message from an editor, as read from its event's data. */
export type OfficeMessage =
	| { kind: 'ready' }
	| { kind: 'save'; name: string; bytes: ArrayBuffer; saveAs: boolean; export: boolean }
	| { kind: 'dirty'; dirty: boolean }
	| { kind: 'failed'; error: string };

/**
 * Reads a message an editor posted, or null for anything else: another
 * app's, a malformed one, or a kind the page doesn't act on (handoff).
 */
export function readMessage(app: OfficeApp, data: unknown): OfficeMessage | null {
	if (typeof data !== 'object' || data === null) return null;
	const m = data as Record<string, unknown>;
	if (typeof m.type !== 'string' || !m.type.startsWith(`${app}:`)) return null;
	switch (m.type.slice(app.length + 1)) {
		case 'ready':
			return { kind: 'ready' };
		case 'save': {
			if (typeof m.name !== 'string' || !(m.bytes instanceof ArrayBuffer)) return null;
			return {
				kind: 'save',
				name: m.name,
				bytes: m.bytes,
				saveAs: m.saveAs === true,
				export: m.export === true
			};
		}
		case 'dirty':
			return typeof m.dirty === 'boolean' ? { kind: 'dirty', dirty: m.dirty } : null;
		case 'failed':
			return { kind: 'failed', error: typeof m.error === 'string' ? m.error : '' };
	}
	return null;
}

/**
 * What a save becomes: a new version of the file open in the editor, or a
 * copy for the person to keep (offered as a download). Only a Save under
 * the name the file was opened with, in the editor's own format, is a
 * version. Save As and exports are copies, and so is every later Save of a
 * document saved under another name, since it carries that name.
 */
export function saveKind(
	app: OfficeApp,
	save: { name: string; saveAs: boolean; export: boolean },
	fileName: string
): 'version' | 'copy' {
	if (save.saveAs || save.export) return 'copy';
	if (extensionOf(save.name) !== OWN_EXTENSION[app]) return 'copy';
	return save.name === bridgeName(fileName) ? 'version' : 'copy';
}

/**
 * A name as the bridge hands it to the app and back: its last part, with no
 * control characters, trimmed, at most 255 characters.
 */
export function bridgeName(name: string): string {
	const last = name.split(/[/\\]/).pop() ?? name;
	return Array.from(last.replace(/\p{Cc}/gu, '').trim())
		.slice(0, 255)
		.join('');
}

/** A file's type for the bytes an editor saved, by its name. */
export function officeMime(name: string, fallback = 'application/octet-stream'): string {
	switch (extensionOf(name)) {
		case 'docx':
			return 'application/vnd.openxmlformats-officedocument.wordprocessingml.document';
		case 'xlsx':
			return 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';
		case 'pdf':
			return 'application/pdf';
		case 'png':
			return 'image/png';
		case 'md':
			return 'text/markdown';
		case 'txt':
			return 'text/plain';
		case 'csv':
			return 'text/csv';
		default:
			return fallback;
	}
}

/** The editors a server offers: their origin, and each one's version. */
export interface OfficeEditors {
	origin: string;
	apps: Partial<Record<OfficeApp, string>>;
}

/**
 * Reads GET /instance's `office`, or null when the server offers none; own
 * is Mila's origin, which the editors' must never be.
 */
export function readEditors(instance: unknown, own: string): OfficeEditors | null {
	if (typeof instance !== 'object' || instance === null) return null;
	const office = (instance as { office?: unknown }).office;
	if (typeof office !== 'object' || office === null) return null;
	const { origin, apps } = office as { origin?: unknown; apps?: unknown };
	if (typeof origin !== 'string' || typeof apps !== 'object' || apps === null) return null;
	let url: URL;
	try {
		url = new URL(origin);
	} catch {
		return null;
	}
	// An origin, and never Mila's own: the editors must not share it.
	if (url.origin !== origin || origin === own) return null;
	if (url.protocol !== 'https:' && url.protocol !== 'http:') return null;
	const out: Partial<Record<OfficeApp, string>> = {};
	for (const app of ['wordcraft', 'gridcraft'] as const) {
		const v = (apps as Record<string, unknown>)[app];
		if (typeof v === 'string') out[app] = v;
	}
	return { origin, apps: out };
}

let editors: Promise<OfficeEditors | null> | null = null;

/**
 * The editors this server offers, or null: off unless the server's admin
 * set them up. Asked once a page load; a failed ask is asked again later.
 */
export function officeEditors(): Promise<OfficeEditors | null> {
	editors ??= fetch('/api/v1/instance')
		.then((res) => (res.ok ? res.json() : null))
		.then((instance) => readEditors(instance, location.origin))
		.catch(() => {
			editors = null;
			return null;
		});
	return editors;
}
