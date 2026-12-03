<script lang="ts">
	// Which project a task is in, or goes in: a native select, so the list is
	// the system's own on a phone and to a screen reader, drawn as a field with
	// its name above, the project's icon and color, and a chevron.
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import Inbox from '@lucide/svelte/icons/inbox';
	import { engine } from '../sync/engine.svelte';
	import ProjectIcon from './ProjectIcon.svelte';

	interface Props {
		ws: string;
		/** The project's ID, or '' for the Inbox (or nothing chosen, without one). */
		value: string;
		/** Whether the Inbox is a choice: guests have none. */
		inbox?: boolean;
		/** What shows while nothing is chosen and there is no Inbox. */
		placeholder?: string;
		label?: string;
		/** Hover text saying what choosing does. */
		title?: string;
		onchange: (value: string) => void;
		/** Lets a form put focus here. */
		select?: HTMLSelectElement;
	}

	let {
		ws,
		value,
		inbox = true,
		placeholder = 'Choose a project',
		label = 'Project',
		title,
		onchange,
		select = $bindable()
	}: Props = $props();

	const id = $props.id();
	const replica = $derived(engine.replica(ws));
	const live = $derived(replica?.projects() ?? []);
	// A task in an archived project still shows where it is.
	const projects = $derived.by(() => {
		const current = value ? replica?.project(value) : undefined;
		return current && !live.some((p) => p.id === current.id) ? [...live, current] : live;
	});
	const chosen = $derived(projects.find((p) => p.id === value));
</script>

<div class="project-select">
	<label class="name" for={id}>{label}</label>
	<span class="field" class:bare={!chosen && !inbox}>
		{#if chosen}
			<ProjectIcon icon={chosen.icon} color={chosen.color} size={14} />
		{:else if inbox}
			<span class="inbox" aria-hidden="true"><Inbox size={14} /></span>
		{/if}
		<select
			{id}
			{title}
			bind:this={select}
			{value}
			onchange={(e) => onchange(e.currentTarget.value)}
		>
			{#if inbox}
				<option value="">Inbox</option>
			{:else}
				<option value="" disabled>{placeholder}</option>
			{/if}
			{#each projects as p (p.id)}
				<option value={p.id}>{p.name}</option>
			{/each}
		</select>
		<span class="chevron" aria-hidden="true"><ChevronDown size={14} /></span>
	</span>
</div>

<style>
	.project-select {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		/* A long name shortens with an ellipsis, clear of what is beside it. */
		min-width: 0;
		max-width: 100%;
	}
	.name {
		flex: none;
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
	/* The select fills the field, under the icon and the chevron, so the
	   whole of it opens the list. */
	.field {
		position: relative;
		display: inline-grid;
		grid-template-columns: auto minmax(0, 1fr) auto;
		align-items: center;
		min-width: 0;
		border: var(--border-width) solid var(--input-border);
		border-radius: var(--input-radius);
		background: var(--input-bg);
		color: var(--input-text);
	}
	.field:hover {
		border-color: var(--border-strong);
		background: var(--surface-1);
	}
	.field:has(select:focus-visible) {
		border-color: var(--accent);
		box-shadow: var(--focus-ring);
	}
	.field > :global(.project-icon),
	.inbox {
		grid-row: 1;
		grid-column: 1;
		margin-left: calc(var(--space-2) - 1px);
		pointer-events: none;
	}
	.inbox {
		display: inline-grid;
		color: var(--text-secondary);
	}
	select {
		grid-row: 1;
		grid-column: 1 / -1;
		min-width: 0;
		height: calc(max(var(--tap-min), 28px * var(--control-scale)) - 2px);
		/* Room for the icon before and the chevron after. */
		padding: 0 calc(var(--space-2) + 17px) 0 calc(var(--space-2) + 19px);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		border: none;
		border-radius: var(--input-radius);
		background: none;
		color: inherit;
		font-size: var(--text-sm);
		cursor: pointer;
		appearance: none;
	}
	.bare select {
		padding-left: calc(var(--space-2) - 1px);
	}
	/* The field shows its own ring. */
	select:focus-visible {
		box-shadow: none;
	}
	.chevron {
		display: inline-grid;
		grid-row: 1;
		grid-column: 3;
		margin-right: calc(var(--space-2) - 1px);
		color: var(--text-secondary);
		pointer-events: none;
	}
</style>
