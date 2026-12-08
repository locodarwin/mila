// What the app can do in Files: folders made, renamed, moved and deleted
// (to the trash, with what they hold) and brought back; files renamed,
// moved, deleted and linked to tasks and pages; versions deleted; and,
// over the network, uploads, new versions and Save to Files. Apart from
// data.ts, so pages that never show Files never load it.

import { session } from '../session.svelte';
import { uuid } from '../uuid';
import { foldersUnder, freeName } from '../files';
import { pairId, type Folder, type StoredFile } from './entities';
import { engine } from './engine.svelte';
import type { Replica } from './replica.svelte';

const now = () => new Date().toISOString();
const me = () => session.user?.id ?? '';

function replicaOf(ws: string): Replica {
	const r = engine.replica(ws);
	if (!r) throw new Error('That workspace is not loaded yet.');
	return r;
}

/** Where something goes in Files: a project's files (or null, Workspace Files) and a folder there. */
export interface FilesPlace {
	projectId: string | null;
	folderId: string | null;
}

export function newFolder(ws: string, at: FilesPlace, name: string): Promise<string> {
	const id = uuid();
	return engine
		.mutate(ws, 'folder', id, {
			project_id: at.projectId,
			parent_id: at.folderId,
			name: name.trim(),
			made_by: me(),
			deleted_at: null
		})
		.then(() => id);
}

export function renameFolder(ws: string, id: string, name: string) {
	return engine.mutate(ws, 'folder', id, { name: name.trim() });
}

export function renameFile(ws: string, id: string, name: string) {
	return engine.mutate(ws, 'file', id, { name: name.trim() });
}

/** Every folder below one, deleted ones too, by reading the replica's rows. */
function allUnder(replica: Replica, folderId: string, deleted: boolean): Folder[] {
	const byParent = new Map<string, Folder[]>();
	for (const r of replica.rows.values()) {
		if (r.entity !== 'folder') continue;
		const f = replica.folder(r.id)!;
		if (!deleted && f.deletedAt) continue;
		const list = byParent.get(f.parentId ?? '') ?? [];
		list.push(f);
		byParent.set(f.parentId ?? '', list);
	}
	return foldersUnder(folderId, (id) => byParent.get(id) ?? []);
}

/** Every file in the folders given, deleted ones too. */
function filesIn(replica: Replica, folders: Set<string>): StoredFile[] {
	const out: StoredFile[] = [];
	for (const r of replica.rows.values()) {
		if (r.entity !== 'file') continue;
		const f = replica.file(r.id)!;
		if (f.folderId && folders.has(f.folderId)) out.push(f);
	}
	return out;
}

/** A folder or a file, as the browser's selection and menus name them. */
export type Item = { kind: 'folder' | 'file'; id: string };

/** Whether a folder or file is in a place already, so moving it there does nothing. */
export function isThere(ws: string, item: Item, to: FilesPlace): boolean {
	const replica = replicaOf(ws);
	const f = item.kind === 'file' ? replica.file(item.id) : replica.folder(item.id);
	if (!f) return true;
	const folder = 'folderId' in f ? f.folderId : f.parentId;
	return f.projectId === to.projectId && folder === to.folderId;
}

/**
 * Moves folders and files to a place. A move to another project's files
 * takes everything inside along, in an order where each write finds its
 * folder in the project it names (the server's rule), and an undo too. A folder never goes
 * inside itself. A name taken there gets a number, as "Plan (2).docx" (an
 * upload's Keep both). One undo puts it all back. Says how many it renamed.
 */
