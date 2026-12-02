import { describe, expect, it } from 'vitest';
import type { Label, Status, Task } from './sync/entities';
import { groupDeep } from './groupDeep';
import { groupRows, groupTasksDeep } from './table';
import { rowsOf } from './timeline';
import { groupTasks, type GroupContext, type Section } from './viewDisplay';

const task = (id: string, over: Partial<Task> = {}): Task => ({
	id,
	projectId: 'p1',
	statusId: 's-todo',
	parentId: null,
	title: id,
	notes: '',
	sortKey: id,
	completedAt: null,
	priority: 'none',
	startDate: null,
	dueDate: null,
	dueTime: null,
	createdBy: null,
	recurrence: null,
	recurrenceMode: 'schedule',
	seriesId: null,
	estimateMinutes: null,
	madeAt: null,
	startedAt: null,
	...over
});

const statuses: Status[] = [
	{ id: 's-todo', projectId: 'p1', name: 'To do', category: 'todo', sortKey: 'a0' },
	{ id: 's-doing', projectId: 'p1', name: 'Doing', category: 'in-progress', sortKey: 'a1' }
];
const labels: Label[] = [
	{ id: 'l-test', name: 'ca-test', color: 'red', sortKey: 'a0' },
	{ id: 'l-check', name: 'check', color: 'blue', sortKey: 'a1' },
	{ id: 'l-one', name: 'Phase: one', color: 'green', sortKey: 'a2' },
	{ id: 'l-two', name: 'Phase: two', color: 'green', sortKey: 'a3' }
];

// A milestone with no labels and three subtasks: one labeled ca-test, one
// with both labels, and one in Phase two with a subtask of its own in Phase two.
const milestone = task('m', { title: 'Milestone 9' });
const testKid = task('m-test', { parentId: 'm' });
const bothKid = task('m-both', { parentId: 'm', statusId: 's-doing' });
const phaseKid = task('m-phase', { parentId: 'm' });
const phaseGrandkid = task('m-phase-x', { parentId: 'm-phase' });
const loose = task('loose', { statusId: 's-doing' });
const on: Record<string, string[]> = {
	'm-test': ['l-test'],
	'm-both': ['l-test', 'l-check'],
	'm-phase': ['l-two'],
	'm-phase-x': ['l-two'],
	loose: ['l-one']
};
const under: Record<string, Task[]> = {
	m: [testKid, bothKid, phaseKid],
	'm-phase': [phaseGrandkid]
};
const kids = (t: Task) => under[t.id] ?? [];
const tops = [milestone, loose];

const ctx: GroupContext = {
	me: 'u-me',
	today: '2026-12-01',
	projectId: 'p1',
	projects: [],
	statuses,
	category: (t) => statuses.find((s) => s.id === t.statusId)?.category ?? 'todo',
	labels,
	taskLabels: (id) => on[id] ?? [],
	assignees: () => [],
	fields: [],
	values: new Map(),
	members: [],
	nameOf: () => 'Someone'
};
const everyone = () => true;

/** Each non-empty group's top-level rows, and the parents named beside them. */
const shape = (sections: Section[]) =>
	Object.fromEntries(
		sections
			.filter((s) => s.tasks.length)
			.map((s) => [
				s.id,
				s.tasks.map((t) => (s.partOf?.has(t.id) ? `${t.id} in ${s.partOf.get(t.id)!.title}` : t.id))
			])
	);
const rowsIn = (section: Section) =>
	groupRows(section, kids, new Set()).map((r) => `${'  '.repeat(r.depth)}${r.task.id}`);

