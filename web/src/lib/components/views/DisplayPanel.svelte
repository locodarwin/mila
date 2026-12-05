<script lang="ts">
	// A saved view's sort, grouping (lists and tables), columns (boards) and
	// the fields rows, cards or table columns show. Each change is a patch of the parts it touches
	// (lib/viewDisplay.ts), with what to say about it.
	import Plus from '@lucide/svelte/icons/plus';
	import X from '@lucide/svelte/icons/x';
	import { tick } from 'svelte';
	import ToggleChip from './ToggleChip.svelte';
	import type { ViewEdit } from '../../sync/data';
	import type { SortBy, SortRule, ViewDisplay } from '../../sync/entities';
	import {
		GROUP_LABELS,
		SORT_KEYS,
		acrossProjects,
		columnFields,
		columnsValid,
		defaultDir,
		dirLabel,
		groupValid,
		groupsOf,
		offeredFields,
		resolveDisplay,
		shownPatch,
		sortLabel,
		sortRuleValid,
		sortSaid,
		storedSort,
		groupSaid,
		type DisplayLookups,
		type DisplayPath,
		type FieldsKind
	} from '../../viewDisplay';
	import { findGroup, GROUP_PREFIX } from '../../labelGroups';

	type Patch = Partial<Record<DisplayPath, unknown>>;

	interface Props {
		type: FieldsKind | 'timeline';
		display: ViewDisplay;
		look: DisplayLookups;
		/**
		 * A change: the parts it sets (undefined takes one away), or how to
		 * work them out from the display as it stands when it is saved, so
		 * quick changes build on each other; and what to say once it is.
		 */
		onchange: (
			edit: ViewEdit<ViewDisplay, Patch>,
			say?: (display: ViewDisplay) => string
		) => void | Promise<void>;
		/** Escape inside the panel. */
		onclose?: () => void;
		/**
		 * The grouping a list of the app's own has when none is chosen (Upcoming's
		 * days, My Day's sections), named so; a list's Group by offers it first.
		 */
		ownGroup?: string;
	}

	let { type, display, look, onchange, onclose, ownGroup }: Props = $props();
	let panel = $state<HTMLElement>();
	const uid = $props.id();

	const resolved = $derived(resolveDisplay(display, type, look));
	const SORTABLE = ['text', 'url', 'number', 'date', 'select', 'user', 'checkbox'];
	const sortFields = $derived(look.fields.filter((f) => SORTABLE.includes(f.type)));
	const groupFields = $derived(look.fields.filter((f) => f.type === 'select' || f.type === 'user'));
	const keys = $derived(SORT_KEYS.filter((k) => !(k.by === 'project' && look.projectId)));
	// Label groups ("Complexity: Low", "Complexity: High"), named as their labels spell them now.
	const labelGroups = $derived(groupsOf(look));
	const groupValue = (name: unknown) =>
		GROUP_PREFIX + (findGroup(labelGroups, name)?.name ?? String(name));
	/** A choice's value back as a by and its field or group. */
	function parse<B extends string>(
		value: string
	): { by: B | 'field' | 'label_group'; field?: string; group?: string } {
		if (value.startsWith('field:')) return { by: 'field', field: value.slice(6) };
		if (value.startsWith(GROUP_PREFIX))
			return { by: 'label_group', group: value.slice(GROUP_PREFIX.length) };
		return { by: value as B };
	}

	// Sort: the rules as stored, each shown even when this app cannot use
	// it ("Not available"), so it can be seen and removed; such a rule may
	// be anything, null too, so only a valid one is read. A change to them
	// is worked out from the rules as they stand when it is saved.
	const rules = $derived(storedSort(display));
	const keyOf = (r: unknown) => {
		const rule = r as SortRule;
		return rule?.by === 'field'
			? `field:${rule.field}`
			: rule?.by === 'label_group'
				? groupValue(rule.group)
				: String(rule?.by);
	};
	function setSort(edit: (rules: unknown[]) => unknown[]) {
		return onchange(
			(d) => {
				const next = edit(storedSort(d));
				return { sort: next.length ? next : undefined };
			},
			(d) =>
				sortSaid(
					storedSort(d).filter((r): r is SortRule => sortRuleValid(r, look)),
					look.fields,
					look.labels
				)
		);
	}
	function setKey(i: number, key: string) {
		if (key === 'manual') return setSort((all) => all.slice(0, i));
		const { by, field, group } = parse<SortBy>(key);
		const rule: SortRule = {
			by,
			...(field ? { field } : {}),
			...(group ? { group } : {}),
			dir: defaultDir(by)
		};
		return setSort((all) => all.map((r, j) => (j === i ? rule : r)));
	}
	function setDir(i: number, dir: 'asc' | 'desc') {
		return setSort((all) => all.map((r, j) => (j === i ? { ...(r as SortRule), dir } : r)));
	}
	function addSort() {
		return setSort((all) => {
			const used = new Set(all.map(keyOf));
			const next = keys.find((k) => k.by !== 'manual' && !used.has(k.by));
			return next && all.length < 3 ? [...all, { by: next.by, dir: defaultDir(next.by) }] : all;
		});
	}
	/** Removes a rule; focus goes to the next rule's Remove, else to Add a sort. */
	async function removeSort(i: number) {
		await setSort((all) => all.filter((_, j) => j !== i));
		await tick();
		const next =
			panel?.querySelectorAll<HTMLElement>('[data-remove-sort]')[i] ??
			panel?.querySelector<HTMLElement>('[data-add-sort]');
		next?.focus();
	}
	const SAY_KEY = ['Sort by', 'Then by', 'And then by'];

	// Grouping and columns, as "by", "field:<id>" or "label_group:<name>".
	const groupKey = $derived(
		resolved.group.by === 'field'
			? `field:${resolved.group.field}`
			: resolved.group.by === 'label_group'
				? groupValue(resolved.group.group)
				: resolved.group.by
	);
	const groupLost = $derived(display.group !== undefined && !groupValid(display.group, look));
	const groupChoices = $derived([
		...(Object.keys(GROUP_LABELS) as (keyof typeof GROUP_LABELS)[])
			.filter((by) => !(by === 'project' && look.projectId))
			.map((by) => ({ value: by as string, label: GROUP_LABELS[by] })),
		...groupFields.map((f) => ({ value: `field:${f.id}`, label: f.name }))
	]);
	function setGroup(value: string) {
		const group = parse<keyof typeof GROUP_LABELS>(value);
		void onchange({ group }, () => groupSaid(group, look.fields, look.labels));
	}

	const columnsKey = $derived(
		resolved.columns.by === 'field'
			? `field:${resolved.columns.field}`
			: resolved.columns.by === 'label_group'
				? groupValue(resolved.columns.group)
				: resolved.columns.by
	);
	const columnsLost = $derived(
		display.columns !== undefined && !columnsValid(display.columns, look)
	);
	function setColumns(value: string) {
		const columns = parse<'status' | 'priority' | 'due'>(value);
		const name =
			columns.by === 'field'
				? (look.fields.find((f) => f.id === columns.field)?.name ?? 'a field')
				: columns.by === 'label_group'
					? (columns.group ?? 'a label group')
					: columns.by === 'due'
						? 'due date'
						: columns.by;
		void onchange({ columns }, () => `Columns by ${name}`);
	}

	// Shown fields: the view's show and hide, over the type's defaults,
	// worked out from them as they stand when the change is saved.
	const offered = $derived(offeredFields(look));
	function setShown(id: string, on: boolean) {
		if (type === 'timeline') return; // a timeline shows no fields
		const kind = type;
		const label = offered.find((f) => f.id === id)?.label ?? 'The field';
		void onchange(
			(d) => ({ [`fields.${kind}`]: shownPatch(d, kind, id, on, acrossProjects(look)) }),
			() => `${label} ${on ? 'shown' : 'hidden'}`
		);
	}

	// A table's own column order and widths, set by dragging its headings.
	// Read here rather than through table.ts, which loads only with a table.
	const tableOf = (d: ViewDisplay): Record<string, unknown> =>
		typeof d.table === 'object' && d.table !== null && !Array.isArray(d.table)
			? (d.table as Record<string, unknown>)
			: {};
	const laidOut = $derived.by(() => {
		const t = tableOf(display);
		return (
			(Array.isArray(t.order) && t.order.length > 0) ||
			(Array.isArray(t.widths) && t.widths.length > 0)
		);
	});
	function resetLayout() {
		void onchange(
			(d) => {
				const rest = { ...tableOf(d) };
				delete rest.order;
				delete rest.widths;
				return { table: Object.keys(rest).length ? rest : undefined };
			},
			() => 'Columns back in their first order and widths'
		);
	}
