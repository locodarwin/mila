<script lang="ts">
	import ArrowDown from '@lucide/svelte/icons/arrow-down';
	import ArrowUp from '@lucide/svelte/icons/arrow-up';
	import GripVertical from '@lucide/svelte/icons/grip-vertical';
	import { tick } from 'svelte';
	import { announce } from '#lib/announce.svelte.js';
	import { dropPlace, keyToPlace } from '#lib/reorder.js';
	import { settingsWorkspace } from '#lib/settingsWorkspace.svelte.js';
	import Button from '#lib/components/Button.svelte';
	import LabelChip from '#lib/components/LabelChip.svelte';
	import CustomFields from '#lib/components/settings/CustomFields.svelte';
	import HelpLink from '#lib/components/help/HelpLink.svelte';
	import { createLabel, deleteLabel, updateLabel } from '#lib/sync/data.js';
	import { engine } from '#lib/sync/engine.svelte.js';
	import { PALETTE, type PaletteColor } from '#lib/theme/palette.js';
	import { toasts } from '#lib/toasts.svelte.js';

	const ws = $derived(settingsWorkspace()?.id ?? '');
	const labels = $derived(engine.replica(ws)?.labels() ?? []);
	let name = $state('');
	let color = $state<PaletteColor>('blue');

	function add(e: SubmitEvent) {
		e.preventDefault();
		if (!name.trim()) return;
		void createLabel(ws, name, color);
		name = '';
	}

	function remove(id: string, label: string) {
		// Undo takes back this delete, not whatever was edited after it.
		const { undo } = engine.track(() => deleteLabel(ws, id));
		toasts.show(`Deleted the label ${label}`, { onundo: () => void undo() });
	}

	// The order here is the workspace's, and a label group's values follow
	// it. A label moves by its arrows, Alt and the arrows from any of its
	// controls, or dragged by its handle; its new key is worked out from the
	// labels as they stand when the move is saved.
	let list = $state<HTMLElement>();
	async function place(id: string, to: number, control?: string) {
		const label = labels.find((l) => l.id === id);
		if (!label || keyToPlace(labels, id, to) === null) return;
		announce(`Moved ${label.name} to ${to + 1} of ${labels.length}`);
		await engine.mutate(ws, 'label', id, (replica) => {
			const key = keyToPlace(replica.labels(), id, to);
			return key === null ? {} : { sort_key: key };
		});
		if (!control) return;
		// Focus stays on the control that moved it, or the other arrow once
		// that one can go no further.
		await tick();
		const row = list?.querySelector<HTMLElement>(`[data-label="${id}"]`);
		const want = row?.querySelector<HTMLButtonElement>(`[data-control="${control}"]`);
		(want && !want.disabled
			? want
			: row?.querySelector<HTMLElement>('[data-move]:not(:disabled)')
		)?.focus();
	}
	const move = (id: string, by: -1 | 1, control: string) =>
		place(id, labels.findIndex((l) => l.id === id) + by, control);

	function keys(e: KeyboardEvent, id: string) {
		if (!e.altKey || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown')) return;
		e.preventDefault();
		const control = (e.target as HTMLElement).dataset.control ?? 'name';
		void move(id, e.key === 'ArrowUp' ? -1 : 1, control);
	}

	// Dragging by the handle, and where the label would land.
	let dragging = $state<string | null>(null);
	let over = $state<{ id: string; lower: boolean } | null>(null);
	function dragOver(e: DragEvent, id: string) {
		if (!dragging) return;
		e.preventDefault();
		const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
		over = { id, lower: e.clientY > r.top + r.height / 2 };
	}
	function drop(e: DragEvent) {
		e.preventDefault();
		const to = dragging && over ? dropPlace(labels, dragging, over.id, over.lower) : null;
		if (dragging && to !== null) void place(dragging, to);
		dragging = over = null;
	}
</script>

<svelte:head><title>Labels and fields · Mila</title></svelte:head>

<section>
	<h2>Labels in {settingsWorkspace()?.name}</h2>
	<p class="hint">
		Labels belong to the whole workspace, so one label can mark tasks in any project.
	</p>
	<p class="hint">
		Name labels as a group and a value, such as Complexity: Low and Complexity: High, and views can
		sort, group, filter and show tasks by the group, its values in the order of the labels here.
		Drag a label by its handle, or use its arrows, to change the order.
		<HelpLink topic="views-and-filters" section="label-groups" label="How label groups work" />
	</p>
	{#if labels.length}
		<ul class="rows" aria-label="Labels" bind:this={list}>
			{#each labels as l, i (l.id)}
				<!-- Alt and the arrows from any of the row's controls, which are what take focus. -->
				<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
				<li
					data-label={l.id}
					class:dragged={dragging === l.id}
					class:drop-before={over?.id === l.id && !over.lower && dragging !== l.id}
					class:drop-after={over?.id === l.id && over.lower && dragging !== l.id}
					onkeydown={(e) => keys(e, l.id)}
					ondragover={(e) => dragOver(e, l.id)}
					ondrop={drop}
				>
					<span
						class="handle"
						draggable="true"
						title="Drag to change the order"
						aria-hidden="true"
						ondragstart={(e) => {
							dragging = l.id;
							e.dataTransfer?.setData('text/plain', l.name);
							if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move';
						}}
						ondragend={() => (dragging = over = null)}><GripVertical size={14} /></span
					>
					<LabelChip color={l.color as PaletteColor} name={l.name} />
					<input
						class="grow"
						data-control="name"
						aria-keyshortcuts="Alt+ArrowUp Alt+ArrowDown"
						aria-label={`Name of ${l.name}`}
						value={l.name}
						onchange={(e) => {
							const n = e.currentTarget.value.trim();
							if (n && n !== l.name) void updateLabel(ws, l.id, { name: n });
						}}
					/>
					<select
						data-control="color"
						aria-label={`Color of ${l.name}`}
						value={l.color}
						onchange={(e) => void updateLabel(ws, l.id, { color: e.currentTarget.value })}
					>
						{#each PALETTE as c (c)}<option value={c}>{c}</option>{/each}
					</select>
					<span class="moves">
						<button
							type="button"
							class="icon"
							data-move
							data-control="up"
							aria-label={`Move ${l.name} up`}
							title="Move up"
							aria-keyshortcuts="Alt+ArrowUp"
							disabled={i === 0}
							onclick={() => move(l.id, -1, 'up')}><ArrowUp size={14} /></button
						>
						<button
							type="button"
							class="icon"
							data-move
							data-control="down"
							aria-label={`Move ${l.name} down`}
							title="Move down"
							aria-keyshortcuts="Alt+ArrowDown"
							disabled={i === labels.length - 1}
							onclick={() => move(l.id, 1, 'down')}><ArrowDown size={14} /></button
						>
					</span>
					<Button
						title="Delete this label"
						size="sm"
						variant="danger"
						onclick={() => remove(l.id, l.name)}>Delete</Button
					>
				</li>
			{/each}
		</ul>
	{/if}
	<form class="inline-form" onsubmit={add}>
		<input class="grow" aria-label="New label" placeholder="New label" bind:value={name} />
		<select aria-label="Color of the new label" bind:value={color}>
			{#each PALETTE as c (c)}<option value={c}>{c}</option>{/each}
		</select>
		<Button type="submit" variant="primary">Add label</Button>
	</form>
</section>

<CustomFields />

<style>
	input,
	select {
		height: 30px;
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--input-border);
		border-radius: var(--input-radius);
		background: var(--input-bg);
		color: var(--input-text);
	}
	input::placeholder {
		color: var(--input-placeholder);
	}
	.handle {
		display: grid;
		place-items: center;
		color: var(--text-muted);
		cursor: grab;
	}
	.dragged {
		opacity: 0.5;
	}
	/* Where a dragged label would land. */
	.drop-before {
		box-shadow: inset 0 2px 0 var(--accent);
	}
	.drop-after {
		box-shadow: inset 0 -2px 0 var(--accent);
	}
	.moves {
		display: inline-flex;
		gap: var(--space-1);
	}
	.icon {
		display: grid;
		place-items: center;
		width: calc(28px * var(--ui-scale));
		height: calc(28px * var(--ui-scale));
		border: var(--border-width) solid var(--border-strong);
		border-radius: var(--radius-md);
		background: var(--surface-0);
		color: var(--text-secondary);
		cursor: pointer;
	}
	.icon:hover:not(:disabled) {
		background: var(--surface-2);
		color: var(--text-primary);
	}
	.icon:disabled {
		color: var(--text-muted);
		cursor: default;
		opacity: 0.5;
	}
</style>
