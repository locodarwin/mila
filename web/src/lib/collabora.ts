// Editing Word and Excel files in Collabora Online, when the server has one
// (MILA_EDITOR=collabora, with its collabora_url): which files it edits, asking the server for
// the editor's address and an access token, posting that token into the
// frame, telling the server while it is open and once it closes (a file
// open there isn't checked out), and reading Collabora's messages.
// CollaboraEditor.svelte draws it.

import { api, call, type Schemas } from './api/client';

export type OfficeLaunch = Schemas['OfficeLaunch'];

let extensions: Promise<string[]> | null = null;

/**
 * The extensions the server's editor covers, from GET /instance; none when
 * it has no editor. Asked once, and again after a failure.
 */
export function officeExtensions(): Promise<string[]> {
	extensions ??= call(api.GET('/instance')).then(
		(i) => i.office?.extensions ?? [],
		() => {
			extensions = null;
			return [];
		}
	);
	return extensions;
}

/** Forgets what the server said, for tests. */
export function resetOffice() {
	extensions = null;
}

/** A file name's extension, in lower case without the dot. */
export function extensionOf(name: string): string {
	const dot = name.lastIndexOf('.');
	return dot > 0 ? name.slice(dot + 1).toLowerCase() : '';
}

/** Whether the editor opens a file of this name. */
export function opensInOffice(name: string, exts: readonly string[]): boolean {
	const ext = extensionOf(name);
	return ext !== '' && exts.includes(ext);
}

/** Asks the server for the editor's address and an access token. */
export function launchOffice(
	ws: string,
	fileId: string,
	opts: { lang?: string } = {}
): Promise<OfficeLaunch> {
	return call(
		api.POST('/workspaces/{workspaceId}/files/{fileId}/office', {
			params: { path: { workspaceId: ws, fileId } },
			body: opts
		})
	);
}

/** How often an open editor that can save tells the server it is still open. */
export const KEEP_OPEN_MS = 60_000;

/**
 * Tells the server the editor opened with this token is still open, so
 * the file isn't checked out from under it. Failing is no matter: the
 * next one tries again.
 */
export function keepOfficeOpen(ws: string, fileId: string, token: string): Promise<void> {
	return call(
		api.PUT('/workspaces/{workspaceId}/files/{fileId}/office', {
			params: { path: { workspaceId: ws, fileId } },
			body: { access_token: token }
		})
	).then(
		() => undefined,
		() => undefined
	);
}

/**
 * Tells the server the editor opened with this token has closed, so the
 * file can be checked out at once; with keepalive, it goes even as the
 * page itself closes.
 */
export function closeOffice(
	ws: string,
	fileId: string,
	token: string,
	keepalive = false
): Promise<void> {
	return call(
		api.DELETE('/workspaces/{workspaceId}/files/{fileId}/office', {
			params: { path: { workspaceId: ws, fileId } },
			body: { access_token: token },
			keepalive
		})
	).then(
		() => undefined,
		() => undefined
	);
}

/** The scheme and host of an address, or '' when it is not one. */
export function originOf(url: string): string {
	try {
		return new URL(url).origin;
	} catch {
		return '';
	}
}

/**
 * Opens the editor in the frame named target: a form posting the token to
 * the editor's address, as WOPI asks, so the token never goes in an
 * address. The form is gone once sent.
 */
export function postToken(doc: Document, launch: OfficeLaunch, target: string) {
	const form = doc.createElement('form');
	form.method = 'post';
	form.action = launch.action_url;
	form.target = target;
	form.hidden = true;
	for (const [name, value] of [
		['access_token', launch.access_token],
		['access_token_ttl', String(launch.access_token_ttl)]
	]) {
		const input = doc.createElement('input');
		input.type = 'hidden';
		input.name = name;
		input.value = value;
		form.append(input);
	}
	doc.body.append(form);
	form.submit();
	form.remove();
}

/** A message from Collabora: its MessageId and Values. */
export interface OfficeMessage {
	id: string;
	values: Record<string, unknown>;
}

/**
 * Reads a message event as Collabora's, or null: only from the editor's
 * own frame and origin, as a JSON string or an object with a MessageId.
 */
export function readMessage(
	e: Pick<MessageEvent, 'data' | 'origin' | 'source'>,
	origin: string,
	frame: Window | null | undefined
): OfficeMessage | null {
	if (!frame || e.source !== frame || !origin || e.origin !== origin) return null;
	let data: unknown = e.data;
	if (typeof data === 'string') {
		try {
			data = JSON.parse(data);
		} catch {
			return null;
		}
	}
	if (typeof data !== 'object' || data === null) return null;
	const m = data as { MessageId?: unknown; Values?: unknown };
	if (typeof m.MessageId !== 'string') return null;
	const values =
		typeof m.Values === 'object' && m.Values !== null ? (m.Values as Record<string, unknown>) : {};
	return { id: m.MessageId, values };
}

/** A message for Collabora, as it reads them. */
export function hostMessage(id: string, values: Record<string, unknown> = {}): string {
	return JSON.stringify({ MessageId: id, SendTime: Date.now(), Values: values });
}

/** What the editor's page should do on hearing a message. */
export type OfficeStep = 'ready' | 'loaded' | 'close' | null;

/**
 * Collabora says its frame is ready (answered with Host_PostmessageReady),
 * that the document is loaded, or that its Close was chosen.
 */
export function stepOf(m: OfficeMessage | null): OfficeStep {
	if (!m) return null;
	if (m.id === 'App_LoadingStatus') {
		if (m.values.Status === 'Frame_Ready') return 'ready';
		if (m.values.Status === 'Document_Loaded') return 'loaded';
		return null;
	}
	if (m.id === 'UI_Close') return 'close';
	return null;
}
