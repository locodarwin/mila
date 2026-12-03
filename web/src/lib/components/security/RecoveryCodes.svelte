<script lang="ts">
	// Recovery codes, shown once: to download, copy or print, and a box to
	// check before closing, so nobody closes it without keeping them.
	import Copy from '@lucide/svelte/icons/copy';
	import Download from '@lucide/svelte/icons/download';
	import Printer from '@lucide/svelte/icons/printer';
	import { copyText } from '../../clipboard';
	import Button from '../Button.svelte';
	import Checkbox from '../Checkbox.svelte';
	import Modal from '../files/Modal.svelte';

	interface Props {
		codes: string[];
		/** Whose they are, for the file and the printout. */
		email: string;
		ondone: () => void;
	}

	let { codes, email, ondone }: Props = $props();
	let saved = $state(false);
	let status = $state('');

	const text = $derived(
		`Mila recovery codes for ${email}\n${location.origin}\n\n` +
			codes.join('\n') +
			'\n\nEach signs you in once, in place of your second step.\n'
	);

	function download() {
		const url = URL.createObjectURL(new Blob([text], { type: 'text/plain' }));
		const a = document.createElement('a');
		a.href = url;
		a.download = 'mila-recovery-codes.txt';
		document.body.append(a);
		a.click();
		a.remove();
		setTimeout(() => URL.revokeObjectURL(url), 1000);
		status = 'Downloaded';
	}

	async function copy() {
		status = (await copyText(text))
			? 'Copied'
			: 'Copying did not work here. Download them instead.';
	}

	// Printed from a frame of their own, so the page around them stays off the paper.
	function print() {
		const frame = document.createElement('iframe');
		frame.className = 'visually-hidden';
		frame.title = 'Recovery codes to print';
		const pre = document.createElement('pre');
		pre.textContent = text;
		frame.srcdoc = `<!doctype html><title>Mila recovery codes</title><body style="font: 14px/1.6 monospace">${pre.outerHTML}</body>`;
		frame.onload = () => {
			frame.contentWindow?.print();
			setTimeout(() => frame.remove(), 1000);
		};
		document.body.append(frame);
	}
</script>

<Modal title="Save your recovery codes" onclose={ondone} onsubmit={() => saved && ondone()}>
	<p>
		If you lose your phone or key, each of these signs you in once. Keep them somewhere safe, away
		from your phone.
	</p>
	<ul class="codes" aria-label="Recovery codes">
		{#each codes as code (code)}<li><code>{code}</code></li>{/each}
	</ul>
	<div class="tools">
		<Button size="sm" onclick={download}><Download size={15} />Download</Button>
		<Button size="sm" onclick={copy}><Copy size={15} />Copy</Button>
		<Button size="sm" onclick={print}><Printer size={15} />Print</Button>
		<span class="status" role="status">{status}</span>
	</div>
	<Checkbox label="I've saved them" bind:checked={saved} />
	<p>
		Shown once. You can make new ones in Security, which ends these. Without codes, an admin can
		reset your second step so you can set it up again.
	</p>
	{#snippet foot()}
		<Button
			type="submit"
			variant="primary"
			disabled={!saved}
			title={saved ? undefined : 'Check “I’ve saved them” first'}>Done</Button
		>
	{/snippet}
</Modal>

<style>
	.codes {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: var(--space-2) var(--space-5);
		margin: 0;
		padding: calc(var(--space-3) - 1px) calc(var(--space-4) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		background: var(--surface-1);
		list-style: none;
	}
	code {
		font-family: var(--font-mono);
		font-size: var(--text-sm);
	}
	.tools {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
	}
	.status {
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
</style>
