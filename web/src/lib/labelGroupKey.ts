// Which label group a label is in, by its name: the part of
// lib/labelGroups.ts that rows, cards and the filter need, apart so that
// every list of tasks loads only this. server/internal/filter splits names
// the same way, and shared/filter-vectors.json holds the two to it.
import type { Label } from './sync/entities';

/** What a shown field, a table column or a picker value names a group by: `label_group:<name>`. */
export const GROUP_PREFIX = 'label_group:';

/** A label's group and value, or null for a label in no group. */
export function splitLabel(name: string): { group: string; value: string } | null {
	const at = name.indexOf(': ');
	if (at < 0) return null;
	const group = name.slice(0, at).trim();
	const value = name.slice(at + 2).trim();
	return group && value ? { group, value } : null;
}

/** How a group's name is matched: without its case or the spaces around it. */
export const groupKey = (name: string): string => name.trim().toLowerCase();

/** The key of the group a label's name puts it in, or undefined for none. */
export function groupKeyOf(name: string): string | undefined {
	const split = splitLabel(name);
	return split ? groupKey(split.group) : undefined;
}

/** A filter's labelGroup (lib/filter.ts): each label's group key, worked out once. */
export function groupKeyLookup(labels: Label[]): (labelId: string) => string | undefined {
	const keys = new Map(labels.map((l) => [l.id, groupKeyOf(l.name)]));
	return (id) => keys.get(id);
}

/** The group a shown-field ID names, or null for another kind of field. */
export function groupOfFieldId(id: unknown): string | null {
	if (typeof id !== 'string' || !id.startsWith(GROUP_PREFIX)) return null;
	return id.slice(GROUP_PREFIX.length);
}

/** The keys of the groups among shown fields, in their order. */
export const shownGroupKeys = (shown: Iterable<string>): string[] =>
	[...shown].flatMap((id) => {
		const g = groupOfFieldId(id);
		return g === null ? [] : [groupKey(g)];
	});

/**
 * A task's labels (in Labels order) split for a row or card that shows
 * some groups on their own: the rest, for its Labels, and those of each
 * group shown, in the order the groups are shown.
 */
export function splitShown(labels: Label[], keys: string[]): { rest: Label[]; grouped: Label[] } {
	if (!keys.length) return { rest: labels, grouped: [] };
	const of = new Map(labels.map((l) => [l.id, groupKeyOf(l.name)]));
	return {
		rest: labels.filter((l) => !keys.includes(of.get(l.id) ?? '')),
		grouped: keys.flatMap((k) => labels.filter((l) => of.get(l.id) === k))
	};
}

/** How a row or card splits a task's labels: what a view's rows and cards are given. */
export type LabelSplit = (labels: Label[]) => { rest: Label[]; grouped: Label[] };

/**
 * What a view's rows and cards split a task's labels with, for the fields
 * it shows; undefined when it shows no group on its own. Worked out by the
 * view, so a list that shows none never loads this.
 */
export function labelSplit(shown: Iterable<string>): LabelSplit | undefined {
	const keys = shownGroupKeys(shown);
	return keys.length ? (labels) => splitShown(labels, keys) : undefined;
}
