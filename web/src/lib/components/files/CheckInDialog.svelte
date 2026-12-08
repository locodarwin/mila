<script lang="ts">
	// Checking in a file one has checked out, after changing it on the
	// computer: upload the copy edited, which becomes the new version and
	// checks the file in with it, or check in without changes. Loaded when
	// Check in is chosen.
	import { announce } from '../../announce.svelte';
	import { checkedOutSince, sizeWords } from '../../files';
	import { engine } from '../../sync/engine.svelte';
	import type { StoredFile } from '../../sync/entities';
	import { checkIn, checkInWith, CheckoutError } from '../../sync/checkout';
	import { toasts } from '../../toasts.svelte';
	import Button from '../Button.svelte';
	import FileBadge from './FileBadge.svelte';
	import Modal from './Modal.svelte';

	let { ws, file, onclose }: { ws: string; file: StoredFile; onclose: () => void } = $props();
	const uid = $props.id();
	let choice = $state<'upload' | 'none'>('upload');
	let picked = $state<File | null>(null);
	let sending = $state(false);
	let progress = $state(0);
	let input = $state<HTMLInputElement>();

	const versions = $derived(engine.replica(ws)?.fileVersions(file.id) ?? []);
	const current = $derived(versions[0]?.number ?? 0);
	/** The version that was current when it was checked out, as near as the versions' times say. */
	const then = $derived.by(() => {
		const at = file.checkedOutAt;
		if (!at) return current;
		return versions.find((v) => v.at <= at)?.number ?? current;
	});
	const since = $derived(checkedOutSince(file.checkedOutAt));

	function choose(e: Event & { currentTarget: HTMLInputElement }) {
		const f = e.currentTarget.files?.[0];
		e.currentTarget.value = '';
		if (!f) return;
		picked = f;
		choice = 'upload';
		announce(`Chose ${f.name}`);
	}

	async function submit() {
		if (sending) return;
		if (choice === 'upload' && !picked) {
			input?.click();
			return;
		}
		sending = true;
		try {
			if (choice === 'upload' && picked) {
				// Its number now: once it lands, the current version is the new one.
				const next = current + 1;
				await checkInWith(ws, file, picked, (f) => (progress = f));
				toasts.show(`Checked in ${file.name} as version ${next}`);
			} else {
				await checkIn(ws, file.id);
				toasts.show(`Checked in ${file.name}`);
			}
			onclose();
		} catch (err) {
			toasts.error(err instanceof CheckoutError ? err.message : 'Checking in failed.');
		} finally {
			sending = false;
		}
	}
</script>

<Modal title={`Check in ${file.name}`} {onclose} onsubmit={() => void submit()} wide>
	<p>
		{#if since}You checked it out {since}, when version {then} was current.{:else}Version {current} is
			current.{/if}
	</p>
	<fieldset>
		<legend class="visually-hidden">How to check it in</legend>
		<label class="choice">
			<input type="radio" name="{uid}-how" value="upload" bind:group={choice} />
			<span
				><strong>Upload the copy I edited</strong>
				<span class="muted">It becomes version {current + 1}, and the file is free for others.</span
				></span
			>
		</label>
		{#if choice === 'upload'}
			<div class="picked">
				{#if picked}
					<FileBadge name={picked.name} mime={picked.type} />
					<span class="what"
						><span class="name">{picked.name}</span>
						<span class="muted">· {sizeWords(picked.size)} · from this computer</span></span
					>
					<Button size="sm" onclick={() => input?.click()}>Choose another…</Button>
				{:else}
					<span class="muted what">Choose the copy you edited on this computer.</span>
					<Button size="sm" onclick={() => input?.click()}>Choose a file…</Button>
				{/if}
				<input
					bind:this={input}
					type="file"
					class="visually-hidden"
					tabindex="-1"
					aria-label="The copy you edited"
					onchange={choose}
				/>
			</div>
		{/if}
		<label class="choice">
			<input type="radio" name="{uid}-how" value="none" bind:group={choice} />
			<span
				><strong>Check in without changes</strong>
				<span class="muted"
					>Version {current} stays current. Anything you changed on your computer stays there.</span
				></span
			>
		</label>
	</fieldset>
	{#snippet foot()}
		<Button onclick={onclose}>Cancel</Button>
		<Button type="submit" variant="primary" aria-disabled={sending}
			>{sending && choice === 'upload'
				? `Uploading… ${Math.round(progress * 100)}%`
				: sending
					? 'Checking in…'
					: 'Check in'}</Button
		>
	{/snippet}
</Modal>

<style>
	fieldset {
		display: grid;
		gap: var(--space-3);
		margin: 0;
		padding: 0;
		border: none;
	}
	.choice {
		display: flex;
		align-items: flex-start;
		gap: var(--space-2);
		font-size: var(--text-sm);
		line-height: 1.45;
		cursor: pointer;
	}
	.choice input {
		width: 18px;
		height: 18px;
		margin: 2px 0 0;
		flex: none;
	}
	.choice > span {
		display: grid;
	}
	.muted {
		color: var(--text-secondary);
	}
	.picked {
		position: relative;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
		margin-left: calc(18px + var(--space-2));
		padding: var(--space-2) var(--space-3);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		background: var(--surface-1);
		font-size: var(--text-sm);
	}
	.what {
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.name {
		font-weight: 600;
	}
</style>
