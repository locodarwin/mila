<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { ApiError, api, call, messageOf } from '#lib/api/client.js';
	import Button from '#lib/components/Button.svelte';
	import { session } from '#lib/session.svelte.js';

	const token = page.url.searchParams.get('token') ?? '';
	let error = $state('');
	// Set when this browser isn't signed in: the change is confirmed only by
	// the account that asked, signed in.
	let signedOut = $state(false);
	// Set, with the new address, once the account signed in here is the one
	// that asked: nothing changes until the person confirms.
	let confirming = $state('');
	let busy = $state(false);
	let email = $state('');
	const focusNow = (el: HTMLElement) => el.focus();
	const back = encodeURIComponent(page.url.pathname + page.url.search);

	function failed(err: unknown) {
		if (err instanceof ApiError && err.status === 401) signedOut = true;
		else error = messageOf(err);
	}

	// Opening the link changes nothing: whoever reads the new address, or a
	// mail scanner that opens links and runs their pages, only sees the
	// question. The token is spent by the button, signed in as the account
	// that asked.
	$effect(() => {
		session
			.load()
			.then(async () => {
				if (!session.user) {
					signedOut = true;
					return;
				}
				const peek = await call(api.POST('/auth/email/peek', { body: { token } }));
				confirming = peek.email;
			})
			.catch(failed);
	});

	async function confirm() {
		if (busy) return;
		busy = true;
		try {
			const user = await call(api.POST('/auth/email/verify', { body: { token } }));
			email = user.email;
			confirming = '';
			session.setUser(user);
		} catch (err) {
			confirming = '';
			failed(err);
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Email address · Mila</title></svelte:head>

<div class="stack">
	{#if error}
		<h1>That link did not work</h1>
		<p class="error" role="alert">{error}</p>
		<a class="link" href={resolve('/(app)/settings/profile')}>Back to Settings</a>
	{:else if signedOut}
		<h1>Sign in to confirm</h1>
		<p class="lead">
			This link changes the email address of a Mila account. Sign in to the account that asked for
			it, and this page asks you to confirm.
		</p>
		<p>If you didn't ask for it, close this page: nothing changes.</p>
		<a class="link" href="{resolve('/(auth)/login')}?next={back}">Sign in</a>
	{:else if email}
		<h1 tabindex="-1" {@attach focusNow}>Email address changed</h1>
		<p class="lead">Your Mila account's email address is now {email}.</p>
		<a class="link" href={resolve('/(app)')}>Open Mila</a>
	{:else if confirming && session.user}
		<h1>Change your email address?</h1>
		<p class="lead">
			Make <strong>{confirming}</strong> the email address of the Mila account
			<strong>{session.user.email}</strong> ({session.user.name}), signed in here.
		</p>
		<p>From then on you sign in with the new address. If you didn't ask for this, keep yours.</p>
		<div class="confirm">
			<Button variant="primary" onclick={confirm} aria-disabled={busy || undefined}
				>Make {confirming} the address of {session.user.email}</Button
			>
		</div>
		<a class="link" href={resolve('/(app)/settings/profile')}>Keep {session.user.email}</a>
	{:else}
		<h1>Checking the link…</h1>
	{/if}
</div>

<style>
	/* The button names both addresses, which may be long: it wraps. */
	.confirm :global(button) {
		height: auto;
		min-height: max(var(--tap-min), calc(32px * var(--control-scale)));
		padding-block: var(--space-1);
		white-space: normal;
		text-align: start;
		overflow-wrap: anywhere;
	}
	.link {
		color: var(--accent-text);
		font-weight: 550;
	}
</style>
