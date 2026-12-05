// What an API token reaches, in words for its list: every workspace of its
// person (or bot), one by name, or how many, with their names on hover.

export interface Reach {
	/** What the list shows. */
	text: string;
	/** The workspaces' names, for hover text; empty when the text names them. */
	title: string;
}

/**
 * ids are the workspaces a token reaches, or undefined for all of them now
 * and later. whose says "your" for a person's token and "its" for a bot's.
 */
export function reachOf(
	ids: string[] | undefined,
	nameOf: (id: string) => string,
	whose: 'your' | 'its' = 'your'
): Reach {
	if (!ids) return { text: `All ${whose} workspaces`, title: '' };
	if (!ids.length) return { text: 'No workspace', title: '' };
	const names = ids.map(nameOf).sort((a, b) => a.localeCompare(b));
	if (names.length === 1) return { text: names[0]!, title: '' };
	return { text: `${names.length} workspaces`, title: names.join(', ') };
}

/** What a reach is sent as: an empty list for all of them. */
export const reachBody = (value: string[] | null): string[] => value ?? [];
