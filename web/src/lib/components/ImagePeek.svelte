<script lang="ts">
	// A picture over the page (imagePeek.ts mounts it): its name, Download and
	// Close above it, the picture fitted to the window. Escape, Close or a
	// click outside the picture goes back to where it was opened, and focus
	// with it.
	import Download from '@lucide/svelte/icons/download';
	import X from '@lucide/svelte/icons/x';
	import { download, storedFile } from '../storedFile';
	import Announcer from './Announcer.svelte';
	import Button from './Button.svelte';

	interface Props {
		/** Where the picture is served. */
		src: string;
		/** Its file name, for the title and a download. */
		name: string;
		onclose: () => void;
	}

	let { src, name, onclose }: Props = $props();
	const uid = $props.id();
	let dialog = $state<HTMLDialogElement>();

	$effect(() => {
		if (!dialog || dialog.open) return;
		const opener = document.activeElement;
		dialog.showModal();
		return () => {
			queueMicrotask(() => {
				const now = document.activeElement;
				if ((!now || now === document.body) && opener instanceof HTMLElement && opener.isConnected)
					opener.focus();
			});
		};
	});

	let broken = $state(false);

	function save() {
		const file = storedFile(src);
		if (file) download(file, name);
	}
</script>

<dialog
	bind:this={dialog}
	class="peek"
	aria-labelledby="{uid}-title"
	{onclose}
	onclick={(e) => {
		if (e.target === dialog) onclose();
	}}
>
	<div class="bar">
		<h2 id="{uid}-title">{name}</h2>
		<Button size="sm" variant="ghost" onclick={save} title={`Download ${name}`}>
			<Download size={14} />Download
		</Button>
		<Button
			size="sm"
			variant="ghost"
			onclick={onclose}
			title="Close the picture"
			aria-label="Close"
		>
			<X size={14} />
		</Button>
	</div>
	{#if broken}
		<p>This picture can't be shown. Download it to open it on your computer.</p>
	{:else}
		<img {src} alt={name} onerror={() => (broken = true)} />
	{/if}
	<Announcer inDialog />
</dialog>

<style>
	.peek {
		max-width: calc(100vw - 32px);
		max-height: calc(100vh - 32px);
		padding: var(--space-3);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--dialog-bg);
		color: var(--text-primary);
		box-shadow: var(--shadow-lg);
	}
	.peek[open] {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
	}
	.peek::backdrop {
		/* With the value as written, for browsers whose ::backdrop does not inherit custom properties. */
		background: var(--scrim, oklch(0 0 0 / 0.25));
	}
	.bar {
		display: flex;
		align-items: center;
		gap: var(--space-2);
	}
	h2 {
		flex: 1;
		min-width: 0;
		margin: 0;
		overflow: hidden;
		font-size: var(--text-md);
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	p {
		margin: 0;
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	img {
		display: block;
		min-width: 0;
		max-width: calc(100vw - 32px - 2 * var(--space-3));
		max-height: calc(100vh - 96px - 2 * var(--space-3));
		margin: 0 auto;
		object-fit: contain;
	}
</style>
