// Giving a task a label group's value (lib/labelGroups.ts), as a board's
// column or a table's group does. Apart from labelGroups.ts, since every
// page's actions (sync/data.ts) need this and nothing else of it.

/**
 * What giving a task a group's value takes off and puts on: its other
 * labels of the group (`group`, its label IDs in Labels order) off, the
 * one on (none, for null). Null when it has the value already: on a board
 * (`exact` false) when its first label of the group is the one, since
 * that is the column it shows in, so moving it within its column keeps a
 * second; in a table, whose groups show it under each, only when that
 * label is its one label of the group.
 */
export function groupValueChange(
	group: string[],
	on: string[],
	label: string | null,
	exact: boolean
): { off: string[]; add: string | null } | null {
	const mine = group.filter((id) => on.includes(id));
	const first = mine[0] ?? null;
	if (first === label && (!exact || mine.length === (label ? 1 : 0))) return null;
	return {
		off: mine.filter((id) => id !== label),
		add: label && !mine.includes(label) ? label : null
	};
}
