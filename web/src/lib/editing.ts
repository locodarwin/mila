// Settings, Admin, Editing's rules, pure: what each editor is called, the
// lines that choose an editor for this server (MILA_EDITOR and the
// editor's own address, made from Mila's when it has none yet), and
// whether browsers count an address as secure, as WebGPU and the clipboard
// need.

export type Editor = 'none' | 'wordcraft' | 'collabora';

/** What each choice is called on the page. */
export const EDITOR_NAMES: Record<Editor, string> = {
	none: 'None',
	wordcraft: 'WordCraft and GridCraft',
	collabora: 'Collabora Online'
};

/** The self-hosting guide's section on the editors. */
export const SELF_HOSTING =
	'https://github.com/locodarwin/mila/blob/main/docs/self-hosting.md#editing-word-and-excel-files-optional';

/** Whether a host is an IP address (v4 or bracketed v6). */
function isAddress(host: string): boolean {
	return /^\d{1,3}(\.\d{1,3}){3}$/.test(host) || host.startsWith('[');
}

/**
 * Whether browsers treat pages at this origin as secure: HTTPS, or this
 * computer's own address.
 */
export function secureOrigin(origin: string): boolean {
	let u: URL;
	try {
		u = new URL(origin);
	} catch {
		return false;
	}
	if (u.protocol === 'https:') return true;
	const host = u.hostname;
	return (
		host === 'localhost' ||
		host.endsWith('.localhost') ||
		/^127\.\d+\.\d+\.\d+$/.test(host) ||
		host === '[::1]'
	);
}

/**
 * The editors' address suggested for a Mila at base: a second name
 * (office.<host>) when Mila has a name, else the next port on its address,
 * which Mila then listens on too.
 */
export function suggestOffice(base: string): { origin: string; listen: string } {
	const u = new URL(base);
	const host = u.hostname;
	if (isAddress(host) || !host.includes('.')) {
		const port = Number(u.port || (u.protocol === 'https:' ? 443 : 80)) + 1;
		return { origin: `${u.protocol}//${u.hostname}:${port}`, listen: `:${port}` };
	}
	return { origin: `${u.protocol}//office.${u.host}`, listen: '' };
}

/**
 * The Collabora address suggested for a Mila at base: port 9980 on its
 * address, or a name of its own beside Mila's.
 */
export function suggestCollabora(base: string): string {
	const u = new URL(base);
	const host = u.hostname;
	if (isAddress(host) || !host.includes('.')) return `http://${host}:9980`;
	const labels = host.split('.');
	const parent = labels.length > 2 ? labels.slice(1).join('.') : host;
	return `https://collabora.${parent}`;
}

export interface EditorLines {
	id: Editor;
	label: string;
	text: string;
}

interface Status {
	editor: Editor;
	base_url: string;
	wordcraft?: { origin: string; listen: string };
	collabora?: { url: string };
}

/**
 * The lines to set for each editor but the one on now: MILA_EDITOR and the
 * editor's own address, as set already or as suggested from Mila's.
 */
export function editorLines(status: Status): EditorLines[] {
	const out: EditorLines[] = [];
	if (status.editor !== 'none') {
		out.push({ id: 'none', label: 'No editor', text: 'MILA_EDITOR=none' });
	}
	if (status.editor !== 'wordcraft') {
		const { origin, listen } = status.wordcraft ?? suggestOffice(status.base_url);
		const text = ['MILA_EDITOR=wordcraft', `MILA_OFFICE_ORIGIN=${origin}`];
		if (listen) text.push(`MILA_OFFICE_LISTEN=${listen}`);
		out.push({ id: 'wordcraft', label: EDITOR_NAMES.wordcraft, text: text.join('\n') });
	}
	if (status.editor !== 'collabora') {
		const url = status.collabora?.url ?? suggestCollabora(status.base_url);
		out.push({
			id: 'collabora',
			label: EDITOR_NAMES.collabora,
			text: `MILA_EDITOR=collabora\nMILA_COLLABORA_URL=${url}`
		});
	}
	return out;
}
