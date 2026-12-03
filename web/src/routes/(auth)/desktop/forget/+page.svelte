<script lang="ts">
	// Clearing what the desktop app's window keeps for this server: its copy of the
	// workspaces, the files kept offline, edits not sent yet and the rest of Mila's
	// storage. The app sends its window here when the person signs out of a place, or
	// removes it, on its Places screen, since only this server's own pages can reach
	// that storage. Offline, the service worker serves this page from the app it keeps.
	// It does nothing unless the app says it sent the window here for this server, so a
	// link to it signs nobody out and says nothing about who is signed in.
	import Button from '#lib/components/Button.svelte';
	import { desktopForgot, takeDesktopForget } from '#lib/desktop.js';

	let step = $state<'waiting' | 'nothing' | 'unsent' | 'clearing' | 'done'>('waiting');
	let warning = $state('');

	async function start() {
		const asked = await takeDesktopForget().catch(() => null);
		if (!asked) {
			step = 'nothing';
			return;
		}
		const { leftUnsent, notSentYet } = await import('#lib/signout.js');
		const n = asked.ask ? (await leftUnsent()).length : 0;
		if (n) {
			warning = notSentYet(n);
			step = 'unsent';
			return;
		}
		await clear();
	}

	async function clear() {
		step = 'clearing';
		let outcome: 'done' | 'failed' = 'done';
		let ended = false;
		try {
			const res = await fetch('/api/v1/auth/sign-out', { method: 'POST' }).catch(() => null);
			ended = res?.ok ?? false;
			const { forgetDevice } = await import('#lib/signout.js');
			await forgetDevice();
		} catch {
			outcome = 'failed';
		}
		step = 'done';
		await desktopForgot(outcome, ended);
	}

	$effect(() => {
		void start();
	});
</script>

<svelte:head><title>Signing out · Mila</title></svelte:head>

{#if step === 'nothing'}
	<h1>Nothing to do here</h1>
	<p>This page is for the Mila app on a computer, as it signs out of a server.</p>
{:else if step === 'unsent'}
	<h1>Changes not sent yet</h1>
	<p>{warning}</p>
	<div class="actions">
		<Button variant="danger" onclick={clear}>Sign out anyway</Button>
		<Button variant="ghost" onclick={() => desktopForgot('canceled', false)}>Cancel</Button>
	</div>
{:else if step === 'done'}
	<h1>Signed out</h1>
	<p>This computer's copy is cleared.</p>
{:else if step === 'clearing'}
	<h1>Signing out…</h1>
{:else}
	<h1>One moment…</h1>
{/if}

<style>
	h1 {
		font-size: var(--text-xl);
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
	}
</style>
