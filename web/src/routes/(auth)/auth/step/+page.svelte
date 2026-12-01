<script lang="ts">
	// The second step after an email link: a code from an authenticator app,
	// a passkey, or a recovery code. The link's page comes here when the
	// server asks for one; the wait lasts 10 minutes and belongs to this
	// browser alone (a cookie only the second step's requests carry).
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import KeyRound from '@lucide/svelte/icons/key-round';
	import { ApiError, api, call, messageOf, type Schemas, type User } from '#lib/api/client.js';
	import { browserSupportsWebAuthn, secondStepWithKey } from '#lib/api/passkeys.js';
	import Button from '#lib/components/Button.svelte';
	import TextInput from '#lib/components/TextInput.svelte';
	import KeyFob from '#lib/components/security/KeyFob.svelte';
	import { takeNext } from '#lib/next.js';
	import { session } from '#lib/session.svelte.js';

	type Method = Schemas['SecondStepMethod'];

	let need = $state<Schemas['SecondStepNeeded'] | null>(null);
	let method = $state<Method>('app');
	let code = $state('');
	let error = $state('');
	// The wait is over (too long, too many tries): only a new link helps.
	let ended = $state('');
	let busy = $state(false);
	// Who this browser was signed in as, if anyone: signing in as someone
	// else starts the app again from nothing, as the link's page does.
	let was: string | undefined;
	const focusNow = (el: HTMLElement) => el.focus();

	const others = $derived((need?.methods ?? []).filter((m) => m !== method));
	const usable = (m: Method) => (m === 'passkey' || m === 'key' ? browserSupportsWebAuthn() : true);

	$effect(() => {
		session
			.load()
			.then(async () => {
				was = session.user?.id;
				need = await call(api.GET('/auth/second-step'));
				method = need.methods.find(usable) ?? need.methods[0] ?? 'app';
			})
			.catch(failed);
	});

	function failed(err: unknown) {
		if (err instanceof ApiError && (err.status === 401 || err.code === 'unauthenticated')) {
			ended = err.message;
			return;
		}
		error = messageOf(err);
	}

	async function signedIn(user: User) {
		if (was && was !== user.id) {
			location.replace(takeNext());
			return;
		}
		session.signedIn(user);
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- takeNext gives a checked same-site path
		await goto(takeNext(), { replaceState: true });
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		error = '';
		busy = true;
		try {
			const path = method === 'recovery' ? '/auth/second-step/recovery' : '/auth/second-step/code';
			await signedIn(await call(api.POST(path, { body: { code } })));
		} catch (err) {
			failed(err);
		} finally {
			busy = false;
		}
	}

	async function withKey(kind: 'key' | 'passkey') {
		if (busy) return;
		error = '';
		busy = true;
		try {
			await signedIn(await secondStepWithKey(kind));
		} catch (err) {
			failed(err);
		} finally {
			busy = false;
		}
	}

	function choose(m: Method) {
		method = m;
		code = '';
		error = '';
		// Chosen with a click, so the browser may ask for the key at once.
		if (m === 'passkey' || m === 'key') void withKey(m);
	}

	const CHOICES: Record<Method, string> = {
		app: 'Use a code from your authenticator app',
		key: 'Use a security key instead',
		passkey: 'Use a passkey instead',
		recovery: 'Use a recovery code'
	};
</script>

<svelte:head><title>One more step · Mila</title></svelte:head>

<div class="stack">
	{#if ended}
		<h1 tabindex="-1" {@attach focusNow}>Sign in again</h1>
		<p class="error" role="alert">{ended}</p>
		<a class="link" href={resolve('/(auth)/login')}>Back to sign in</a>
	{:else if need}
		<h1>One more step</h1>
		<p class="lead">Signing in as <strong>{need.email}</strong>.</p>
		{#if method === 'key'}
			<h2 class="sub-title">Touch your security key</h2>
			<div class="fob"><KeyFob size={92} /></div>
			<p>Insert your key and touch it when it blinks. Your browser shows its own prompt too.</p>
			<Button variant="primary" onclick={() => withKey('key')} disabled={busy}
				>Use my security key</Button
			>
		{:else if method === 'passkey'}
			<p>
				Use one of your passkeys. Your browser asks for it: your fingerprint, face or screen lock,
				or a security key you touch.
			</p>
			<Button variant="primary" onclick={() => withKey('passkey')} disabled={busy}>
				<KeyRound size={16} />Use a passkey
			</Button>
		{:else}
			<form onsubmit={submit}>
				{#if method === 'recovery'}
					<p>Enter one of your recovery codes. Each works once.</p>
					<TextInput
						label="Recovery code"
						class="code"
						autocomplete="off"
						spellcheck="false"
						autocapitalize="none"
						required
						bind:value={code}
					/>
				{:else}
					<p>Enter the 6-digit code from your authenticator app.</p>
					<TextInput
						label="Code"
						class="code digits"
						inputmode="numeric"
						autocomplete="one-time-code"
						maxlength={7}
						required
						bind:value={code}
					/>
					<p class="hint">
						On the same phone, the keyboard offers the code from the app or from your password
						manager.
					</p>
				{/if}
				<Button type="submit" variant="primary" disabled={busy}>Continue</Button>
			</form>
		{/if}
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		{#if others.length}
			<ul class="others">
				{#each others as m (m)}
					<li>
						<button type="button" class="link" disabled={busy} onclick={() => choose(m)}
							>{m === 'app' ? 'Use a code instead' : CHOICES[m]}</button
						>
					</li>
				{/each}
			</ul>
		{/if}
	{:else if error}
		<h1>Sign in</h1>
		<p class="error" role="alert">{error}</p>
		<a class="link" href={resolve('/(auth)/login')}>Back to sign in</a>
	{:else}
		<h1>One more step</h1>
	{/if}
</div>

<style>
	.link {
		padding: 0;
		border: 0;
		background: none;
		color: var(--accent-text);
		font: inherit;
		font-weight: 550;
		text-align: left;
		cursor: pointer;
	}
	.others {
		display: grid;
		gap: var(--space-1);
		margin: 0;
		padding: 0;
		list-style: none;
		font-size: var(--text-sm);
	}
	.others .link {
		min-height: var(--tap-min);
	}
	.sub-title {
		font-size: var(--text-lg);
	}
	.fob {
		display: flex;
		justify-content: center;
		padding: var(--space-3) 0;
		color: var(--accent-text);
	}
	.hint {
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
	.stack :global(input.code) {
		font-family: var(--font-mono);
		text-align: center;
	}
	.stack :global(input.digits) {
		font-size: var(--text-xl);
		letter-spacing: 0.25em;
	}
</style>
