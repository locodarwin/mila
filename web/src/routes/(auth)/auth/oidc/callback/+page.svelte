<script lang="ts">
	// Where the organization's provider sends the browser back, with a code
	// and the state Mila gave it: the page finishes the sign-in by a request,
	// in the browser that began it. An admin's Try signing in ends here too,
	// and says what it found instead of signing anyone in.
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api, call, messageOf, type Schemas } from '#lib/api/client.js';
	import { safeNext } from '#lib/next.js';
	import { deviceOwner, setOwner } from '#lib/owner.js';
	import { session } from '#lib/session.svelte.js';

	const params = page.url.searchParams;
	const code = params.get('code') ?? '';
	const returned = params.get('state') ?? '';
	// The provider's own refusal (someone said no there, or its app is set up
	// wrong), in its words.
	const refused = params.get('error')
		? `Your organization's sign-in said: ${params.get('error_description') || params.get('error')}`
		: '';
	let error = $state(refused);
	let trial = $state<NonNullable<Schemas['OrgSignInFinish']['trial']> | null>(null);

	async function finish() {
		const was = session.user?.id;
		// A copy here from before the device knew whose it was is the
		// account signed in now's.
		if (was && !deviceOwner()) setOwner(was);
		const done = await call(api.POST('/auth/oidc/finish', { body: { state: returned, code } }));
		if (done.trial) {
			trial = done.trial;
			return;
		}
		const next = safeNext(done.next ?? null);
		if (!done.user) throw new Error('The sign-in did not finish.');
		if (was && was !== done.user.id) {
			// Someone else's: the app starts again from nothing, and deletes
			// their copy of everything on this device before it does.
			location.replace(next);
			return;
		}
		session.signedIn(done.user);
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- safeNext gives a checked same-site path
		await goto(next, { replaceState: true });
	}

	$effect(() => {
		// The code and state leave the address bar, and so its history.
		history.replaceState(history.state, '', page.url.pathname);
		if (error) return;
		if (!code || !returned) {
			error =
				'This page finishes signing in with your organization, and was opened without what it needs. Start again from the sign-in page.';
			return;
		}
		session
			.load()
			.then(finish)
			.catch((err) => (error = messageOf(err)));
	});
</script>

<svelte:head><title>Signing in · Mila</title></svelte:head>

<div class="stack">
	{#if trial}
		<h1>The try worked</h1>
		<p class="lead">
			Your organization signed in <strong>{trial.email}</strong>{trial.name &&
			trial.name !== trial.email
				? ` (${trial.name})`
				: ''}.
		</p>
		{#if !trial.mustUse}
			<p>
				That address isn't at the domains entered, so the button won't sign {trial.person ||
					'its owner'} in: addresses elsewhere keep the email link. Try as someone at the domains to see
				a whole sign-in.
			</p>
		{:else if trial.person}
			<p>
				That's {trial.person} on this Mila, who will sign in this way only, since the address is at one
				of the domains.
			</p>
		{:else}
			<p>
				Nobody on this Mila has that address yet, so they would be asked to get an invitation. Try
				as someone who is here to see a whole sign-in.
			</p>
		{/if}
		<p>
			Nobody was signed in. Go back to Settings, Admin, Sign-in and save. You can close this tab.
		</p>
	{:else if error}
		<h1>Signing in didn't work</h1>
		<p class="error" role="alert">{error}</p>
		<a class="link" href={resolve('/(auth)/login')}>Back to sign in</a>
	{:else}
		<h1>Signing you in…</h1>
	{/if}
</div>

<style>
	.link {
		color: var(--accent-text);
		font-weight: 550;
	}
</style>
