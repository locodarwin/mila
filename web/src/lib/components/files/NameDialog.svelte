<script lang="ts">
	// A name for a new folder, or a new name for a folder or file.
	import { nameProblem, splitName } from '../../files';
	import Button from '../Button.svelte';
	import Modal from './Modal.svelte';

	interface Props {
		title: string;
		label: string;
		value: string;
		action: string;
		onclose: () => void;
		onsave: (name: string) => void;
	}

	let { title, label, value, action, onclose, onsave }: Props = $props();
	const uid = $props.id();
	let name = $derived(value);
	let input = $state<HTMLInputElement>();
	$effect(() => {
		if (!input) return;
		input.focus();
		// A file's name is picked up to its extension, so typing keeps it.
		const [stem] = splitName(value);
		input.setSelectionRange(0, stem.length);
	});
	const problem = $derived(nameProblem(name));
	let tried = $state(false);

	function save() {
		tried = true;
		if (problem) return;
		onsave(name.trim());
	}
</script>

<Modal {title} {onclose} onsubmit={save} top>
	<label class="field">
		<span>{label}</span>
		<input
			bind:this={input}
			bind:value={name}
			maxlength="255"
			aria-invalid={tried && !!problem}
			aria-describedby={tried && problem ? `${uid}-problem` : undefined}
		/>
	</label>
	{#if tried && problem}<p id="{uid}-problem" class="problem">{problem}</p>{/if}
	{#snippet foot()}
		<Button onclick={onclose}>Cancel</Button>
		<Button type="submit" variant="primary">{action}</Button>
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
	.problem {
		color: var(--danger) !important;
	}
</style>
