// This Mila's stored files by address: which addresses are files rather than
// pages of the app, which types show as pictures, downloading one without
// leaving the page, and following a link to one in the desktop app's window.
// Loaded when used.

/** The types the server shows as pictures rather than sending as downloads. */
const PICTURES = new Set(['image/png', 'image/jpeg', 'image/gif', 'image/webp', 'image/svg+xml']);

/** Whether a stored file with this type opens as a picture. */
export const isPicture = (mime: string) => PICTURES.has(mime);

/** One of this Mila's stored files, by its address. */
export interface StoredAddress {
	/** The address, as a path on this Mila. */
	path: string;
	ws: string;
	/** A task's or page's attachment, or a version in Files. */
	kind: 'attachment' | 'version';
	id: string;
}

/**
 * The stored file an address names (a task's or page's attachment, or a
 * version in Files), which is never a page of the app, or null.
 */
export function storedFile(href: string): StoredAddress | null {
	let url: URL;
	try {
		url = new URL(href, location.href);
	} catch {
		return null;
	}
	if (url.origin !== location.origin) return null;
	const m = /^\/api\/v1\/workspaces\/([^/]+)\/(attachments|file-versions)\/([^/]+)\/file$/.exec(
		url.pathname
	);
	if (!m) return null;
	const kind = m[2] === 'attachments' ? 'attachment' : 'version';
	return { path: url.pathname + url.search, ws: m[1], kind, id: m[3] };
}

/**
 * Downloads a stored file without leaving the page, under its own name, or
 * the server's with none.
 */
export function download(file: StoredAddress, name: string) {
	const to = new URL(file.path, location.href);
	// A version shows in the browser unless asked for as a download.
	if (file.kind === 'version') to.searchParams.set('download', 'true');
	const link = document.createElement('a');
	link.href = to.pathname + to.search;
	link.download = name;
	link.click();
}

/**
 * Follows a link for a new tab in the desktop app's one window. A stored file
 * never takes the window, since a picture or PDF would fill it with no way back
 * to Mila: a picture shows over the page, and anything else downloads.
 */
export async function follow(href: string, name: string) {
	const file = storedFile(href);
	if (!file) {
		location.assign(href);
		return;
	}
	// Its type, from the server: a byte of it is enough.
	let mime = '';
	try {
		const res = await fetch(file.path, { headers: { Range: 'bytes=0-0' } });
		mime = (res.headers.get('Content-Type') ?? '').split(';')[0].trim();
	} catch {
		// Offline, say: downloading says so.
	}
	if (isPicture(mime)) {
		const { peekImage } = await import('./imagePeek');
		peekImage(file.path, name || 'Picture');
	} else download(file, '');
}