export async function moveItems(ws: string, items: Item[], to: FilesPlace): Promise<number> {
	const replica = replicaOf(ws);
	const folderNames = replica.folders(to.projectId, to.folderId).map((f) => f.name);
	const fileNames = replica.files(to.projectId, to.folderId).map((f) => f.name);
	let renamed = 0;
	const named = (name: string, taken: string[]) => {
		const free = freeName(name, taken);
		taken.push(free);
		if (free === name) return {};
		renamed++;
		return { name: free };
	};
	await engine.group(async () => {
		for (const item of items) {
			if (isThere(ws, item, to)) continue;
			if (item.kind === 'file') {
				const f = replica.file(item.id);
				if (!f) continue;
				await engine.mutate(ws, 'file', f.id, {
					project_id: to.projectId,
					folder_id: to.folderId,
					...named(f.name, fileNames)
				});
				continue;
			}
			const f = replica.folder(item.id);
			if (!f || f.id === to.folderId) continue;
			const under = allUnder(replica, f.id, true);
			if (to.folderId && under.some((u) => u.id === to.folderId)) continue;
			const moveFolder = () =>
				engine.mutate(ws, 'folder', f.id, {
					project_id: to.projectId,
					parent_id: to.folderId,
					...named(f.name, folderNames)
				});
			if (f.projectId === to.projectId) {
				await moveFolder();
				continue;
			}
			// To another project's files, with everything in it. Each write must
			// find its folder in the project it names, going and coming back (an
			// undo makes the writes again backward): so what is inside waits at
			// the top of the new project, deepest first, while the folder moves,
			// and then goes back into its folder.
			const files = filesIn(replica, new Set([f.id, ...under.map((u) => u.id)]));
			const parents = new Map(under.map((u) => [u.id, u.parentId]));
			const folders = new Map(files.map((file) => [file.id, file.folderId]));
			for (const file of files)
				await engine.mutate(ws, 'file', file.id, { project_id: to.projectId, folder_id: null });
			for (const u of [...under].reverse())
				await engine.mutate(ws, 'folder', u.id, { project_id: to.projectId, parent_id: null });
			await moveFolder();
			for (const u of under)
				await engine.mutate(ws, 'folder', u.id, { parent_id: parents.get(u.id) ?? null });
			for (const file of files)
				await engine.mutate(ws, 'file', file.id, { folder_id: folders.get(file.id) ?? null });
		}
	});
	return renamed;
}

/** Sends folders (with what they hold) and files to the trash, as one undo. */
export function deleteItems(ws: string, items: Item[]) {
	const replica = replicaOf(ws);
	const at = now();
	return engine.group(async () => {
		for (const item of items) {
			if (item.kind === 'file') {
				await engine.mutate(ws, 'file', item.id, { deleted_at: at });
				continue;
			}
			const under = allUnder(replica, item.id, false);
			const ids = new Set([item.id, ...under.map((u) => u.id)]);
			for (const file of filesIn(replica, ids))
				if (!file.deletedAt) await engine.mutate(ws, 'file', file.id, { deleted_at: at });
			for (const u of under.reverse()) await engine.mutate(ws, 'folder', u.id, { deleted_at: at });
			await engine.mutate(ws, 'folder', item.id, { deleted_at: at });
		}
	});
}

/**
 * Brings a folder or file back from the trash: with what was deleted with
 * it, and the folders above it, so it has somewhere to be.
 */
export function restoreItem(ws: string, item: Item) {
	const replica = replicaOf(ws);
	const back: Item[] = [];
	let up: string | null;
	if (item.kind === 'file') {
		const f = replica.file(item.id);
		if (!f?.deletedAt) return Promise.resolve();
		back.push(item);
		up = f.folderId;
	} else {
		const f = replica.folder(item.id);
		if (!f?.deletedAt) return Promise.resolve();
		const under = allUnder(replica, f.id, true).filter((u) => u.deletedAt === f.deletedAt);
		const ids = new Set([f.id, ...under.map((u) => u.id)]);
		back.push(item, ...under.map((u) => ({ kind: 'folder' as const, id: u.id })));
		for (const file of filesIn(replica, ids))
			if (file.deletedAt === f.deletedAt) back.push({ kind: 'file', id: file.id });
		up = f.parentId;
	}
	for (let f = up ? replica.folder(up) : undefined; f?.deletedAt;) {
		back.push({ kind: 'folder', id: f.id });
		f = f.parentId ? replica.folder(f.parentId) : undefined;
	}
	return engine.group(async () => {
		for (const b of back) await engine.mutate(ws, b.kind, b.id, { deleted_at: null });
	});
}

/** Links a file to a task or a page, which then shows its newest version. */
export function linkFile(ws: string, to: { kind: 'task' | 'page'; id: string }, fileId: string) {
	const entity = to.kind === 'task' ? 'task_file' : 'page_file';
	const parent = to.kind === 'task' ? 'task_id' : 'page_id';
	return engine.mutate(ws, entity, pairId(to.id, fileId), {
		[parent]: to.id,
		file_id: fileId,
		added_by: me(),
		deleted_at: null
	});
}

export function unlinkFile(
	ws: string,
	from: { kind: 'task' | 'page'; id: string },
	fileId: string
) {
	const entity = from.kind === 'task' ? 'task_file' : 'page_file';
	return engine.mutate(ws, entity, pairId(from.id, fileId), { deleted_at: now() });
}

