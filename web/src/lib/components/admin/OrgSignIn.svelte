<script lang="ts">
	// Settings, Admin, Sign-in: signing in with the organization's OpenID
	// Connect provider (Okta, Microsoft Entra ID, Google Workspace, Authentik
	// or any other). People already on this Mila with an address at the
	// organization's domains sign in with it, and only with it, matched by the
	// verified address the provider gives. Try signing in runs the whole
	// sign-in in a new tab with the settings as typed, and saving asks for a
	// try that worked, so a mistake can't lock anyone out. The client secret
	// is never sent back here, and is kept only for the issuer and client ID
	// it was saved with.
	import Copy from '@lucide/svelte/icons/copy';
	import { announce } from '../../announce.svelte';
	import { api, ApiError, call, messageOf, type Schemas } from '../../api/client';
	import { copyText } from '../../clipboard';
	import { showFailure } from '../../signInAgain';
	import { toasts } from '../../toasts.svelte';
	import { uuid } from '../../uuid';
	import Button from '../Button.svelte';

	type Provider = Schemas['OrgSignInSettings']['provider'];

	const PROVIDERS: { id: Provider; name: string; issuer: string }[] = [
		{ id: 'okta', name: 'Okta', issuer: 'https://your-org.okta.com' },
		{
			id: 'entra',
			name: 'Microsoft Entra ID',
			issuer: 'https://login.microsoftonline.com/<tenant ID>/v2.0'
		},
		{ id: 'google', name: 'Google Workspace', issuer: 'https://accounts.google.com' },
		{
			id: 'authentik',
			name: 'Authentik',
			issuer: 'https://authentik.example.com/application/o/mila/'
		},
		{ id: 'other', name: 'Another OpenID Connect provider', issuer: 'https://sign-in.example.com' }
	];
	const named = (id: Provider) => (id === 'other' ? 'your organization' : nameOf(id));
	const nameOf = (id: Provider) => PROVIDERS.find((p) => p.id === id)?.name ?? '';
	const buttonFor = (id: Provider) => `Sign in with ${named(id)}`;

	let saved = $state<Schemas['OrgSignIn'] | null>(null);
	let provider = $state<Provider>('okta');
	let button = $state(buttonFor('okta'));
	let issuer = $state('');
	let clientId = $state('');
	let secret = $state('');
	let domain = $state('');
	let busy = $state(false);
	let error = $state('');
	let status = $state('');
	/** The try's address, when the browser kept its new tab from opening. */
	let tryAt = $state('');
	let addressField = $state<HTMLInputElement>();
	const id = `org-${uuid()}`;

	/** Who gives Mila the address, in words. */
	const giver = $derived(provider === 'other' ? 'the provider' : nameOf(provider));
	const example = $derived(PROVIDERS.find((p) => p.id === provider)?.issuer ?? '');
	/** The domain's people sign in with the button's words, said back. */
	const using = $derived(button.trim() || buttonFor(provider));
	const usingName = $derived(using.replace(/^Sign in with /i, ''));
	/** The saved secret goes only with the issuer and client ID it was saved with. */
	const keepsSecret = $derived(
		!!saved?.secretSaved && issuer.trim() === saved.issuer && clientId.trim() === saved.clientId
	);

	/** Says a failure; one asking for a recent sign-in offers it too. */
	function failed(err: unknown) {
		error = messageOf(err);
		if (err instanceof ApiError && err.code === 'sign_in_again') showFailure(err);
	}

	function fill(o: Schemas['OrgSignIn']) {
		saved = o;
		if (!o.issuer) return;
		provider = o.provider;
		button = o.button;
		issuer = o.issuer;
		clientId = o.clientId;
		domain = o.domain;
		secret = '';
	}

	$effect(() => {
		void call(api.GET('/admin/sign-in/organization'))
			.then(fill)
			.catch((err) => (error = messageOf(err)));
	});

	/** A new provider brings its own button words, unless they were changed. */
	function pickProvider(next: Provider) {
		if (button.trim() === '' || button === buttonFor(provider)) button = buttonFor(next);
		if (next === 'google' && !issuer.trim()) issuer = 'https://accounts.google.com';
		provider = next;
	}

	const settings = (): Schemas['OrgSignInSettings'] => ({
		provider,
		button: button.trim(),
		issuer: issuer.trim(),
		clientId: clientId.trim(),
		clientSecret: secret,
		domain: domain.trim()
	});

	async function copyAddress() {
		if (!saved) return;
		if (await copyText(saved.callback, addressField)) {
			status = 'Copied the sign-in address';
		} else {
			addressField?.select();
			status = 'Copying did not work here. The address is selected; copy it from the field.';
		}
	}

	// The tab opens at once, while the click still counts, and is pointed at
	// the provider once the server has made the try. It must not reach back
	// into this page: it is the provider's for a while.
	async function tryIt() {
		error = '';
		status = '';
		tryAt = '';
		const tab = window.open('', '_blank');
		busy = true;
		try {
			const { url } = await call(api.POST('/admin/sign-in/organization/try', { body: settings() }));
			if (tab && !tab.closed) {
				tab.opener = null;
				tab.location.href = url;
				status = 'Trying in a new tab. Once it says it worked, come back here and save.';
			} else {
				tryAt = url;
				status = 'Your browser kept the new tab from opening. Open the try from the link below.';
			}
			announce(status);
		} catch (err) {
			tab?.close();
			failed(err);
		} finally {
			busy = false;
		}
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		status = '';
		busy = true;
		try {
			fill(await call(api.PUT('/admin/sign-in/organization', { body: settings() })));
			toasts.show(`Signing in with ${named(provider)} is on`);
		} catch (err) {
			failed(err);
			if (err instanceof ApiError && err.code === 'try_first') announce(error);
		} finally {
			busy = false;
		}
	}

	async function turnOff() {
		error = '';
		busy = true;
		try {
			await call(api.POST('/admin/sign-in/organization/off'));
			fill(await call(api.GET('/admin/sign-in/organization')));
			toasts.show('Signing in with your organization is off');
		} catch (err) {
			error = messageOf(err);
		} finally {
			busy = false;
		}
	}
