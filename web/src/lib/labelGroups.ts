// Label groups: a label named "Group: value" is in the group Group with
// the value "value". Split on the first ": "; group names match without
// regard to case or the spaces around them (labelGroupKey.ts). A group's
// values are in the order of their labels (Labels settings), and it is
// spelled as its first label spells it. Views sort, group, filter and show
// by a group (viewDisplay.ts, filter.ts).
import {
	GROUP_PREFIX,
	groupKey,
	groupKeyLookup,
	groupKeyOf,
	groupOfFieldId,
	splitLabel
} from './labelGroupKey';
import type { Label } from './sync/entities';

export { GROUP_PREFIX, groupKey, groupKeyLookup, groupKeyOf, groupOfFieldId, splitLabel };

export interface LabelGroup {
	/** groupKey of its name. */
	key: string;
	/** As its first label spells it. */
	name: string;
	/** Its labels, in Labels order. */
	labels: Label[];
}

const ordered = (labels: Label[]) =>
	[...labels].sort((a, b) =>
		a.sortKey !== b.sortKey ? (a.sortKey < b.sortKey ? -1 : 1) : a.id < b.id ? -1 : 1
	);

/** The groups the labels make, each in the order of its first label. */
export function labelGroups(labels: Label[]): LabelGroup[] {
	const out = new Map<string, LabelGroup>();
	for (const l of ordered(labels)) {
		const split = splitLabel(l.name);
		if (!split) continue;
		const key = groupKey(split.group);
		const g = out.get(key);
		if (g) g.labels.push(l);
		else out.set(key, { key, name: split.group, labels: [l] });
	}
	return [...out.values()];
}

/** The group a name stands for among the groups, or undefined when no label has it. */
export function findGroup(groups: LabelGroup[], name: unknown): LabelGroup | undefined {
	if (typeof name !== 'string') return undefined;
	const key = groupKey(name);
	return key ? groups.find((g) => g.key === key) : undefined;
}

/** A label's value: its name after the group's. */
export const valueOf = (label: Label): string => splitLabel(label.name)?.value ?? label.name;

/** The shown-field ID of a group. */
export const groupFieldId = (name: string): string => GROUP_PREFIX + name;

/**
 * A shown-field or column ID as compared: a group's by its key, so a
 * group spelled another way since (its first label renamed) is the same.
 */
export function sameFieldKey(id: string): string {
	const g = groupOfFieldId(id);
	return g === null ? id : GROUP_PREFIX + groupKey(g);
}

/** The IDs of the labels in the groups given: those a table's Labels leaves out. */
export const labelIdsOf = (groups: LabelGroup[]): Set<string> =>
	new Set(groups.flatMap((g) => g.labels.map((l) => l.id)));

/**
 * The task's labels in a group, in Labels order: the first is the one it
 * sorts by and the board column it is in.
 */
export function labelsIn(group: LabelGroup, on: string[]): Label[] {
	return group.labels.filter((l) => on.includes(l.id));
}
