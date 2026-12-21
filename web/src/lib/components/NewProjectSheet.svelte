<script lang="ts">
	// New project, from Browse: its name, or a template to make it from.
	// Loaded the first time it opens.
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import LayoutTemplate from '@lucide/svelte/icons/layout-template';
	import { createProject } from '../sync/data';
	import { toasts } from '../toasts.svelte';
	import Button from './Button.svelte';
	import Modal from './files/Modal.svelte';

	interface Props {
		ws: string;
		onclose: () => void;
		/** Chooses a template instead; left out for someone who can't use them. */
		ontemplate?: () => void;
	}

	let { ws, onclose, ontemplate }: Props = $props();
	let name = $state('');
	let making = false;

	async function create() {
		const n = name.trim();
		if (!n || making) return;
		making = true;
		try {
			const id = await createProject(ws, n);
			onclose();
			await goto(resolve('/(app)/projects/[id]', { id }));
		} catch (err) {
			toasts.error(err instanceof Error ? err.message : 'Could not create the project.');
		} finally {
			making = false;
		}
	}
</script>

<Modal title="New project" {onclose} onsubmit={create} top>
	<label class="field">
		<span>Project name</span>
		<!-- The dialog's first control, so it has focus as the dialog opens. -->
		<input bind:value={name} maxlength="200" autocomplete="off" />
	</label>
	{#if ontemplate}
		<div>
			<Button variant="ghost" onclick={ontemplate}
				><LayoutTemplate size={16} />From a template</Button
			>
		</div>
	{/if}
	{#snippet foot()}
		<Button onclick={onclose}>Cancel</Button>
		<Button type="submit" variant="primary" disabled={!name.trim()}>Create</Button>
	{/snippet}
</Modal>

<style>
	.field {
		display: grid;
		gap: var(--space-1);
	}
	.field span {
		color: var(--text-secondary);
		font-size: var(--text-sm);
		font-weight: 600;
	}
	.field input {
		min-height: max(var(--tap-min), 32px);
		padding: calc(var(--space-1) - 1px) calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-sm);
		background: var(--surface-0);
		color: var(--text-primary);
	}
</style>
