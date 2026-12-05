// Documents whose edits the server refused and the device took back (a page
// locked meanwhile): an editor holding one builds it again from its rows,
// so the words taken back leave the screen too and nothing typed after them
// builds on what the server never had.
const resets = $state<Record<string, number>>({});

/** How many times a document (`page:<id>`, `task:<id>`) has been taken back. */
export function resetsOf(key: string): number {
	return resets[key] ?? 0;
}

export function resetDoc(key: string) {
	resets[key] = (resets[key] ?? 0) + 1;
}
