<script lang="ts">
	import Plus from '@lucide/svelte/icons/plus';
	import { tick } from 'svelte';
	import Button from '../Button.svelte';
	import Checkbox from '../Checkbox.svelte';
	import ToggleChip from './ToggleChip.svelte';
	import type { ViewEdit } from '../../sync/data';
	import FieldConditionRow from './FieldCondition.svelte';
	import { CATEGORY_LABELS, FIELD_OPS, filterCount, statusChoices } from '../../filter';
	import { session } from '../../session.svelte';
	import { engine } from '../../sync/engine.svelte';
	import type {
		DueFilter,
		FieldCondition,
		LabelGroupCondition,
		Priority,
		ViewFilter
	} from '../../sync/entities';
	import { groupKey, labelGroups, valueOf, type LabelGroup } from '../../labelGroups';

	interface Props {
		ws: string;
		filter: ViewFilter;
		/** Offers a project choice only for views across the workspace. */
		acrossProjects: boolean;
		/** The view's project, whose fields conditions can be on; else every field. */
		projectId?: string | null;
		/**
		 * A change: the parts it sets (undefined takes one away), or how to
		 * work them out from the filter as it stands when it is saved, so
		 * quick changes to a list build on each other.
		 */
		onchange: (edit: ViewEdit<ViewFilter, Partial<ViewFilter>>) => void | Promise<void>;
		/** Escape inside the panel. */
		onclose?: () => void;
		/**
		 * Parts that mean nothing here: My Day's own list has no use for "In
		 * my My Day", nor Reports, which count finished tasks, for "Show
		 * finished tasks".
		 */
		hide?: ('myDay' | 'showDone')[];
	}

	let { ws, filter, acrossProjects, projectId = null, onchange, onclose, hide }: Props = $props();
	let panel = $state<HTMLElement>();
	const uid = $props.id();
	const replica = $derived(engine.replica(ws));
	const fields = $derived(replica?.fields(projectId ?? undefined) ?? []);
	// Fields of a type from a newer app cannot start a condition here.
	const usable = $derived(fields.filter((f) => FIELD_OPS[f.type]));
	// Parts of the wrong type (from a broken app) read as unset here, though
	// the view shows nothing until they are set again; a condition that is
	// not an object reads as one on no field, which can be removed.
	const listOf = (f: ViewFilter) => (Array.isArray(f.fields) ? (f.fields as FieldCondition[]) : []);
	const chosen = (f: ViewFilter, key: ListKey): string[] => {
		const v: unknown = f[key];
		return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [];
	};
	const asCondition = (c: unknown): FieldCondition =>
		typeof c === 'object' && c !== null && !Array.isArray(c)
			? (c as FieldCondition)
			: ({} as FieldCondition);
	const conditions = $derived(listOf(filter));
	/** Changes the conditions as they stand when the change is saved. */
	const setConditions = (edit: (all: FieldCondition[]) => FieldCondition[]) =>
		onchange((f) => {
			const next = edit(listOf(f));
			return { fields: next.length ? next : undefined };
		});
	function addCondition() {
		const f = usable[0];
		if (!f) return;
		const op = FIELD_OPS[f.type][0];
		// A number or a date starts at 0 (today), so the new condition says something.
		const value = f.type === 'number' || f.type === 'date' ? 0 : undefined;
		void setConditions((all) => [...all, { field: f.id, op, value }]);
	}
	/** Removes a condition; focus goes to the next one's Remove, else to Add. */
	async function removeCondition(i: number) {
		await setConditions((all) => all.filter((_, j) => j !== i));
		await tick();
		const next =
			panel?.querySelectorAll<HTMLElement>('[data-remove-condition]')[i] ??
			panel?.querySelector<HTMLElement>('[data-add-condition]') ??
			panel?.querySelector<HTMLElement>('input');
		next?.focus();
	}

	// Label groups ("Complexity: Low"): a row each, whose chips pick its
	// values, or any or none of it. One condition a group; others it holds
	// are kept as they are. A condition on a group no label has any more
	// is shown so it can be removed.
	const groupsHere = $derived(labelGroups(replica?.labels() ?? []));
	const groupConditions = (f: ViewFilter): unknown[] =>
		Array.isArray(f.labelGroups) ? (f.labelGroups as unknown[]) : [];
	const keyOfCondition = (c: unknown): string | null =>
		typeof c === 'object' && c !== null && typeof (c as LabelGroupCondition).group === 'string'
			? groupKey((c as LabelGroupCondition).group)
			: null;
	const conditionOf = (f: ViewFilter, g: LabelGroup) =>
		groupConditions(f).find((c) => keyOfCondition(c) === g.key) as LabelGroupCondition | undefined;
	const lostGroups = $derived(
		groupConditions(filter)
			.map((c, i) => ({ c, i }))
			.filter(({ c }) => !groupsHere.some((g) => g.key === keyOfCondition(c)))
	);
	/** Sets a group's condition (null takes it away), in its place, as the filter stands when saved. */
	function setGroupCondition(
		g: LabelGroup,
		next: (current: LabelGroupCondition | undefined) => LabelGroupCondition | null
	) {
		void onchange((f) => {
			const all = groupConditions(f);
			const at = all.findIndex((c) => keyOfCondition(c) === g.key);
			const made = next(at < 0 ? undefined : (all[at] as LabelGroupCondition));
			const list =
				at < 0
					? made
						? [...all, made]
						: all
					: made
						? all.map((c, i) => (i === at ? made : c))
						: all.filter((_, i) => i !== at);
			return { labelGroups: list.length ? (list as LabelGroupCondition[]) : undefined };
		});
	}
	const chosenIn = (c: LabelGroupCondition | undefined): string[] =>
		c?.op === 'any' && Array.isArray(c.value)
			? c.value.filter((x): x is string => typeof x === 'string')
			: [];
	function toggleGroupValue(g: LabelGroup, labelId: string) {
		setGroupCondition(g, (c) => {
			const now = chosenIn(c);
			const value = now.includes(labelId) ? now.filter((x) => x !== labelId) : [...now, labelId];
			return value.length ? { group: g.name, op: 'any', value } : null;
		});
	}
	function toggleGroupOp(g: LabelGroup, op: 'empty' | 'not_empty') {
		setGroupCondition(g, (c) => (c?.op === op ? null : { group: g.name, op }));
	}
	/** Takes out a condition shown as not available, if it is still where it was. */
	function removeLost(i: number, c: unknown) {
		const was = JSON.stringify(c);
		void onchange((f) => {
			const list = groupConditions(f).filter((x, j) => j !== i || JSON.stringify(x) !== was);
			return { labelGroups: list.length ? (list as LabelGroupCondition[]) : undefined };
		});
	}

	type ListKey =
		| 'projects'
		| 'statuses'
		| 'statusIds'
		| 'priorities'
		| 'labels'
		| 'assignees'
		| 'dependencies'
		| 'time';

	// Every time condition must hold, so having an estimate and having none
	// take each other's place rather than match nothing together.
	const OPPOSITE: Record<string, string> = { estimated: 'unestimated', unestimated: 'estimated' };

	function toggle(key: ListKey, value: string) {
		void onchange((f) => {
			const list = chosen(f, key).filter((v) => key !== 'time' || v !== OPPOSITE[value]);
			const next = list.includes(value) ? list.filter((v) => v !== value) : [...list, value];
			return { [key]: next.length ? next : undefined };
		});
	}

	// Statuses by name beside the categories, from the projects in view: the
	// view's project, else the projects the filter picks, else every one.
	const inView = $derived.by(() => {
		if (projectId) return [projectId];
		const picked = chosen(filter, 'projects').filter((p) => p !== 'inbox');
		return picked.length ? picked : (replica?.projects() ?? []).map((p) => p.id);
	});
	const ownStatuses = $derived(statusChoices(inView.flatMap((p) => replica?.statuses(p) ?? [])));
	/** Whether a status choice is on: all its statuses picked, some, or none. */
	const pickedOf = (ids: string[]): boolean | 'mixed' => {
		const on = chosen(filter, 'statusIds');
		const n = ids.filter((id) => on.includes(id)).length;
		return n === 0 ? false : n === ids.length ? true : 'mixed';
	};
	/** Picks every status of a name, or, when all are picked, none. */
	function toggleStatus(ids: string[]) {
		void onchange((f) => {
			const list = chosen(f, 'statusIds');
			const next = ids.every((id) => list.includes(id))
				? list.filter((id) => !ids.includes(id))
				: [...list, ...ids.filter((id) => !list.includes(id))];
			return { statusIds: next.length ? next : undefined };
		});
	}
	const priorities: { value: Priority; label: string }[] = [
		{ value: 'urgent', label: 'Urgent' },
		{ value: 'high', label: 'High' },
		{ value: 'medium', label: 'Medium' },
		{ value: 'low', label: 'Low' },
		{ value: 'none', label: 'No priority' }
	];
	const dues: { value: DueFilter | ''; label: string }[] = [
		{ value: '', label: 'Any time' },
		{ value: 'overdue', label: 'Overdue' },
		{ value: 'today', label: 'Due today or before' },
		{ value: 'week', label: 'Due within a week' },
		{ value: 'dated', label: 'Has a due date' },
		{ value: 'none', label: 'No due date' }
	];
	const groups = $derived([
		...(acrossProjects
			? [
					{
						key: 'projects' as const,
						label: 'Project',
						items: [
							{ value: 'inbox', label: 'Inbox' },
							...(replica?.projects() ?? []).map((p) => ({ value: p.id, label: p.name }))
						]
					}
				]
			: []),
		{ key: 'statuses' as const, label: 'Status', items: CATEGORY_LABELS },
		{ key: 'priorities' as const, label: 'Priority', items: priorities },
		{
			key: 'labels' as const,
			label: 'Label',
			items: (replica?.labels() ?? []).map((l) => ({ value: l.id, label: l.name }))
		},
		{
			key: 'assignees' as const,
			label: 'Assignee',
			items: [
				{ value: 'me', label: 'Me' },
				...session
					.members(ws)
					.filter((m) => m.userId !== session.user?.id)
					.map((m) => ({ value: m.userId, label: m.name }))
			]
		},
		{
			key: 'dependencies' as const,
			label: 'Dependencies',
			items: [
				{ value: 'blocked', label: 'Is blocked' },
				{ value: 'blocking', label: 'Is blocking' }
			]
		},
		{
			key: 'time' as const,
			label: 'Time',
			items: [
				{ value: 'estimated', label: 'Has an estimate' },
				{ value: 'unestimated', label: 'No estimate' },
				{ value: 'over', label: 'Over the estimate' },
				{ value: 'recent', label: 'Logged in the last 7 days' },
				{ value: 'mine', label: 'Logged by me' }
			]
		}
	]);

	type Group = (typeof groups)[number];
	// The rows in three sections: what and where, labels, people and time.
	const FIRST: ListKey[] = ['projects', 'statuses', 'priorities'];
	const PEOPLE: ListKey[] = ['assignees', 'dependencies', 'time'];
	const groupOf = (key: ListKey) => groups.find((g) => g.key === key);
	const shown = (g: Group | undefined): g is Group => !!g && g.items.length > 0;
	const labelRow = $derived(groupOf('labels'));
	const hasLabels = $derived(shown(labelRow) || groupsHere.length > 0 || lostGroups.length > 0);

	// The header: how many parts are set, as the Filter button's badge
	// counts them, and Clear all, one change and so one undo.
	const active = $derived(filterCount(filter));
	async function clearAll() {
		await onchange(
			(f) => Object.fromEntries(Object.keys(f).map((k) => [k, undefined])) as Partial<ViewFilter>
		);
		await tick();
		// Clear all goes away with what it cleared; focus stays in the panel.
		panel?.querySelector<HTMLElement>('input')?.focus();
	}
