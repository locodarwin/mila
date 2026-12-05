<script lang="ts">
	// A bot's name and picture, changed by its owner.
	import { api, call, type Schemas } from '../../api/client';
	import { showFailure } from '../../signInAgain';
	import { toasts } from '../../toasts.svelte';
	import Button from '../Button.svelte';
	import ProfilePicture from '../ProfilePicture.svelte';
	import Modal from '../files/Modal.svelte';

	interface Props {
		bot: Schemas['Bot'];
		onchange: (bot: Schemas['Bot']) => void;
		onclose: () => void;
	}

	let { bot, onchange, onclose }: Props = $props();
	// svelte-ignore state_referenced_locally
	let name = $state(bot.name);
	let busy = $state(false);
	const path = $derived({ params: { path: { botId: bot.id } } });

	async function rename() {
		if (!name.trim() || name.trim() === bot.name) {
			onclose();
			return;
		}
		busy = true;
		try {
			const b = await call(api.PATCH('/bots/{botId}', { ...path, body: { name } }));
			onchange(b);
			toasts.show(`Renamed it ${b.name}`);
			onclose();
		} catch (err) {
			showFailure(err);
		} finally {
			busy = false;
		}
	}

	async function upload(png: Blob) {
		const body = new FormData();
		body.append('file', png, 'picture.png');
		const res = await fetch(`/api/v1/bots/${encodeURIComponent(bot.id)}/avatar`, {
			method: 'PUT',
			body
		});
		if (!res.ok)
			throw new Error(
				(await res.json().catch(() => ({}))).message ?? 'The picture could not be saved.'
			);
		onchange(await res.json());
		toasts.show('Picture saved');
	}

	async function remove() {
		onchange(await call(api.DELETE('/bots/{botId}/avatar', path)));
		toasts.show('Picture removed');
	}
</script>

<Modal title={`Rename or change ${bot.name}'s picture`} {onclose} onsubmit={rename}>
	<label class="field">
		<span>Name</span>
		<input bind:value={name} maxlength="100" required />
	</label>
	<ProfilePicture save={upload} {remove} picture={bot.avatar} name={bot.name} whose="its" />
	{#snippet foot()}
		<Button onclick={onclose}>Close</Button>
		<Button type="submit" variant="primary" disabled={busy || !name.trim()}>Save name</Button>
	{/snippet}
</Modal>

<style>
	.field {
		display: grid;
		gap: var(--space-1);
	}
	.field span {
		font-size: var(--text-sm);
		font-weight: 600;
		color: var(--text-secondary);
	}
	.field input {
		min-height: max(var(--tap-min), 32px);
		padding: calc(var(--space-1) - 1px) calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-sm);
		background: var(--surface-0);
	}
</style>