describe('grouping with subtasks placed by their own values', () => {
	it('puts a labeled subtask under its label, its parent named beside it', () => {
		const s = groupDeep(tops, { by: 'label' }, ctx, kids, everyone);
		expect(shape(s)).toEqual({
			'l:l-test': ['m-test in Milestone 9', 'm-both in Milestone 9'],
			'l:l-check': ['m-both in Milestone 9'],
			'l:l-one': ['loose'],
			'l:l-two': ['m-phase in Milestone 9'],
			'l:none': ['m']
		});
		// The milestone's row in No label has none of them under it.
		expect(rowsIn(s.find((x) => x.id === 'l:none')!)).toEqual(['m']);
	});

	it('nests a subtask under its parent where the parent is in the group too', () => {
		const s = groupDeep(tops, { by: 'status' }, ctx, kids, everyone);
		expect(shape(s)).toEqual({
			's:s-todo': ['m'],
			's:s-doing': ['m-both in Milestone 9', 'loose']
		});
		const todo = s.find((x) => x.id === 's:s-todo')!;
		expect(rowsIn(todo)).toEqual(['m', '  m-test', '  m-phase', '    m-phase-x']);
		// A row of its group's own says whose subtask it is; a nested one doesn't need to.
		const doing = groupRows(
			s.find((x) => x.id === 's:s-doing')!,
			kids,
			new Set()
		);
		expect(doing.map((r) => [r.task.id, r.depth, r.partOf?.id])).toEqual([
			['m-both', 0, 'm'],
			['loose', 0, undefined]
		]);
	});

	it('groups by a label group, each subtask in its own value', () => {
		const s = groupDeep(tops, { by: 'label_group', group: 'Phase' }, ctx, kids, everyone);
		expect(shape(s)).toEqual({
			'lg:l-one': ['loose'],
			'lg:l-two': ['m-phase in Milestone 9'],
			'lg:none': ['m']
		});
		// The grandchild shares its parent's value, so it nests under it there.
		expect(rowsIn(s.find((x) => x.id === 'lg:l-two')!)).toEqual(['m-phase', '  m-phase-x']);
		expect(rowsIn(s.find((x) => x.id === 'lg:none')!)).toEqual(['m', '  m-test', '  m-both']);
	});

	it('shows a task once in each group it is in, nested in one and on its own in another', () => {
		// m-both's parent has ca-test too: it nests there, and is its own row in check.
		const withParent: Record<string, string[]> = { ...on, m: ['l-test'] };
		const s = groupDeep(
			tops,
			{ by: 'label' },
			{ ...ctx, taskLabels: (id) => withParent[id] ?? [] },
			kids,
			everyone
		);
		expect(shape(s)).toEqual({
			'l:l-test': ['m'],
			'l:l-check': ['m-both in Milestone 9'],
			'l:l-one': ['loose'],
			'l:l-two': ['m-phase in Milestone 9']
		});
		expect(rowsIn(s.find((x) => x.id === 'l:l-test')!)).toEqual(['m', '  m-test', '  m-both']);
		const all = s.flatMap((x) => groupRows(x, kids, new Set()).map((r) => r.key));
		expect(all.filter((k) => k.endsWith('/m-both'))).toEqual([
			'l:l-test/m-both',
			'l:l-check/m-both'
		]);
		expect(new Set(all).size).toBe(all.length);
	});

	it('counts each task once in its group for summaries', () => {
		const s = groupDeep(tops, { by: 'status' }, ctx, kids, everyone);
		const count = (id: string) =>
			groupTasksDeep(
				s.find((x) => x.id === id)!,
				kids
			).map((t) => t.id);
		expect(count('s:s-todo')).toEqual(['m', 'm-test', 'm-phase', 'm-phase-x']);
		expect(count('s:s-doing')).toEqual(['m-both', 'loose']);
	});

	it('leaves out what the filter hides, and shows a parent only over a match', () => {
		// Only ca-test matches: the milestone is kept only for its subtasks.
		const hit = (t: Task) => (on[t.id] ?? []).includes('l-test');
		const keeps = (t: Task): boolean => hit(t) || kids(t).some(keeps);
		const kept = (t: Task) => kids(t).filter(keeps);
		// Where a match nests under it, as the table shows it ungrouped.
		const status = groupDeep(tops.filter(keeps), { by: 'status' }, ctx, kept, hit);
		expect(shape(status)).toEqual({ 's:s-todo': ['m'], 's:s-doing': ['m-both in Milestone 9'] });
		expect(rowsIn(status.find((x) => x.id === 's:s-todo')!)).toEqual(['m', '  m-test']);
		// In no group where nothing under it matches.
		const label = groupDeep(tops.filter(keeps), { by: 'label' }, ctx, kept, hit);
		expect(shape(label)).toEqual({
			'l:l-test': ['m-test in Milestone 9', 'm-both in Milestone 9'],
			'l:l-check': ['m-both in Milestone 9']
		});
		// A list draws no subtasks under a task: there it is in no group at all.
		const list = groupDeep(tops.filter(keeps), { by: 'status' }, ctx, kept, hit, false);
		expect(shape(list)).toEqual({
			's:s-todo': ['m-test in Milestone 9'],
			's:s-doing': ['m-both in Milestone 9']
		});
	});

	it('places timeline rows the same way, each known by its group', () => {
		const dated = (t: Task) => ({ ...t, dueDate: '2026-12-03' });
		const d = new Map(
			[...[milestone, testKid, bothKid, phaseKid, loose]].map((t) => [t.id, dated(t)])
		);
		const dkids = (t: Task) => kids(t).map((k) => d.get(k.id) ?? k);
		const s = groupDeep(
			[milestone, loose].map((t) => d.get(t.id)!),
			{ by: 'label' },
			ctx,
			dkids,
			everyone
		);
		const { rows, unscheduled } = rowsOf(s, dkids, new Set(), true);
		expect(
			rows.map((r) =>
				r.kind === 'group' ? r.key : `${r.key}${r.partOf ? ` in ${r.partOf.title}` : ''}`
			)
		).toEqual([
			'g:l:l-test',
			'l:l-test/m-test in Milestone 9',
			'l:l-test/m-both in Milestone 9',
			'g:l:l-check',
			'l:l-check/m-both in Milestone 9',
			'g:l:l-one',
			'l:l-one/loose',
			'g:l:l-two',
			'l:l-two/m-phase in Milestone 9',
			'g:l:none',
			'l:none/m'
		]);
		// The undated grandchild waits in the tray once, under its dated parent.
		expect(unscheduled.map((t) => t.id)).toEqual(['m-phase-x']);
	});

	it('leaves an ungrouped view as it was: subtasks under their parents', () => {
		const s = groupTasks(tops, { by: 'none' }, ctx);
		expect(s[0].inside).toBeUndefined();
		expect(rowsIn(s[0])).toEqual([
			'm',
			'  m-test',
			'  m-both',
			'  m-phase',
			'    m-phase-x',
			'loose'
		]);
	});
});