</script>

<!-- Escape from any control in it closes the panel. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
	class="panel"
	role="group"
	aria-label="Display"
	bind:this={panel}
	onkeydown={(e) => {
		if (e.key === 'Escape' && onclose) {
			e.preventDefault();
			onclose();
		}
	}}
>
	<div class="top"><span class="title">Display</span></div>

	<div class="section">
		<div class="row" role="group" aria-label="Sort">
			<span class="name">Sort</span>
			<div class="rows">
				{#each rules as rule, i (i)}
					{@const valid = sortRuleValid(rule, look)}
					{@const r = rule as SortRule}
					{@const field = valid ? look.fields.find((f) => f.id === r.field) : undefined}
					<div class="rule">
						<select
							aria-label={SAY_KEY[i]}
							value={valid ? keyOf(rule) : ''}
							onchange={(e) => void setKey(i, e.currentTarget.value)}
						>
							{#if !valid}<option value="" disabled>Not available</option>{/if}
							{#each keys as k (k.by)}<option value={k.by}>{k.label}</option>{/each}
							{#each sortFields as f (f.id)}<option value={`field:${f.id}`}>{f.name}</option>{/each}
							{#if labelGroups.length}<optgroup label="Label groups">
									{#each labelGroups as g (g.key)}<option value={GROUP_PREFIX + g.name}
											>{g.name}</option
										>{/each}
								</optgroup>{/if}
						</select>
						{#if valid}
							<select
								aria-label={`Direction of ${sortLabel(r, look.fields, look.labels)}`}
								value={r.dir}
								onchange={(e) => void setDir(i, e.currentTarget.value as 'asc' | 'desc')}
							>
								<option value="asc">{dirLabel({ ...r, dir: 'asc' }, field)}</option>
								<option value="desc">{dirLabel({ ...r, dir: 'desc' }, field)}</option>
							</select>
						{/if}
						<button
							class="icon"
							data-remove-sort
							type="button"
							aria-label={`Remove sort by ${valid ? sortLabel(r, look.fields, look.labels) : 'something not available'}`}
							title="Remove sort"
							onclick={() => removeSort(i)}><X size={14} /></button
						>
					</div>
				{:else}
					<span class="note">Manual order</span>
				{/each}
				{#if rules.length < 3}
					<button class="link" type="button" data-add-sort onclick={addSort}
						><Plus size={14} />Add a sort</button
					>
				{/if}
			</div>
		</div>
		{#if type === 'list' || type === 'table' || type === 'timeline'}
			<div class="row">
				<label class="name" for={`${uid}-group`}>Group by</label>
				<select
					id={`${uid}-group`}
					value={groupLost ? '' : ownGroup && type === 'list' && !display.group ? 'own' : groupKey}
					onchange={(e) =>
						e.currentTarget.value === 'own'
							? void onchange({ group: undefined }, () => ownGroup ?? '')
							: setGroup(e.currentTarget.value)}
				>
					{#if groupLost}<option value="" disabled>Not available</option>{/if}
					{#if ownGroup && type === 'list'}<option value="own">{ownGroup}</option>{/if}
					{#each groupChoices as g (g.value)}<option value={g.value}>{g.label}</option>{/each}
					{#if labelGroups.length}<optgroup label="Label groups">
							{#each labelGroups as g (g.key)}<option value={GROUP_PREFIX + g.name}>{g.name}</option
								>{/each}
						</optgroup>{/if}
				</select>
			</div>
		{:else if type === 'board'}
			<div class="row">
				<label class="name" for={`${uid}-columns`}>Columns</label>
				<select
					id={`${uid}-columns`}
					value={columnsLost ? '' : columnsKey}
					onchange={(e) => setColumns(e.currentTarget.value)}
				>
					{#if columnsLost}<option value="" disabled>Not available</option>{/if}
					{#if look.projectId}<option value="status">Status</option>{/if}
					<option value="priority">Priority</option>
					<option value="due">Due date</option>
					{#each columnFields(look) as f (f.id)}<option value={`field:${f.id}`}>{f.name}</option
						>{/each}
					{#if labelGroups.length}<optgroup label="Label groups">
							{#each labelGroups as g (g.key)}<option value={GROUP_PREFIX + g.name}>{g.name}</option
								>{/each}
						</optgroup>{/if}
				</select>
			</div>
		{/if}
	</div>

	{#if type !== 'timeline'}
		<div class="section">
			<div class="row" role="group" aria-label="Show">
				<span class="name">Show</span>
				<div class="chips">
					{#each offered as f (f.id)}
						{@const on = resolved.shown.includes(f.id)}
						<ToggleChip pressed={on} onclick={() => setShown(f.id, !on)}>{f.label}</ToggleChip>
					{/each}
				</div>
			</div>
		</div>
	{/if}
	{#if type === 'table'}
		<div class="section">
			<div class="row" role="group" aria-label="Columns">
				<span class="name">Columns</span>
				<div class="rows">
					{#if laidOut}
						<button class="link" type="button" onclick={resetLayout}>Reset order and widths</button>
					{:else}
						<span class="note">Drag a heading to move a column, or its edge to resize it.</span>
					{/if}
				</div>
			</div>
		</div>
	{/if}
</div>

<style>
	/* The filter's layout (FilterPanel.svelte): names right aligned in a
	   column every row shares through subgrid, sections between lines. */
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
		align-items: center;
		min-height: max(var(--tap-min), calc(28px * var(--control-scale)));
		padding-bottom: var(--space-2);
	}
	.title {
		font-size: var(--text-sm);
		font-weight: 600;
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
	/* Each name sits on the first line of its controls: their text shares a baseline. */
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
	.note {
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	.rows {
		display: grid;
		gap: var(--space-2);
		justify-items: start;
	}
	.rule {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
	}
	select {
		justify-self: start;
		max-width: 360px;
		min-height: max(var(--tap-min), calc(30px * var(--control-scale)));
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--input-border);
		border-radius: var(--input-radius);
		background: var(--input-bg);
		color: var(--input-text);
		font-size: var(--text-sm);
	}
	.icon,
	.link {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: var(--space-1);
		min-width: max(var(--tap-min), 28px);
		min-height: max(var(--tap-min), 28px);
		padding: 0 var(--space-1);
		border: none;
		border-radius: var(--radius-md);
		background: none;
		color: var(--text-secondary);
		font-size: var(--text-sm);
		cursor: pointer;
	}
	/* Add a sort and Reset order and widths: words in the accent, as links read. */
	.link {
		padding: 0 var(--space-2);
		color: var(--accent-text);
	}
	.icon:hover,
	.link:hover {
		background: var(--button-ghost-hover);
	}
	.icon:hover {
		color: var(--text-primary);
	}
	.chips {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: calc(var(--space-1) + 2px);
	}
	@media (max-width: 720px) {
		/* On a phone each name goes above its controls. */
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
