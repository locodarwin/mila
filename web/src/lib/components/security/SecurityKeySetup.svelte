<script lang="ts">
	// Adding a security key: a name, then the key touched at the browser's
	// prompt. Loaded only when chosen.
	import { messageOf, type Schemas } from '../../api/client';
	import { registerSecurityKey } from '../../api/passkeys';
	import Button from '../Button.svelte';
	import Modal from '../files/Modal.svelte';
	import TextInput from '../TextInput.svelte';
	import KeyFob from './KeyFob.svelte';

	interface Props {
		/** The browser couldn't start (a recent sign-in needed, say). */
		onfail: (err: unknown) => void;
		onadded: (added: Schemas['SecondStepAdded']) => void;
		oncancel: () => void;
	}

	let { onfail, onadded, oncancel }: Props = $props();
	let name = $state('');
	let error = $state('');
	let busy = $state(false);

	async function add() {
		if (busy) return;
		error = '';
		busy = true;
		try {
			onadded(await registerSecurityKey(name));
		} catch (err) {
			if (err instanceof Error && 'code' in err && err.code === 'sign_in_again') onfail(err);
			else error = messageOf(err);
		} finally {
			busy = false;
		}
	}
</script>

<Modal title="Add a security key" onclose={oncancel} onsubmit={add}>
	<div class="key"><KeyFob size={56} /></div>
	<p>
		A YubiKey or any key that works with WebAuthn. Insert it and choose Add, then touch it when it
		blinks. Your browser shows its own prompt too.
	</p>
	<p class="hint">
		If it asks for a PIN, that's the key's own PIN, set on the key, not your computer's. Windows
		asks whenever the key has one. Don't guess: a key locks after 8 wrong tries.
	</p>
	<TextInput
		label="Name it (optional)"
		placeholder="YubiKey on my keyring"
		maxlength={60}
		bind:value={name}
	/>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#snippet foot()}
		<Button onclick={oncancel}>Cancel</Button>
		<Button type="submit" variant="primary" disabled={busy}>Add</Button>
	{/snippet}
</Modal>

<style>
	.key {
		display: flex;
		justify-content: center;
		color: var(--accent-text);
	}
	.hint {
		color: var(--text-muted);
		font-size: 0.875rem;
	}
	.error {
		color: var(--danger) !important;
	}
</style>
