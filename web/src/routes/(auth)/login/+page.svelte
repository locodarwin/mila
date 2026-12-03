<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Building from '@lucide/svelte/icons/building';
	import KeyRound from '@lucide/svelte/icons/key-round';
	import Smartphone from '@lucide/svelte/icons/smartphone';
	import { api, call, messageOf } from '#lib/api/client.js';
	import { browserSupportsWebAuthn, signInWithPasskey } from '#lib/api/passkeys.js';
	import Button from '#lib/components/Button.svelte';
	import TextInput from '#lib/components/TextInput.svelte';
	import { rememberNext, safeNext } from '#lib/next.js';
	import { askedForLink, outlived } from '#lib/owner.js';
	import { session } from '#lib/session.svelte.js';

	const next = safeNext(page.url.searchParams.get('next'));
	// Sent here to sign in again (src/lib/signInAgain.ts): a signed-in
	// visitor stays to do it, rather than going straight on.
	const again = page.url.searchParams.get('again') === '1';
	let email = $state('');
	let sentTo = $state('');
	// Signing in with the address and a code from an authenticator app,
	// in place of the email link: no email is sent.
	let withApp = $state(false);
	let code = $state('');
	let error = $state('');
	let busy = $state(false);
	let canPasskey = $state(false);
	// The organization's button, when an admin set one up: its words.
	let organization = $state('');
	// The form is replaced once the link is sent; focus moves to what
	// replaced it, which a screen reader then reads.
	const focusNow = (el: HTMLElement) => el.focus();
	// A copy left here by a session that ended while the app was closed (a
	// bookmark to this page never passes the app's own check) goes before
	// anyone signs in, or anything is kept for the sign-in.
	let forgotten: Promise<unknown> = Promise.resolve();

	$effect(() => {
		const loaded = session.load();
		forgotten = loaded
			.then(async () => {
				if (!outlived(session.noSession)) return;
				const { forgetEnded } = await import('#lib/signout.js');
				await forgetEnded();
			})
			.catch(() => {});
		loaded.then(() => {
			canPasskey = session.passkeys && browserSupportsWebAuthn();
			organization = session.organization;
			if (session.user && again) email ||= session.user.email;
			// eslint-disable-next-line svelte/no-navigation-without-resolve -- next is a checked same-site path
			else if (session.user) goto(next, { replaceState: true });
		});
	});

	async function withPasskey() {
		error = '';
		busy = true;
		try {
			await forgotten;
			session.signedIn(await signInWithPasskey());
			// eslint-disable-next-line svelte/no-navigation-without-resolve -- next is a checked same-site path
			await goto(next, { replaceState: true });
		} catch (err) {
			error = messageOf(err);
		} finally {
			busy = false;
		}
	}

	// Off to the organization's provider, which sends the browser back to
	// /auth/oidc/callback; the server keeps where to go after.
	async function withOrganization() {
		error = '';
		busy = true;
		try {
			await forgotten;
			const { url } = await call(api.POST('/auth/oidc/begin', { body: { next } }));
			location.assign(url);
		} catch (err) {
			error = messageOf(err);
			busy = false;
		}
	}

	/** To the code form (from the link's form or after a link was sent), or back. */
	function useApp(on: boolean) {
		withApp = on;
		sentTo = '';
		code = '';
		error = '';
	}

	async function signInWithCode(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		error = '';
		busy = true;
		try {
			await forgotten;
			const user = await call(api.POST('/auth/app-code', { body: { email, code } }));
			if (session.user && session.user.id !== user.id) {
				// Someone else was signed in on this browser: start the app again.
				location.replace(next);
				return;
			}
			session.signedIn(user);
			// eslint-disable-next-line svelte/no-navigation-without-resolve -- next is a checked same-site path
			await goto(next, { replaceState: true });
		} catch (err) {
			error = messageOf(err);
		} finally {
			busy = false;
		}
	}

	async function sendLink(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		busy = true;
		try {
			await forgotten;
			// First: the link can arrive, and be opened, before the answer.
			if (next !== '/') rememberNext(next);
			askedForLink();
			await call(api.POST('/auth/magic-link', { body: { email } }));
			sentTo = email;
		} catch (err) {
			error = messageOf(err);
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Sign in · Mila</title></svelte:head>

{#if sentTo}
	<div class="stack">
		<h1 tabindex="-1" {@attach focusNow}>Check your email</h1>
		<p class="lead">
			If <strong>{sentTo}</strong> has an account, a sign-in link is on its way. It works once and expires
			in 15 minutes.
		</p>
		{#if !again}
			<p class="other">
				Have an authenticator app? <button type="button" class="link" onclick={() => useApp(true)}
					>Use its code instead</button
				>
			</p>
		{/if}
		<Button variant="ghost" onclick={() => (sentTo = '')}>Use a different address</Button>
	</div>
{:else}
	{#if again}
		<h1>Sign in again</h1>
		<p class="lead">For your account's safety, sign in once more to go on.</p>
	{:else}
		<h1>Sign in</h1>
	{/if}
	{#if organization}
		<!-- The organization's button first, then the email link and a passkey. -->
		<Button variant="primary" onclick={withOrganization} disabled={busy}>
			<Building size={16} />{organization}
		</Button>
		<div class="divider">or</div>
	{:else if canPasskey}
		<Button variant="primary" onclick={withPasskey} disabled={busy}>
			<KeyRound size={16} />Sign in with a passkey
		</Button>
		<div class="divider">or</div>
	{/if}
	{#if withApp}
		<form onsubmit={signInWithCode}>
			<TextInput label="Email" type="email" autocomplete="email" required bind:value={email} />
			<TextInput
				label="Code from your authenticator app"
				class="digits"
				inputmode="numeric"
				autocomplete="one-time-code"
				maxlength={7}
				required
				bind:value={code}
				{@attach focusNow}
			/>
			<Button type="submit" variant="primary" disabled={busy}>Continue</Button>
		</form>
		<button type="button" class="link" disabled={busy} onclick={() => useApp(false)}
			>Email me a sign-in link instead</button
		>
	{:else}
		<form onsubmit={sendLink}>
			<TextInput label="Email" type="email" autocomplete="email" required bind:value={email} />
			<Button
				type="submit"
				variant={canPasskey || organization ? 'secondary' : 'primary'}
				disabled={busy}
			>
				Email me a sign-in link
			</Button>
			<!-- Signing in again is for what an app's code alone can't do. -->
			{#if !again}
				<Button disabled={busy} onclick={() => useApp(true)}>
					<Smartphone size={16} />Use my authenticator app
				</Button>
			{/if}
		</form>
	{/if}
	{#if organization && canPasskey}
		<Button onclick={withPasskey} disabled={busy}>
			<KeyRound size={16} />Sign in with a passkey
		</Button>
	{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
{/if}

<style>
	.link {
		justify-self: start;
		min-height: var(--tap-min);
		padding: 0;
		border: 0;
		background: none;
		color: var(--accent-text);
		font: inherit;
		font-size: var(--text-sm);
		font-weight: 550;
		text-align: left;
		cursor: pointer;
	}
	.other {
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	.other .link {
		min-height: 0;
	}
	form :global(input.digits) {
		font-family: var(--font-mono);
		font-size: var(--text-xl);
		letter-spacing: 0.25em;
		text-align: center;
	}
</style>
