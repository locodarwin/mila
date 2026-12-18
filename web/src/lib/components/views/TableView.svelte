<script lang="ts">
	// A table of tasks with a display: what the filter leaves, sorted and
	// grouped as the display says, each task's subtasks under it. On a
	// phone it shows as list rows, with the same sort, grouping and fields.
	// Loaded only when a table is shown.
	import { keepsMatches, matcher, type FilterContext } from '../../filter';
	import { groupKeyLookup, labelSplit } from '../../labelGroupKey';
	import { session } from '../../session.svelte';
	import { localToday, type ViewEdit } from '../../sync/data';
	import { engine } from '../../sync/engine.svelte';
	import type { FieldType, Status, Task, ViewDisplay, ViewFilter } from '../../sync/entities';
	import {
		groupTasks,
		resolveDisplay,
		sortSaid,
		sortTasks,
		type DisplayLookups,
		type DisplayPath,
		type GroupContext,
		type SortContext
	} from '../../viewDisplay';
	import { groupDeep } from '../../groupDeep';
	import TaskSections from '../TaskSections.svelte';
	import Table from './Table.svelte';

	interface Props {
		ws: string;
		/** The view's project, or null for one across projects. */
		projectId: string | null;
		filter: ViewFilter;
		display: ViewDisplay;
		onchange: (
			edit: ViewEdit<ViewDisplay, Partial<Record<DisplayPath, unknown>>>,
			say?: (display: ViewDisplay) => string
		) => void | Promise<void>;
		label: string;
		emptyTitle: string;
		emptyHint: string;
		/**
		 * The tasks to start from, for a list of the app's own (Inbox, My Day,
		 * Upcoming); else the view's project's, or every live one's.
		 */
		scope?: Task[];
	}

	let {
		ws,
		projectId,
		filter,
		display,
		onchange,
		label,
		emptyTitle,
		emptyHint,
		scope: given
	}: Props = $props();
	const replica = $derived(engine.replica(ws));
	const me = $derived(session.user?.id ?? '');

	const values = $derived(replica?.fieldValuesByField() ?? new Map());
	const allFields = $derived(replica?.fields() ?? []);
	const look = $derived<DisplayLookups>({
		projectId,
		fields: projectId ? (replica?.fields(projectId) ?? []) : allFields,
		labels: replica?.labels() ?? []
	});
	const statusById = $derived.by(() => {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- made afresh by each derivation
		const out = new Map<string, Status>();
		for (const p of replica?.projects() ?? [])
			for (const s of replica?.statuses(p.id) ?? []) out.set(s.id, s);
		return out;
	});
	const ctx = $derived.by((): FilterContext => {
		const types = new Map<string, FieldType>(allFields.map((f) => [f.id, f.type]));
		return {
			me,
			today: localToday(),
			category: (t) =>
				(t.statusId && statusById.get(t.statusId)?.category) || (t.completedAt ? 'done' : 'todo'),
			labels: (id) => (replica?.taskLabels(id) ?? []).map((l) => l.id),
			labelGroup: groupKeyLookup(look.labels ?? []),
			assignees: (id) => replica?.assignees(id) ?? [],
			blocked: (id) => replica?.isBlocked(id) ?? false,
			blocking: (id) => replica?.isBlocking(id) ?? false,
			entries: (id) => replica?.timeEntries(id) ?? [],
			fieldType: (id) => types.get(id),
			value: (task, field) => values.get(field)?.get(task)
		};
	});
	const resolved = $derived(resolveDisplay(display, 'table', look));
	const sortCtx = $derived<SortContext>({
		category: ctx.category,
		status: (t) => (t.statusId ? statusById.get(t.statusId) : undefined),
		projects: replica?.projects() ?? [],
		times: (id) => replica?.taskTimes(id) ?? { created: '', updated: '' },
		fields: look.fields,
		values,
		memberName: (id) => session.memberName(ws, id),
		logged: (id) => replica?.logged(id) ?? 0,
		labels: look.labels,
		taskLabels: ctx.labels
	});
	// The filter and context are read here, not only when a task is asked about, so a
	// change to either makes a new matcher, and keepsMatches a fresh memory of answers.
	const hit = $derived.by(() => {
		const f = matcher(filter);
		const c = ctx;
		return (t: Task) => f(t, c);
	});
	const keeps = $derived(keepsMatches(hit, (id) => replica?.subtasks(id) ?? []));
	const tasks = $derived.by(() => {
		if (!replica) return [];
		// Across projects, tasks in archived or deleted projects stay out.
		const live = new Set(replica.projects().map((p) => p.id));
		const scope =
			given ??
			(projectId
				? replica.tasks(projectId)
				: replica.allTasks().filter((t) => !t.parentId && (!t.projectId || live.has(t.projectId))));
		return scope.filter(keeps);
	});
	const sorted = $derived(sortTasks(tasks, resolved.sort, sortCtx));
	const members = $derived(session.members(ws).map((m) => ({ userId: m.userId, name: m.name })));
	/**
	 * A task's subtasks here: those the filter keeps, and those leading to
	 * one, in the view's order. A match always shows, under the task it is part of.
	 */
	const kids = $derived((task: Task) =>
		sortTasks((replica?.subtasks(task.id) ?? []).filter(keeps), resolved.sort, sortCtx)
	);
	// Grouped, each task is in its own groups, subtasks too: one nests under its
	// parent only where the parent is in the same group (groupDeep.ts).
	const groupCtx = $derived<GroupContext>({
		me,
		today: localToday(),
		projectId,
		projects: replica?.projects() ?? [],
		statuses: projectId ? (replica?.statuses(projectId) ?? []) : [],
		category: ctx.category,
		labels: replica?.labels() ?? [],
		taskLabels: ctx.labels,
		assignees: ctx.assignees,
		fields: look.fields,
		values,
		members,
		nameOf: (id) => session.nameOf(ws, id)
	});
	const sections = $derived(
		resolved.group.by === 'none'
			? groupTasks(sorted, resolved.group, groupCtx)
			: groupDeep(sorted, resolved.group, groupCtx, kids, hit)
	);
	const manual = $derived(resolved.sort.length === 0);
	const fixed = $derived(
		!manual
			? `${sortSaid(resolved.sort, look.fields, look.labels)}. Clear the sort to move tasks.`
			: !projectId && resolved.group.by !== 'project'
				? 'This table mixes projects, each in its own order. Group by project to move tasks.'
				: undefined
	);

	// Phones show the rows as a list.
	let phone = $state(typeof matchMedia === 'function' && matchMedia('(max-width: 720px)').matches);
	$effect(() => {
		if (typeof matchMedia !== 'function') return;
		const q = matchMedia('(max-width: 720px)');
		const on = () => (phone = q.matches);
		q.addEventListener('change', on);
		return () => q.removeEventListener('change', on);
	});
	const shownSet = $derived(new Set(resolved.shown));
</script>

{#if phone}
	<div class="list">
		<TaskSections
			{ws}
			{sections}
			shown={shownSet}
			labelsOf={labelSplit(resolved.shown)}
			{fixed}
			{label}
			{emptyTitle}
			{emptyHint}
		/>
	</div>
{:else}
	<Table
		{ws}
		{sections}
		group={resolved.group}
		sort={resolved.sort}
		{display}
		{look}
		shown={resolved.shown}
		{kids}
		counts={hit}
		{manual}
		{fixed}
		{onchange}
		{label}
		{emptyTitle}
		{emptyHint}
	/>
{/if}

<style>
	/* A phone's rows reach the screen's edges, and scroll clear of the add button. */
	.list {
		padding: 0 0 var(--fab-room, 0px);
	}
</style>
