// A grouped view's sections with subtasks placed by their own values, for
// tables, saved views' lists and timelines. Apart from viewDisplay.ts, which
// pages load at first, since only these views need it.
import type { Grouping, Task } from './sync/entities';
import { groupTasks, type GroupContext, type Section } from './viewDisplay';

/**
 * Every task the view shows, subtasks too, in each group its own values
 * put it in, once a group. In a group a subtask nests under its parent when
 * the parent is in that group as well (`inside`); otherwise it is one of the
 * group's own rows, its parent kept to be named beside it (`partOf`).
 *
 * `tasks` are the top-level tasks to start from and `kids` a task's subtasks
 * to look through, both in the view's order (so a subtask comes after its
 * parent's place in a group), and both what the filter keeps: what it
 * matches, and what leads to a match. `hit` is whether it matches a task
 * itself. A task there only for a match under it is in a group only where
 * that match nests under it, as the view shows it ungrouped; with `context`
 * false (a list, which draws no subtasks under a task) it is in none.
 */
export function groupDeep(
	tasks: Task[],
	grouping: Grouping,
	ctx: GroupContext,
	kids: (task: Task) => Task[],
	hit: (task: Task) => boolean,
	context = true
): Section[] {
	const placed: Task[] = [];
	const known = new Map<string, Task>();
	const walk = (task: Task) => {
		if (known.has(task.id)) return;
		known.set(task.id, task);
		if (context || hit(task)) placed.push(task);
		for (const k of kids(task)) walk(k);
	};
	for (const t of tasks) walk(t);
	return groupTasks(placed, grouping, ctx).map((s) => {
		let inside = new Set(s.tasks.map((t) => t.id));
		let tasks = s.tasks;
		if (context) {
			// Whether a task matches, or has a match nested under it in this group.
			const useful = new Map<string, boolean>();
			const leads = (t: Task): boolean => {
				let v = useful.get(t.id);
				if (v === undefined) {
					useful.set(t.id, false);
					v = hit(t) || kids(t).some((k) => inside.has(k.id) && leads(k));
					useful.set(t.id, v);
				}
				return v;
			};
			tasks = tasks.filter(leads);
			inside = new Set(tasks.map((t) => t.id));
		}
		const partOf = new Map<string, Task>();
		const top = tasks.filter((t) => {
			if (t.parentId && inside.has(t.parentId)) return false;
			const parent = t.parentId ? known.get(t.parentId) : undefined;
			if (parent) partOf.set(t.id, parent);
			return true;
		});
		return { ...s, tasks: top, inside, partOf };
	});
}
