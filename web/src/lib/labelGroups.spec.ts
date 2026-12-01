import { describe, expect, it } from 'vitest';
import { boardColumns } from './boardColumns';
import { matches, type FilterContext } from './filter';
import {
	findGroup,
	groupFieldId,
	groupKeyLookup,
	labelGroups,
	labelIdsOf,
	sameFieldKey,
	splitLabel,
	valueOf
} from './labelGroups';
import { shownGroupKeys, splitShown } from './labelGroupKey';
import { groupValueChange } from './groupValue';
import type { Label, Task } from './sync/entities';
import { groupWrite, summarize, tableColumns, type SummaryContext } from './table';
import {
	differs,
	groupSaid,
	groupTasks,
	offeredFields,
	resolveDisplay,
	shownPatch,
	sortSaid,
	sortTasks,
	type ColumnContext,
	type DisplayLookups,
	type GroupContext,
	type SortContext
} from './viewDisplay';

const label = (id: string, name: string, sortKey: string, color = 'blue'): Label => ({
	id,
	name,
	color,
	sortKey
});

// In Labels order: Low, Medium, High, then Risk's, with one spelled oddly.
const labels: Label[] = [
	label('high', 'Complexity: High', 'a2', 'red'),
	label('low', 'Complexity: Low', 'a0', 'green'),
	label('med', ' complexity :  Medium', 'a1', 'yellow'),
	label('home', 'Home', 'a3'),
	label('risk', 'Risk: Some', 'a4'),
	label('odd', 'Size:Big', 'a5')
];