/** Deletes an old version, which frees its room; the file keeps its others. */
export function deleteVersion(ws: string, versionId: string) {
	return engine.mutate(ws, 'file_version', versionId, { deleted_at: now() });
}

/** An upload that failed, with words for people, and whether it was over a limit. */
export class FilesError extends Error {
	constructor(
		message: string,
		readonly tooLarge = false
	) {
		super(message);
	}
}

export interface Uploaded {
	fileId: string;
	versionId: string;
}

/** What a request to upload answers, read into an upload or an error. */
function answer(status: number, text: string): Uploaded {
	let body: {
		file?: { id: string };
		version?: { id: string };
		message?: string;
	} = {};
	try {
		body = JSON.parse(text);
	} catch {
		// Not JSON: a proxy's page, say.
	}
	if (status === 201 && body.file && body.version)
		return { fileId: body.file.id, versionId: body.version.id };
	if (status === 413)
		throw new FilesError(body.message ?? 'That file is larger than this server takes.', true);
	throw new FilesError(body.message ?? 'The upload failed.');
}

/** Sends a form with its progress told as it goes. */
function send(
	url: string,
	form: FormData,
	progress?: (fraction: number) => void,
	signal?: AbortSignal
) {
	return new Promise<Uploaded>((ok, fail) => {
		const xhr = new XMLHttpRequest();
		xhr.open('POST', url);
		xhr.upload.onprogress = (e) => {
			if (e.lengthComputable) progress?.(e.loaded / e.total);
		};
		xhr.onload = () => {
			try {
				ok(answer(xhr.status, xhr.responseText));
			} catch (err) {
				fail(err);
			}
		};
		xhr.onerror = () => fail(new FilesError('Uploading needs a connection.'));
		xhr.onabort = () => fail(new FilesError('Canceled.'));
		signal?.addEventListener('abort', () => xhr.abort());
		xhr.send(form);
	});
}

/**
 * Uploads a file to Files: to a place, in the folders named below it (made
 * where missing, found by name where not), under a name. The new rows
 * arrive by sync; the caller pulls once a batch is done.
 */
export async function uploadToFiles(
	ws: string,
	at: FilesPlace,
	file: Blob,
	path: string,
	progress?: (fraction: number) => void,
	signal?: AbortSignal
): Promise<Uploaded> {
	const form = new FormData();
	if (at.projectId) form.append('project_id', at.projectId);
	if (at.folderId) form.append('folder_id', at.folderId);
	form.append('path', path);
	form.append('file', file, path.split('/').pop() ?? 'file');
	// A folder made on this device must be on the server first.
	await engine.flush();
	return send(`/api/v1/workspaces/${ws}/file-uploads`, form, progress, signal);
}

/**
 * Uploads a new version of a file, which becomes the one it shows; with
 * checkIn, it also ends this person's check-out of it.
 */
export async function uploadVersion(
	ws: string,
	fileId: string,
	file: Blob,
	name: string,
	progress?: (fraction: number) => void,
	signal?: AbortSignal,
	opts: { checkIn?: boolean } = {}
): Promise<Uploaded> {
	const form = new FormData();
	// Before the file: the server reads the fields that come first.
	if (opts.checkIn) form.append('check_in', 'true');
	form.append('file', file, name);
	await engine.flush();
	const out = await send(
		`/api/v1/workspaces/${ws}/files/${fileId}/versions`,
		form,
		progress,
		signal
	);
	return out;
}

/** Save to Files: a task's attachment copied into Files, sharing its bytes. */
export async function saveToFiles(
	ws: string,
	attachmentId: string,
	at: FilesPlace
): Promise<Uploaded> {
	let res: Response;
	try {
		res = await fetch(`/api/v1/workspaces/${ws}/file-saves`, {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({
				attachment_id: attachmentId,
				project_id: at.projectId,
				folder_id: at.folderId
			})
		});
	} catch {
		throw new FilesError('Saving to Files needs a connection.');
	}
	const out = answer(res.status, await res.text());
	await engine.pull(ws);
	return out;
}

/** How much a workspace's Files hold, and this Mila's limits (0 is none). */
export interface Usage {
	used: number;
	workspace_limit: number;
	file_limit: number;
}

export async function filesUsage(ws: string): Promise<Usage | null> {
	try {
		const res = await fetch(`/api/v1/workspaces/${ws}/files-usage`);
		return res.ok ? ((await res.json()) as Usage) : null;
	} catch {
		return null;
	}
}
