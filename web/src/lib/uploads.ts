// Uploading a file to a task or a wiki page. Uploads need the network;
// the new row also arrives by sync, and is pulled at once so it shows.
import { engine } from './sync/engine.svelte';
import type { DocTarget } from './sync/docs';
import { toasts } from './toasts.svelte';
export { altOf, attachmentOf, fileUrl, imageAddress, outsideImage } from './attachmentUrl';

/** The largest file the server takes (httpapi.MaxUpload). */
export const MAX_UPLOAD = 25 * 1024 * 1024;

/** The image types the server shows in the browser; the rest download. */
export const IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/gif', 'image/webp', 'image/svg+xml'];

/** Whether the browser says it has no connection. */
export const offline = () => typeof navigator !== 'undefined' && navigator.onLine === false;

/** An upload that failed, with a message for people. */
export class UploadError extends Error {}

/** Uploads a file to a task or page and returns its attachment's ID. */
export async function uploadFile(ws: string, to: DocTarget, file: File): Promise<string> {
	if (file.size > MAX_UPLOAD) throw new UploadError('Files can be at most 25 MB.');
	const body = new FormData();
	body.append('file', file);
	const path = to.kind === 'task' ? `tasks/${to.id}` : `pages/${to.id}`;
	// The task or page may be new and not on the server yet (a wiki's main
	// page is made on its first visit): send it first, or the server answers
	// that there is no such thing.
	await engine.flush();
	let res: Response;
	try {
		res = await fetch(`/api/v1/workspaces/${ws}/${path}/attachments`, { method: 'POST', body });
	} catch {
		throw new UploadError('Adding a file needs a connection.');
	}
	const out = await res.json().catch(() => ({}));
	if (!res.ok) throw new UploadError(out.message ?? 'The upload failed.');
	await engine.pull(ws);
	return out.id as string;
}

/** An image put in: its attachment and the name it was given. */
export interface PutImage {
	id: string;
	name: string;
}

/**
 * Uploads the images among `files` to a task or page, in order, saying in a
 * toast what was left out or went wrong, and returns those uploaded.
 */
export async function uploadImages(ws: string, to: DocTarget, files: File[]): Promise<PutImage[]> {
	if (!files.length) return [];
	const wanted = files.filter((f) => IMAGE_TYPES.includes(f.type));
	if (wanted.length < files.length)
		toasts.error(
			wanted.length
				? 'Only the images went in: they can be PNG, JPEG, GIF, WebP or SVG.'
				: 'Images can be PNG, JPEG, GIF, WebP or SVG.'
		);
	if (!wanted.length) return [];
	if (offline()) {
		toasts.error('Adding an image needs a connection.');
		return [];
	}
	const done: PutImage[] = [];
	try {
		for (const file of wanted) done.push({ id: await uploadFile(ws, to, file), name: file.name });
	} catch (err) {
		toasts.error(err instanceof Error ? err.message : 'The upload failed.');
	}
	return done;
}

/**
 * Has the server fetch an image from another site's address into a task's or
 * page's files, once, and returns it: pages show only images Mila serves.
 */
export async function fetchImage(ws: string, to: DocTarget, url: string): Promise<PutImage> {
	if (offline()) throw new UploadError('Adding an image needs a connection.');
	const path = to.kind === 'task' ? `tasks/${to.id}` : `pages/${to.id}`;
	await engine.flush();
	let res: Response;
	try {
		res = await fetch(`/api/v1/workspaces/${ws}/${path}/linked-images`, {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ url })
		});
	} catch {
		throw new UploadError('Adding an image needs a connection.');
	}
	const out = await res.json().catch(() => ({}));
	if (!res.ok) throw new UploadError(out.message ?? 'The image could not be fetched.');
	await engine.pull(ws);
	return { id: out.id as string, name: (out.fields?.filename as string) ?? 'image' };
}
