// Bots among people: how the app words and groups them wherever people are
// listed (assignee pickers, the @ list, members). Small and pure, so rows load it.

/** Someone who may be a bot, as the lists hold them. */
export interface MaybeBot {
	name: string;
	bot?: boolean;
	owner?: string;
}

/** "Shawn's", for after a bot's name in a list; empty when the owner is not known. */
export function ownersWord(owner: string | undefined): string {
	const o = owner?.trim();
	if (!o) return '';
	return o.endsWith('s') ? `${o}'` : `${o}'s`;
}

/** What a bot badge's hover text says. */
export function botTitle(owner: string | undefined): string {
	const o = owner?.trim();
	return o ? `A bot, owned by ${o}` : 'A bot';
}

/** A name as a screen reader or a title hears it: "Larry (bot)" for a bot. */
export function sayName(p: MaybeBot): string {
	return p.bot ? `${p.name} (bot)` : p.name;
}

/** People first, then bots, each in the order given. */
export function peopleThenBots<T extends { bot?: boolean }>(list: T[]): { people: T[]; bots: T[] } {
	const people: T[] = [];
	const bots: T[] = [];
	for (const p of list) (p.bot ? bots : people).push(p);
	return { people, bots };
}
