// Files, pure: what kind of file something is and so which viewer opens it,
// the badge it wears, sizes in words, names that don't clash, and the
// tree's paths. The rows are in the replica (Folder, StoredFile); the
// actions in sync/files.ts; the screens in components/files/.

import { formatClock, formatDate } from './dates';
import type { PaletteColor } from './theme/palette';

/** What opens a file: each kind has its viewer, loaded only when one opens. */
export type FileKind =
	| 'pdf'
	| 'image'
	| 'markdown'
	| 'csv'
	| 'text'
	| 'audio'
	| 'video'
	| 'word'
	| 'excel'
	| 'powerpoint'
	| 'other';

/** A file's extension, lower case, without the dot; '' when it has none. */
export function extensionOf(name: string): string {
	const base = name.split('/').pop() ?? name;
	const dot = base.lastIndexOf('.');
	return dot > 0 ? base.slice(dot + 1).toLowerCase() : '';
}

const IMAGES = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'svg', 'avif', 'bmp', 'ico']);
const AUDIO = new Set(['mp3', 'wav', 'ogg', 'oga', 'm4a', 'aac', 'flac', 'opus', 'weba']);
const VIDEO = new Set(['mp4', 'webm', 'ogv', 'mov', 'm4v']);
/** Text and code, by extension, with the language lowlight colors it as (or '' for none). */
export const TEXT_LANGUAGES: Record<string, string> = {
	txt: '',
	log: '',
	text: '',
	json: 'json',
	jsonl: 'json',
	yaml: 'yaml',
	yml: 'yaml',
	toml: 'ini',
	ini: 'ini',
	conf: 'ini',
	cfg: 'ini',
	env: 'bash',
	xml: 'xml',
	html: 'xml',
	htm: 'xml',
	css: 'css',
	scss: 'scss',
	js: 'javascript',
	mjs: 'javascript',
	cjs: 'javascript',
	jsx: 'javascript',
	ts: 'typescript',
	tsx: 'typescript',
	svelte: 'xml',
	go: 'go',
	py: 'python',
	rb: 'ruby',
	rs: 'rust',
	java: 'java',
	kt: 'kotlin',
	c: 'c',
	h: 'c',
	cpp: 'cpp',
	hpp: 'cpp',
	cs: 'csharp',
	php: 'php',
	swift: 'swift',
	sh: 'bash',
	bash: 'bash',
	zsh: 'bash',
	ps1: 'powershell',
	sql: 'sql',
	diff: 'diff',
	patch: 'diff',
	dockerfile: 'dockerfile',
	makefile: 'makefile',
	lua: 'lua',
	r: 'r'
};

/** The kind of a file, by its name first and then its type. */
export function kindOf(name: string, mime = ''): FileKind {
	const ext = extensionOf(name);
	const base = (name.split('/').pop() ?? '').toLowerCase();
	if (ext === 'pdf' || mime === 'application/pdf') return 'pdf';
	if (ext === 'md' || ext === 'markdown' || mime === 'text/markdown') return 'markdown';
	if (ext === 'csv' || ext === 'tsv' || mime === 'text/csv') return 'csv';
	if (ext === 'docx') return 'word';
	if (ext === 'xlsx') return 'excel';
	if (ext === 'pptx' || ext === 'ppt') return 'powerpoint';
	if (IMAGES.has(ext) || (mime.startsWith('image/') && !ext)) return 'image';
	if (AUDIO.has(ext) || mime.startsWith('audio/')) return 'audio';
	if (VIDEO.has(ext) || mime.startsWith('video/')) return 'video';
	if (ext in TEXT_LANGUAGES || base === 'dockerfile' || base === 'makefile') return 'text';
	if (
		mime.startsWith('text/') ||
		mime === 'application/json' ||
		mime === 'application/xml' ||
		mime === 'application/yaml'
	)
		return 'text';
	return 'other';
}

/** The language lowlight colors a text file as, or '' for plain text. */
export function languageOf(name: string): string {
	const base = (name.split('/').pop() ?? '').toLowerCase();
	if (base === 'dockerfile') return 'dockerfile';
	if (base === 'makefile') return 'makefile';
	return TEXT_LANGUAGES[extensionOf(name)] ?? '';
}

/** Files edited in Mila, each save a new version: text and Markdown. Office files are read only. */
export const editable = (kind: FileKind) =>
	kind === 'text' || kind === 'markdown' || kind === 'csv';

/** What a kind is called, for the details and screen readers. */
export const KIND_NAMES: Record<FileKind, string> = {
	pdf: 'PDF',
	image: 'Picture',
	markdown: 'Markdown',
	csv: 'Spreadsheet as text (CSV)',
	text: 'Text',
	audio: 'Audio',
	video: 'Video',
	word: 'Word document',
	excel: 'Excel workbook',
	powerpoint: 'PowerPoint deck',
	other: 'File'
};