</script>

{#snippet chipRow(g: Group)}
	<div class="row" role="group" aria-label={g.label}>
		<span class="name">{g.label}</span>
		<div class="chips">
			{#each g.items as item (item.value)}
				<ToggleChip
					pressed={chosen(filter, g.key).includes(item.value)}
					onclick={() => toggle(g.key, item.value)}>{item.label}</ToggleChip
				>
			{/each}
			{#if g.key === 'statuses'}
				{#each ownStatuses as s (s.ids[0])}
					{@const on = pickedOf(s.ids)}
					<!-- Some of a name's statuses picked: a project added it since. -->
					<ToggleChip
						pressed={on}
						title={on === 'mixed'
							? `${s.name}: picked in some projects only; click to pick it in all`
							: undefined}
						onclick={() => toggleStatus(s.ids)}>{s.name}</ToggleChip
					>
				{/each}
			{/if}
		</div>
	</div>
{/snippet}

<!-- Escape from any control in it closes the panel. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
	class="panel"
	role="group"
	aria-label="Filter"
	bind:this={panel}
	onkeydown={(e) => {
		if (e.key === 'Escape' && onclose) {
			e.preventDefault();
			onclose();
		}
	}}
>
	<div class="top">
		<span class="title">Filter</span>
		{#if active}
			<span class="count tabular">{active} active</span>
			<span class="clear">
				<Button size="sm" title="Take away every part of this filter" onclick={clearAll}
					>Clear all</Button
				>
			</span>
		{/if}
	</div>

	<div class="section">
		<label class="row">
			<span class="name">Words</span>
			<input
				type="search"
				aria-label="Words in the title or notes"
				placeholder="In the title or notes"
				value={typeof filter.text === 'string' ? filter.text : ''}
				onchange={(e) => onchange({ text: e.currentTarget.value.trim() || undefined })}
			/>
		</label>
		{#each FIRST as key (key)}
			{@const g = groupOf(key)}
			{#if shown(g)}{@render chipRow(g)}{/if}
		{/each}
	</div>

	{#if hasLabels}
		<div class="section">
			<div class="heading">Labels</div>
			{#if shown(labelRow)}{@render chipRow(labelRow)}{/if}
			{#each groupsHere as lg (lg.key)}
				{@const c = conditionOf(filter, lg)}
				{@const picked = chosenIn(c)}
				<div class="row" role="group" aria-label={lg.name}>
					<span class="name">{lg.name}</span>
					<div class="chips">
						{#each lg.labels as l (l.id)}
							<ToggleChip pressed={picked.includes(l.id)} onclick={() => toggleGroupValue(lg, l.id)}
								>{valueOf(l)}</ToggleChip
							>
						{/each}
						{#each [{ op: 'not_empty' as const, label: `Any ${lg.name}` }, { op: 'empty' as const, label: `No ${lg.name}` }] as o (o.op)}
							<ToggleChip pressed={c?.op === o.op} onclick={() => toggleGroupOp(lg, o.op)}
								>{o.label}</ToggleChip
							>
						{/each}
					</div>
				</div>
			{/each}
			{#each lostGroups as { c, i } (i)}
				{@const name =
					keyOfCondition(c) === null
						? 'A label group'
						: (c as LabelGroupCondition).group.trim() || 'A label group'}
				<div class="row" role="group" aria-label={name}>
					<span class="name">{name}</span>
					<div class="chips">
						<span class="note">Not available</span>
						<button
							type="button"
							class="link"
							aria-label={`Remove the condition on ${name}`}
							onclick={() => removeLost(i, c)}>Remove</button
						>
					</div>
				</div>
			{/each}
		</div>
	{/if}

	<div class="section">
		<div class="heading">People and time</div>
		{#each PEOPLE as key (key)}
			{@const g = groupOf(key)}
			{#if shown(g)}{@render chipRow(g)}{/if}
		{/each}
		<div class="row">
			<label class="name" for={`${uid}-due`}>Due</label>
			<div class="line">
				<select
					id={`${uid}-due`}
					value={typeof filter.due === 'string' ? filter.due : ''}
					onchange={(e) =>
						onchange({ due: (e.currentTarget.value || undefined) as DueFilter | undefined })}
				>
					{#each dues as d (d.value)}<option value={d.value}>{d.label}</option>{/each}
				</select>
				{#if !hide?.includes('myDay')}
					<Checkbox
						label="In my My Day"
						checked={filter.myDay === true}
						onchange={(on) => onchange({ myDay: on || undefined })}
					/>
				{/if}
				{#if !hide?.includes('showDone')}
					<Checkbox
						label="Show finished tasks"
						checked={filter.showDone === true}
						onchange={(on) => onchange({ showDone: on || undefined })}
					/>
				{/if}
			</div>
		</div>
		{#if fields.length || conditions.length}
			<div class="row" role="group" aria-label="Fields">
				<span class="name">Fields</span>
				<div class="conditions">
					{#each conditions as c, i (i)}
						<FieldConditionRow
							{ws}
							condition={asCondition(c)}
							{fields}
							n={i + 1}
							onchange={(edit) =>
								void setConditions((all) =>
									all.map((x, j) => (j === i ? edit(asCondition(x)) : x))
								)}
							onremove={() => removeCondition(i)}
						/>
					{/each}
					{#if usable.length}
						<button class="link" type="button" data-add-condition onclick={addCondition}
							><Plus size={14} />Add a field condition</button
						>
					{/if}
				</div>
			</div>
		{/if}
	</div>
</div>

<style>
	/* Two columns every row shares, through subgrid: the names, right
	   aligned and as wide as the longest (long label group names wrap past
	   a cap that grows with the font size), then the choices. */
	.panel {
		position: relative;
		display: grid;
		grid-template-columns: fit-content(calc(10rem * var(--ui-scale))) minmax(0, 1fr);
		column-gap: var(--space-4);
		padding: var(--space-3) var(--space-4) calc(var(--space-3) - 1px);
		border-bottom: var(--border-width) solid var(--border);
		background: var(--surface-1);
	}
	.top {
		grid-column: 1 / -1;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
		min-height: max(var(--tap-min), calc(28px * var(--control-scale)));
		padding-bottom: var(--space-2);
	}
	.title {
		font-size: var(--text-sm);
		font-weight: 600;
	}
	.count {
		padding: 1px var(--space-2);
		border-radius: var(--radius-full);
		background: var(--accent-soft);
		color: var(--accent-text);
		font-size: var(--text-xs);
		font-weight: 550;
	}
	.clear {
		margin-left: auto;
	}
	.section {
		grid-column: 1 / -1;
		display: grid;
		grid-template-columns: subgrid;
		row-gap: var(--space-3);
		padding-block: var(--space-4);
		border-top: var(--border-width) solid var(--border);
	}
	.top + .section {
		padding-top: var(--space-2);
		border-top: none;
	}
	.section:last-child {
		padding-bottom: var(--space-2);
	}
	.heading {
		grid-column: 1 / -1;
		color: var(--text-muted);
		font-size: var(--text-xs);
		font-weight: 600;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	/* Each name sits on the first line of its choices: their text shares a baseline. */
	.row {
		grid-column: 1 / -1;
		display: grid;
		grid-template-columns: subgrid;
		align-items: baseline;
	}
	.name {
		color: var(--text-secondary);
		font-size: var(--text-sm);
		text-align: right;
		overflow-wrap: anywhere;
	}
	input,
	select {
		min-height: max(var(--tap-min), calc(30px * var(--control-scale)));
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--input-border);
		border-radius: var(--input-radius);
		background: var(--input-bg);
		color: var(--input-text);
		font-size: var(--text-sm);
	}
	input {
		width: 100%;
		max-width: 360px;
	}
	input::placeholder {
		color: var(--input-placeholder);
	}
	.line {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-5);
	}
	.line :global(.checkbox) {
		font-size: var(--text-sm);
	}
	.conditions {
		display: grid;
		gap: var(--space-2);
		justify-items: start;
	}
	.chips {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: calc(var(--space-1) + 2px);
	}
	.note {
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	/* Add a field condition and Remove: words in the accent, as links read. */
	.link {
		display: inline-flex;
		align-items: center;
		gap: var(--space-1);
		min-height: max(var(--tap-min), 28px);
		padding: 0 var(--space-2);
		border: none;
		border-radius: var(--radius-md);
		background: none;
		color: var(--accent-text);
		font-size: var(--text-sm);
		cursor: pointer;
	}
	.link:hover {
		background: var(--button-ghost-hover);
	}
	@media (max-width: 720px) {
		/* On a phone each name goes above its choices. */
		.panel,
		.row {
			grid-template-columns: minmax(0, 1fr);
		}
		.row {
			row-gap: var(--space-1);
		}
		.name {
			text-align: left;
		}
	}
</style>