const task = (id: string, over: Partial<Task> = {}): Task => ({
	id,
	projectId: 'p1',
	statusId: null,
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

// a: High; b: Low; c: none of the group; d: High and Low.
const on: Record<string, string[]> = {
	a: ['high', 'home'],
	b: ['low'],
	c: ['home'],
	d: ['low', 'high']
};
const taskLabels = (id: string) => on[id] ?? [];
const tasks = ['a', 'b', 'c', 'd'].map((id) => task(id));
const ids = (list: Task[]) => list.map((t) => t.id);

describe('label groups', () => {
	it('reads a group and value from a label named "Group: value"', () => {
		expect(splitLabel('Complexity: Low')).toEqual({ group: 'Complexity', value: 'Low' });
		expect(splitLabel('  Complexity :   Very high ')).toEqual({
			group: 'Complexity',
			value: 'Very high'
		});
		// Split on the first colon and space.
		expect(splitLabel('Time: 10: 30')).toEqual({ group: 'Time', value: '10: 30' });
	});

	it('puts a label without the pattern in no group', () => {
		expect(splitLabel('Home')).toBeNull();
		expect(splitLabel('Size:Big')).toBeNull();
		expect(splitLabel(': Low')).toBeNull();
		expect(splitLabel('Size: ')).toBeNull();
	});

	it('makes groups in Labels order, matched without case or spaces, spelled by their first label', () => {
		const groups = labelGroups(labels);
		expect(groups.map((g) => [g.name, g.labels.map(valueOf)])).toEqual([
			['Complexity', ['Low', 'Medium', 'High']],
			['Risk', ['Some']]
		]);
		expect(findGroup(groups, '  COMPLEXITY ')?.name).toBe('Complexity');
		expect(findGroup(groups, 'Size')).toBeUndefined();
		// A group of one label is a group; its first label decides the spelling.
		expect(labelGroups([label('x', 'risk: Low', 'a0'), ...labels])[1].name).toBe('risk');
	});

	it('looks up each label group key once', () => {
		const key = groupKeyLookup(labels);
		expect(['med', 'home', 'odd', 'gone'].map(key)).toEqual([
			'complexity',
			undefined,
			undefined,
			undefined
		]);
	});

	it('names a shown group the same whatever its case', () => {
		expect(sameFieldKey(groupFieldId('Complexity'))).toBe(sameFieldKey('label_group: complexity'));
		expect(sameFieldKey('labels')).toBe('labels');
		expect(
			shownGroupKeys(new Set(['labels', 'label_group: RISK', 'label_group:Complexity']))
		).toEqual(['risk', 'complexity']);
		expect(shownGroupKeys(['status'])).toEqual([]);
	});

	it('leaves a group shown on its own out of the general labels', () => {
		const byId = (ids: string[]) => labels.filter((l) => ids.includes(l.id));
		const names = (list: Label[]) => list.map((l) => l.name);
		// Typo's labels: Low and Home, with Risk shown first, then Complexity.
		const typo = byId(['low', 'home', 'risk']);
		const parts = splitShown(typo, shownGroupKeys(['label_group:Risk', 'label_group:complexity']));
		expect(names(parts.rest)).toEqual(['Home']);
		expect(names(parts.grouped)).toEqual(['Risk: Some', 'Complexity: Low']);
		expect(splitShown(typo, [])).toEqual({ rest: typo, grouped: [] });
		// A table's Labels column leaves out its group columns' labels.
		expect([...labelIdsOf(labelGroups(labels).slice(0, 1))]).toEqual(['low', 'med', 'high']);
	});
});

describe('giving a task a group value', () => {
	// The group's labels in order: Low, Medium, High.
	const group = labelGroups(labels)[0].labels.map((l) => l.id);

	it('takes off its other labels of the group and puts on the one', () => {
		expect(groupValueChange(group, ['low', 'home'], 'high', false)).toEqual({
			off: ['low'],
			add: 'high'
		});
		expect(groupValueChange(group, ['low', 'high', 'home'], null, false)).toEqual({
			off: ['low', 'high'],
			add: null
		});
		expect(groupValueChange(group, ['home'], 'med', false)).toEqual({ off: [], add: 'med' });
	});

	it('leaves a board card in its own column as it is, a second label too', () => {
		expect(groupValueChange(group, ['low', 'high'], 'low', false)).toBeNull();
		expect(groupValueChange(group, ['home'], null, false)).toBeNull();
	});

	it('in a table, leaves the task the one label of the group', () => {
		expect(groupValueChange(group, ['low', 'high'], 'low', true)).toEqual({
			off: ['high'],
			add: null
		});
		expect(groupValueChange(group, ['low'], 'low', true)).toBeNull();
	});
});

describe('label groups in a view', () => {
	const look = (over: Partial<DisplayLookups> = {}): DisplayLookups => ({
		projectId: 'p1',
		fields: [],
		labels,
		...over
	});
	const sortCtx = (over: Partial<SortContext> = {}): SortContext => ({
		category: () => 'todo',
		status: () => undefined,
		projects: [],
		times: () => ({ created: '', updated: '' }),
		fields: [],
		values: new Map(),
		memberName: () => undefined,
		labels,
		taskLabels,
		...over
	});

	it('sorts by the place of the value, the earlier of two, none last either way', () => {
		const asc = sortTasks(
			tasks,
			[{ by: 'label_group', group: 'complexity', dir: 'asc' }],
			sortCtx()
		);
		expect(ids(asc)).toEqual(['b', 'd', 'a', 'c']);
		const desc = sortTasks(
			tasks,
			[{ by: 'label_group', group: 'Complexity', dir: 'desc' }],
			sortCtx()
		);
		expect(ids(desc)).toEqual(['a', 'b', 'd', 'c']);
		expect(sortSaid([{ by: 'label_group', group: 'COMPLEXITY', dir: 'asc' }], [], labels)).toBe(
			'Sorted by Complexity, first to last'
		);
	});

	it('groups by value in order, a task under each of its values, then None', () => {
		const ctx: GroupContext = {
			me: 'u1',
			today: '2026-12-01',
			projectId: 'p1',
			projects: [],
			statuses: [],
			category: () => 'todo',
			labels,
			taskLabels,
			assignees: () => [],
			fields: [],
			values: new Map(),
			members: [],
			nameOf: () => ''
		};
		const sections = groupTasks(tasks, { by: 'label_group', group: 'Complexity' }, ctx);
		expect(sections.map((s) => [s.id, s.title, ids(s.tasks)])).toEqual([
			['lg:low', 'Low', ['b', 'd']],
			['lg:med', 'Medium', []],
			['lg:high', 'High', ['a', 'd']],
			['lg:none', 'None', ['c']]
		]);
		expect(groupSaid({ by: 'label_group', group: 'complexity' }, [], labels)).toBe(
			'Grouped by Complexity'
		);
	});

	it('makes board columns by value, each card in its first value, writing the swap', () => {
		const ctx: ColumnContext = {
			me: 'u1',
			statuses: [],
			fields: [],
			values: new Map(),
			members: [],
			nameOf: () => '',
			labels,
			taskLabels
		};
		const cols = boardColumns({ by: 'label_group', group: 'Complexity' }, ctx);
		expect(cols.map((c) => [c.id, c.title, ids(tasks.filter(c.has))])).toEqual([
			['lg:low', 'Low', ['b', 'd']],
			['lg:med', 'Medium', []],
			['lg:high', 'High', ['a']],
			['lg:none', 'None', ['c']]
		]);
		expect(cols[0].icon).toEqual({ kind: 'color', color: 'green' });
		expect(cols.map((c) => c.write)).toEqual([
			{ labelGroup: 'complexity', labels: ['low', 'med', 'high'], label: 'low' },
			{ labelGroup: 'complexity', labels: ['low', 'med', 'high'], label: 'med' },
			{ labelGroup: 'complexity', labels: ['low', 'med', 'high'], label: 'high' },
			{ labelGroup: 'complexity', labels: ['low', 'med', 'high'], label: null }
		]);
	});

	it('uses a group only while a label has it, and shows a group only when asked', () => {
		const display = {
			sort: [{ by: 'label_group' as const, group: 'Complexity', dir: 'asc' as const }],
			group: { by: 'label_group' as const, group: 'complexity' },
			columns: { by: 'label_group' as const, group: 'Risk' }
		};
		const list = resolveDisplay(display, 'list', look());
		expect(list.sort).toEqual(display.sort);
		expect(list.group).toEqual(display.group);
		expect(differs(list, 'list', look())).toBe(true);
		expect(resolveDisplay(display, 'board', look({ projectId: null })).columns).toEqual(
			display.columns
		);
		const gone = resolveDisplay(display, 'board', look({ labels: labels.slice(3, 4) }));
		expect(gone.sort).toEqual([]);
		expect(gone.columns).toEqual({ by: 'status' });
		expect(resolveDisplay({ group: { by: 'label_group' } }, 'list', look()).group).toEqual({
			by: 'status'
		});

		expect(offeredFields(look()).map((f) => f.id)).toContain('label_group:Complexity');
		expect(resolveDisplay({}, 'table', look()).shown).not.toContain('label_group:Complexity');
		const shown = resolveDisplay(
			{ fields: { table: { show: ['label_group:RISK', 'label_group:Gone'] } } },
			'table',
			look()
		).shown;
		expect(shown.filter((id) => id.startsWith('label_group:'))).toEqual(['label_group:Risk']);
	});

	it('turns a group off whatever case it was turned on in', () => {
		const display = { fields: { board: { show: ['label_group:complexity'] } } };
		expect(shownPatch(display, 'board', 'label_group:Complexity', false)).toBeUndefined();
		expect(shownPatch({}, 'board', 'label_group:Complexity', true)).toEqual({
			show: ['label_group:Complexity']
		});
	});
});

describe('label groups in a table', () => {
	const summaryCtx: SummaryContext = {
		today: '2026-12-01',
		category: () => 'todo',
		projects: [],
		assignees: () => [],
		labels: taskLabels,
		values: new Map(),
		nameOf: () => '',
		count: () => 0,
		formatDate: (d) => d,
		formatNumber: (n) => String(n)
	};

	it('has a column named for the group, sorted by it, keeping its place and width', () => {
		const cols = tableColumns(
			['status', 'labels', 'label_group:Complexity'],
			{
				order: ['label_group:complexity', 'status'],
				widths: [{ col: 'label_group:COMPLEXITY', px: 200 }]
			},
			[],
			labels
		);
		expect(cols.map((c) => c.id)).toEqual(['title', 'label_group:Complexity', 'status', 'labels']);
		const group = cols[1];
		expect(group).toMatchObject({
			label: 'Complexity',
			kind: 'group',
			width: 200,
			sort: { by: 'label_group', group: 'Complexity' },
			editable: false
		});
	});

	it('counts each value in order, the tasks with none last', () => {
		const [, col] = tableColumns(['label_group:Complexity'], {}, [], labels);
		const s = summarize('bar', col, tasks, summaryCtx);
		expect(s?.kind === 'bar' && s.parts.map((p) => [p.label, p.count])).toEqual([
			['Low', 2],
			['High', 2],
			['None', 1]
		]);
		expect(summarize('filled', col, tasks, summaryCtx)).toMatchObject({ text: '3 of 4' });
	});

	it('gives a task dropped in a group that label of the group alone', () => {
		const by = { by: 'label_group' as const, group: 'Complexity' };
		expect(groupWrite(by, 'lg:med', labels)).toEqual({
			labelGroup: 'complexity',
			labels: ['low', 'med', 'high'],
			label: 'med'
		});
		expect(groupWrite(by, 'lg:none', labels)).toEqual({
			labelGroup: 'complexity',
			labels: ['low', 'med', 'high'],
			label: null
		});
		expect(groupWrite(by, 'lg:med', [])).toBeNull();
	});
});

describe('label groups in a filter', () => {
	const ctx: FilterContext = {
		me: 'u1',
		today: '2026-12-01',
		category: () => 'todo',
		labels: taskLabels,
		labelGroup: groupKeyLookup(labels),
		assignees: () => []
	};
	const kept = (labelGroups: unknown[]) =>
		ids(tasks.filter((t) => matches(t, { labelGroups } as never, ctx)));

	it('keeps tasks with any value chosen, with none of the group, or with any of it', () => {
		expect(kept([{ group: 'complexity', op: 'any', value: ['low', 'med'] }])).toEqual(['b', 'd']);
		expect(kept([{ group: 'Complexity', op: 'empty' }])).toEqual(['c']);
		expect(kept([{ group: 'Complexity', op: 'not_empty' }])).toEqual(['a', 'b', 'd']);
		expect(kept([{ group: 'Gone', op: 'empty' }])).toEqual(['a', 'b', 'c', 'd']);
	});
});