const BADGE_COLORS: Record<FileKind, PaletteColor | null> = {
	pdf: 'red',
	image: 'amber',
	markdown: 'purple',
	csv: 'green',
	text: 'cyan',
	audio: 'pink',
	video: 'indigo',
	word: 'blue',
	excel: 'green',
	powerpoint: 'orange',
	other: null
};

/** A file's badge: a few letters (its extension) and a color by its kind (none for others). */
export function badgeOf(name: string, mime = ''): { text: string; color: PaletteColor | null } {
	const kind = kindOf(name, mime);
	const lower = name.toLowerCase();
	let text = extensionOf(name);
	if (lower.endsWith('.tar.gz')) text = 'tar.gz';
	if (!text) text = kind === 'other' ? 'file' : kind;
	return { text: text.slice(0, 6).toUpperCase(), color: BADGE_COLORS[kind] };
}

/** A number of bytes as people read it. */
export function sizeWords(n: number): string {
	if (n < 1024) return `${n} B`;
	if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`;
	if (n < 1024 * 1024 * 1024) {
		const mb = n / 1024 / 1024;
		return `${mb < 10 ? mb.toFixed(1) : Math.round(mb)} MB`;
	}
	return `${(n / 1024 / 1024 / 1024).toFixed(1)} GB`;
}

/** The name and the extension (with its dot), as "Plan" and ".docx". */
export function splitName(name: string): [string, string] {
	const lower = name.toLowerCase();
	if (lower.endsWith('.tar.gz') && name.length > 7) return [name.slice(0, -7), name.slice(-7)];
	const dot = name.lastIndexOf('.');
	return dot > 0 ? [name.slice(0, dot), name.slice(dot)] : [name, ''];
}

/** Whether two names are the same, as Files counts them: any case. */
export const sameName = (a: string, b: string) =>
	a.localeCompare(b, undefined, { sensitivity: 'accent' }) === 0;

/** A name not among those taken: "Plan (2).docx", then (3), and so on. */
export function freeName(name: string, taken: string[]): string {
	if (!taken.some((t) => sameName(t, name))) return name;
	const [stem, ext] = splitName(name);
	const bare = stem.replace(/ \(\d+\)$/, '');
	for (let n = 2; ; n++) {
		const next = `${bare} (${n})${ext}`;
		if (!taken.some((t) => sameName(t, next))) return next;
	}
}

/** Why a name can't be a folder's or a file's, or '' when it can (the server's checkFileName). */
export function nameProblem(name: string): string {
	const n = name.trim();
	if (!n) return 'Give it a name.';
	if (n === '.' || n === '..') return 'A name can’t be a dot or two dots.';
	if (/[/\\]/.test(n)) return 'A name can’t hold a slash.';
	// eslint-disable-next-line no-control-regex -- what the server refuses
	if (/[\u0000-\u001f\u007f]/.test(n)) return 'A name can’t hold control characters.';
	if (n.length > 255) return 'A name is 255 characters at most.';
	return '';
}

/** Where a folder is, as Files shows it: the places from the top, the folder last. */
export interface Place {
	/** A folder's ID, or 'top' for the top of the scope, or 'projects'. */
	id: string;
	name: string;
}

/** The folders from the top to a folder, given a way to read one; it stops at a loop. */
export function pathTo<F extends { id: string; parentId: string | null }>(
	folderId: string | null,
	folderOf: (id: string) => F | undefined
): F[] {
	const out: F[] = [];
	const seen = new Set<string>();
	for (let id = folderId; id && !seen.has(id);) {
		seen.add(id);
		const f = folderOf(id);
		if (!f) break;
		out.unshift(f);
		id = f.parentId;
	}
	return out;
}

/** Every folder below one (not the folder itself), given the folders in each. */
export function foldersUnder<F extends { id: string }>(
	folderId: string,
	foldersIn: (id: string) => F[]
): F[] {
	const out: F[] = [];
	const seen = new Set<string>([folderId]);
	const next = [folderId];
	while (next.length) {
		for (const f of foldersIn(next.pop()!)) {
			if (seen.has(f.id)) continue;
			seen.add(f.id);
			out.push(f);
			next.push(f.id);
		}
	}
	return out;
}

/** A folder or file being moved, and where to: a project's files (or null) and a folder there. */
export interface MoveItem {
	kind: 'folder' | 'file';
	id: string;
}
export interface MoveTarget {
	projectId: string | null;
	folderId: string | null;
}

/**
 * Why folders and files can't go to a place, or '' when they can. In a
 * project's Files tab (scope) they stay in that project; guests never
 * reach Workspace Files; and a folder can't go inside itself.
 */
export function moveProblem<F extends { id: string; parentId: string | null }>(
	items: MoveItem[],
	to: MoveTarget,
	where: { scope: string | null; guest: boolean },
	folderOf: (id: string) => F | undefined
): string {
	if (where.scope && to.projectId !== where.scope)
		return 'On a project’s Files tab, things move within the project. Use Workspace Files to move them elsewhere.';
	if (where.guest && !to.projectId) return 'Workspace Files are for the workspace’s members.';
	if (to.folderId) {
		const above = new Set(pathTo(to.folderId, folderOf).map((f) => f.id));
		if (items.some((i) => i.kind === 'folder' && above.has(i.id)))
			return 'A folder can’t go inside itself.';
	}
	return '';
}

/** Whether a name holds every word searched for, any case. */
export function matches(name: string, words: string): boolean {
	const hay = name.toLocaleLowerCase();
	return words
		.toLocaleLowerCase()
		.split(/\s+/)
		.filter(Boolean)
		.every((w) => hay.includes(w));
}

/** Where a file's version is served: its bytes never change under this address. */
export const versionUrl = (ws: string, versionId: string) =>
	`/api/v1/workspaces/${ws}/file-versions/${versionId}/file`;

/** The same, as a download whatever its kind. */
export const downloadUrl = (ws: string, versionId: string) =>
	`${versionUrl(ws, versionId)}?download=true`;

/** How a folder in the address names a place: a folder's ID, the top, or Projects. */
export type FolderParam = { kind: 'top' } | { kind: 'projects' } | { kind: 'folder'; id: string };

export function readFolderParam(value: string | null): FolderParam {
	if (!value || value === 'top') return { kind: 'top' };
	if (value === 'projects') return { kind: 'projects' };
	return { kind: 'folder', id: value };
}

/** The files a drop or a folder picked holds, each with the folders it is in. */
export interface Picked {
	file: File;
	/** The folders above it, from the folder dropped, as "Screens" or "Screens/Phone". */
	dirs: string[];
}

/** What a dropped item holds, folders read through as far as the browser lets. */
export async function readDropped(items: DataTransferItemList | null): Promise<Picked[]> {
	if (!items) return [];
	const entries: FileSystemEntry[] = [];
	const loose: File[] = [];
	for (const item of Array.from(items)) {
		if (item.kind !== 'file') continue;
		const entry = item.webkitGetAsEntry?.();
		if (entry) entries.push(entry);
		else {
			const f = item.getAsFile();
			if (f) loose.push(f);
		}
	}
	const out: Picked[] = loose.map((file) => ({ file, dirs: [] }));
	const walk = async (entry: FileSystemEntry, dirs: string[]): Promise<void> => {
		if (entry.isFile) {
			const file = await new Promise<File | null>((ok) =>
				(entry as FileSystemFileEntry).file(ok, () => ok(null))
			);
			if (file) out.push({ file, dirs });
			return;
		}
		if (!entry.isDirectory) return;
		const reader = (entry as FileSystemDirectoryEntry).createReader();
		const inner = [...dirs, entry.name];
		// A directory reader gives its entries a batch at a time.
		for (;;) {
			const batch = await new Promise<FileSystemEntry[]>((ok) =>
				reader.readEntries(ok, () => ok([]))
			);
			if (!batch.length) break;
			for (const e of batch) await walk(e, inner);
		}
	};
	for (const e of entries) await walk(e, []);
	return out;
}

/** A folder picked with the browser's folder chooser: each file's relative path gives its folders. */
export function pickedFolder(files: FileList | File[]): Picked[] {
	return Array.from(files).map((file) => {
		const parts = (file.webkitRelativePath || file.name).split('/');
		parts.pop();
		return { file, dirs: parts };
	});
}

/** What a drop holds, in words: "3 files and 1 folder". */
export function dropWords(files: number, folders: number): string {
	const f = `${files} ${files === 1 ? 'file' : 'files'}`;
	if (!folders) return f;
	return `${f} and ${folders} ${folders === 1 ? 'folder' : 'folders'}`;
}

/** Who has a file checked out, to the person looking: them, someone else, or nobody. */
export function heldBy(
	file: { checkedOutBy: string | null },
	me: string | undefined
): 'me' | 'other' | null {
	if (!file.checkedOutBy) return null;
	return file.checkedOutBy === me ? 'me' : 'other';
}

/** When a file was checked out, as the app writes moments: "Mon, Dec 7, 2:14 PM". */
export function checkedOutSince(at: string | null): string {
	if (!at) return '';
	const d = new Date(at);
	if (Number.isNaN(d.getTime())) return '';
	return `${formatDate(d, { weekday: 'short' })}, ${formatClock(d)}`;
}
