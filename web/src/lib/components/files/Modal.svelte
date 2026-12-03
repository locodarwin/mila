<script lang="ts">
	// A dialog of Files': a title, what it asks, and its buttons, open
	// while mounted. Escape or Cancel closes it.
	import type { Snippet } from 'svelte';
	import Announcer from '../Announcer.svelte';

	interface Props {
		title: string;
		onclose: () => void;
		/** Submitting the form: the dialog's main button is its submit. */
		onsubmit?: () => void;
		wide?: boolean;
		children: Snippet;
		foot: Snippet;
	}

	let { title, onclose, onsubmit, wide = false, children, foot }: Props = $props();
	const uid = $props.id();
	let dialog = $state<HTMLDialogElement>();

	$effect(() => {
		if (dialog && !dialog.open) dialog.showModal();
	});

	function submit(e: SubmitEvent) {
		e.preventDefault();
		onsubmit?.();
	}
</script>

<dialog bind:this={dialog} class="modal" class:wide aria-labelledby="{uid}-title" {onclose}>
	<form onsubmit={submit}>
		<h2 id="{uid}-title">{title}</h2>
		{@render children()}
		<div class="foot">{@render foot()}</div>
	</form>
	<Announcer inDialog />
</dialog>

<style>
	.modal {
		width: min(460px, calc(100vw - 32px));
		max-height: 85vh;
		padding: calc(var(--space-5) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--dialog-bg);
		color: var(--text-primary);
		box-shadow: var(--shadow-lg);
	}
	.wide {
		width: min(560px, calc(100vw - 32px));
	}
	.modal::backdrop {
		/* With the value as written, for browsers whose ::backdrop does not inherit custom properties. */
		background: var(--scrim, oklch(0 0 0 / 0.25));
	}
	form {
		display: grid;
		gap: var(--space-3);
	}
	h2 {
		margin: 0;
		font-size: var(--text-lg);
	}
	form :global(p) {
		margin: 0;
		color: var(--text-secondary);
		font-size: var(--text-sm);
		line-height: 1.5;
	}
	.foot {
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: var(--space-2);
	}
</style>
