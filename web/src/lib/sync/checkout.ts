// Checking files out and in: one person at a time holds a file while they
// change it elsewhere (Word or Excel on their computer), so nobody's work is
// written over; nobody else adds a version of it until they check it in.
// The server decides who has a file, so each of these needs a connection,
// and the replica hears of it by a pull. Loaded with Files.

import { api, ApiError, call } from '../api/client';
import { downloadUrl } from '../files';
import { engine } from './engine.svelte';
import type { StoredFile } from './entities';
import { FilesError, uploadVersion } from './files';

/** A check-out or check-in that didn't happen, in words for people. */
export class CheckoutError extends Error {}

type Answer = { version?: { id?: unknown } };

async function act(
	ws: string,
	doing: string,
	request: () => Promise<{ data?: unknown; error?: unknown; response: Response }>
): Promise<Answer> {
	try {
		// What this device did before (a rename, say) lands first.
		await engine.flush();
		const out = (await call(request())) as Answer;
		await engine.pull(ws);
		return out;
	} catch (err) {
		if (err instanceof ApiError && err.code === 'network')
			throw new CheckoutError(`${doing} needs a connection.`);
		if (err instanceof ApiError) {
			// What changed meanwhile (someone else checked it out) shows too.
			void engine.pull(ws);
			throw new CheckoutError(err.message);
		}
		throw err;
	}
}

/** Checks a file out in this person's name. */
export function checkOut(ws: string, fileId: string) {
	return act(ws, 'Checking out', () =>
		api.POST('/workspaces/{workspaceId}/actions/check-out-file', {
			params: { path: { workspaceId: ws } },
			body: { file: fileId }
		})
	);
}

/** Checks a file out, then downloads the version it shows, for Word or Excel. */
export async function checkOutAndDownload(ws: string, file: StoredFile) {
	const out = await checkOut(ws, file.id);
	const version = typeof out.version?.id === 'string' ? out.version.id : file.current?.id;
	if (!version) return;
	const a = document.createElement('a');
	a.href = downloadUrl(ws, version);
	a.download = file.name;
	a.click();
}

/** Checks in a file this person has, leaving its versions as they are. */
export function checkIn(ws: string, fileId: string) {
	return act(ws, 'Checking in', () =>
		api.POST('/workspaces/{workspaceId}/actions/check-in-file', {
			params: { path: { workspaceId: ws } },
			body: { file: fileId }
		})
	);
}

/** Ends someone else's check-out: owners and admins only, and the holder is told. */
export function release(ws: string, fileId: string) {
	return act(ws, 'Releasing', () =>
		api.POST('/workspaces/{workspaceId}/actions/check-in-file', {
			params: { path: { workspaceId: ws } },
			body: { file: fileId, release: true }
		})
	);
}

/** Uploads the copy edited elsewhere as the new version, checking the file in with it. */
export async function checkInWith(
	ws: string,
	file: StoredFile,
	upload: Blob,
	progress?: (fraction: number) => void
) {
	try {
		await uploadVersion(ws, file.id, upload, file.name, progress, undefined, { checkIn: true });
	} catch (err) {
		void engine.pull(ws);
		throw new CheckoutError(err instanceof FilesError ? err.message : 'The upload failed.');
	}
	await engine.pull(ws);
}