</script>

<section aria-labelledby="{id}-title">
	<div class="head">
		<h2 id="{id}-title">Sign in with your organization</h2>
		<span class="kind">OpenID Connect</span>
		{#if saved?.issuer}
			<span class="pill" class:on={saved.on}>{saved.on ? 'On' : 'Off'}</span>
		{/if}
	</div>
	<p class="hint">
		Okta, Microsoft Entra ID, Google Workspace, Authentik or any OpenID Connect provider. Make an
		app there with this sign-in address, then fill in what it gives you.
	</p>

	{#if saved?.providerProblem}
		<p class="problem" role="status">{saved.providerProblem}</p>
	{/if}

	{#if saved}
		<div class="address">
			<label for="{id}-callback">Sign-in address</label>
			<input
				id="{id}-callback"
				bind:this={addressField}
				readonly
				value={saved.callback}
				onfocus={(e) => e.currentTarget.select()}
			/>
			<Button title="Copy the sign-in address" onclick={copyAddress}><Copy size={15} />Copy</Button>
		</div>

		<form class="form" onsubmit={save}>
			<div class="fields">
				<label class="field">
					<span>Provider</span>
					<select
						value={provider}
						onchange={(e) => pickProvider(e.currentTarget.value as Provider)}
					>
						{#each PROVIDERS as p (p.id)}
							<option value={p.id}>{p.name}</option>
						{/each}
					</select>
				</label>
				<label class="field">
					<span>Button says</span>
					<input bind:value={button} maxlength="60" placeholder={buttonFor(provider)} />
				</label>
				<label class="field wide">
					<span>Issuer</span>
					<input
						bind:value={issuer}
						type="url"
						inputmode="url"
						autocomplete="off"
						spellcheck="false"
						placeholder={example}
						required
					/>
				</label>
				<label class="field">
					<span>Client ID</span>
					<input bind:value={clientId} autocomplete="off" spellcheck="false" required />
				</label>
				<div class="field">
					<label for="{id}-secret-field">Client secret</label>
					<input
						id="{id}-secret-field"
						bind:value={secret}
						type="password"
						autocomplete="new-password"
						placeholder={keepsSecret ? 'Saved; leave empty to keep it' : ''}
						required={!keepsSecret}
						aria-describedby="{id}-secret-note{saved.secretProblem ? ` ${id}-secret` : ''}"
					/>
					<span class="note" id="{id}-secret-note"
						>{saved.secretSaved
							? 'Type it again if you change the issuer or client ID.'
							: 'Kept sealed, and never shown again.'}</span
					>
				</div>
			</div>
			{#if saved.secretProblem}
				<p class="problem" id="{id}-secret">{saved.secretProblem}</p>
			{/if}
			{#if provider === 'entra'}
				<p class="hint">
					Entra ID doesn't say an address is verified unless asked: in the app's Token
					configuration, add the optional claim xms_edov to the ID token, beside email.
				</p>
			{/if}
			<p class="who">
				<strong>Who can sign in:</strong> people already on this Mila with an address at the domains
				below, matched by the email address {giver} gives. Anyone else there is told to ask for an invite;
				addresses elsewhere sign in by email link.
			</p>

			<h3>Who must use it</h3>
			<label class="field">
				<span>Email addresses at</span>
				<input
					bind:value={domain}
					autocomplete="off"
					spellcheck="false"
					placeholder="example.com"
					required
					aria-describedby="{id}-domain"
				/>
			</label>
			<p class="hint" id="{id}-domain">
				At least one domain. People with an address there sign in with {usingName} only, not by email
				link or passkey, and stay signed in for at most 7 days, so turning someone off there ends their
				access within a week. Everyone else (guests, people outside the organization) keeps the email
				link. Separate more than one domain with commas.
			</p>

			{#if error}<p class="problem" role="alert">{error}</p>{/if}
			<div class="actions">
				{#if saved.on}
					<Button variant="danger" disabled={busy} onclick={turnOff}>Turn off</Button>
				{/if}
				<span class="gap"></span>
				<Button disabled={busy} onclick={tryIt}>Try signing in</Button>
				<Button type="submit" variant="primary" disabled={busy}>Save</Button>
			</div>
			<p class="hint">
				Try signing in runs the whole sign-in in a new tab without saving, so a mistake can't lock
				anyone out. Saving asks for a try that worked first{saved.on
					? ", unless only the button's words changed"
					: ''}. Each account is linked to its account at the provider by its first sign-in with it;
				a new issuer or client ID links each one afresh at its next sign-in.
			</p>
			{#if tryAt}
				<p>
					<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- the provider's own address -->
					<a href={tryAt} target="_blank" rel="noopener noreferrer">Open the try in a new tab</a>
				</p>
			{/if}
			<p class="status" role="status">{status}</p>
		</form>
	{:else if !error}
		<p class="hint">Loading…</p>
	{:else}
		<p class="problem" role="alert">{error}</p>
	{/if}
</section>

<style>
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-3);
	}
	.head h2 {
		flex: 1 1 auto;
	}
	.kind {
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	.pill {
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid currentColor;
		border-radius: var(--radius-full);
		color: var(--text-secondary);
		font-size: var(--text-xs);
		font-weight: 600;
	}
	.pill.on {
		color: var(--accent-text);
	}
	.address {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-3);
		padding: calc(var(--space-2) - 1px) calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		background: var(--surface-1);
	}
	.address label {
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	.address input {
		flex: 1 1 260px;
		min-width: 0;
		height: calc(32px * var(--control-scale));
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--input-border);
		border-radius: var(--input-radius);
		background: var(--input-bg);
		color: var(--input-text);
		font-family: var(--font-mono);
		font-size: var(--text-xs);
	}
	.form {
		display: grid;
		gap: var(--space-3);
	}
	.fields {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr));
		gap: var(--space-3) var(--space-4);
	}
	.field {
		display: grid;
		align-content: start;
		gap: var(--space-1);
	}
	.field.wide {
		grid-column: 1 / -1;
	}
	.field span,
	.field label {
		color: var(--text-secondary);
		font-size: var(--text-xs);
		font-weight: 600;
	}
	.field .note {
		font-weight: 400;
	}
	.field input,
	.field select {
		min-width: 0;
		height: max(var(--tap-min), calc(34px * var(--control-scale)));
		padding: 0 calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--input-radius);
		background: var(--input-bg);
		color: var(--input-text);
	}
	.field input::placeholder {
		color: var(--input-placeholder);
	}
	.field input:focus-visible,
	.field select:focus-visible {
		border-color: var(--accent);
	}
	h3 {
		margin: var(--space-2) 0 0;
		font-size: var(--text-md);
	}
	.who {
		font-size: var(--text-sm);
		max-width: 72ch;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
	}
	.gap {
		flex: 1;
	}
	.problem {
		color: var(--danger);
		font-size: var(--text-sm);
		overflow-wrap: anywhere;
	}
	.status {
		min-height: 1.4em;
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	a {
		color: var(--accent-text);
		font-weight: 550;
	}
</style>
