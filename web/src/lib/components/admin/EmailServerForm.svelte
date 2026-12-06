<script lang="ts">
	// Settings, Admin, Email: a profile's form, to add one or change it. The
	// password is never shown: a profile that has one says so, and leaving
	// the field empty keeps it, but only for the host and user name it was
	// saved with (the server holds to that too). A user name that is the
	// password (one token as both) is kept as the password, so it is never
	// shown either: its field stays empty, saying so, until one is typed.
	import { untrack } from 'svelte';
	import { ApiError, api, call, messageOf, type Schemas } from '../../api/client';
	import { showFailure } from '../../signInAgain';
	import { toasts } from '../../toasts.svelte';
	import { uuid } from '../../uuid';
	import Button from '../Button.svelte';

	type Kind = Schemas['EmailServerKind'];
	type Settings = Schemas['EmailServerSettings'];

	interface Props {
		kind: Kind;
		/** The profile to change; none adds one. */
		profile?: Schemas['EmailServer'];
		/** Whether profiles may write or read files (tests). */
		files: boolean;
		/** The server's settings name an app in Microsoft Entra. */
		microsoftApp: boolean;
		onsaved: (p: Schemas['EmailServer']) => void;
		oncancel: () => void;
	}

	let { kind, profile, files, microsoftApp, onsaved, oncancel }: Props = $props();

	const id = `server-${uuid()}`;
	const sending = $derived(kind === 'sending');
	// The form starts from the profile, and is the form's from then on.
	const start: Settings = untrack(
		() => profile?.settings ?? { transport: kind === 'sending' ? 'smtp' : 'imap' }
	);
	const firstName = untrack(() => profile?.name ?? '');
	const sendingFirst = untrack(() => kind === 'sending');
	let name = $state(firstName);
	let transport = $state(start.transport);
	let host = $state(start.host ?? '');
	let port = $state(start.port ? String(start.port) : '');
	let security = $state(start.security ?? (sendingFirst ? 'starttls' : 'tls'));
	let username = $state(start.username ?? '');
	const sameAsPassword = untrack(() => !!start.usernameSecret);
	let password = $state('');
	let from = $state(start.from ?? '');
	let auth = $state(start.auth ?? 'password');
	let mailbox = $state(start.mailbox ?? '');
	let address = $state(start.address ?? '');
	let poll = $state(String(start.poll ?? 60));
	let after = $state(start.after ?? 'keep');
	let clientId = $state(start.clientId ?? '');
	let tenant = $state(start.tenant ?? '');
	let busy = $state(false);
	let error = $state('');

	const folder = $derived(transport === 'files');
	const microsoft = $derived(!sending && auth === 'microsoft');
	/** The password kept goes only with the host and user name it was saved with. */
	const keeps = $derived(
		!!profile?.passwordSet &&
			host.trim().toLowerCase() === (start.host ?? '') &&
			username.trim() === (start.username ?? '')
	);
	const defaultPort = $derived(
		sending
			? { starttls: 587, tls: 465, none: 25 }[security]
			: { tls: 993, starttls: 143, none: 143 }[security]
	);

	function settings(): Settings {
		const s: Settings = { transport };
		if (sending) s.from = from.trim();
		else {
			s.address = address.trim();
			s.poll = Number(poll) || 60;
			s.after = after;
		}
		if (folder) return s;
		s.host = host.trim();
		s.port = Number(port) || 0;
		s.security = security;
		s.username = username.trim();
		if (sending && sameAsPassword && !s.username) s.usernameSecret = true;
		if (!sending) {
			s.auth = auth;
			s.mailbox = mailbox.trim();
			if (microsoft) {
				s.clientId = clientId.trim();
				s.tenant = tenant.trim();
			}
		}
		return s;
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		error = '';
		busy = true;
		const body = {
			kind,
			name: name.trim(),
			settings: settings(),
			...(password && !folder && !microsoft ? { password } : {})
		};
		try {
			const saved = profile
				? await call(
						api.PATCH('/admin/email-servers/{serverId}', {
							params: { path: { serverId: profile.id } },
							body
						})
					)
				: await call(api.POST('/admin/email-servers', { body }));
			toasts.show(profile ? `Saved ${saved.name}` : `Added ${saved.name}`);
			onsaved(saved);
		} catch (err) {
			// A change wants a recent sign-in, which the toast offers.
			if (err instanceof ApiError && err.code === 'sign_in_again') showFailure(err);
			error = messageOf(err);
		} finally {
			busy = false;
		}
	}
</script>

<form class="form" onsubmit={save} aria-labelledby="{id}-title">
	<h3 id="{id}-title">
		{profile
			? `Change ${profile.name}`
			: sending
				? 'A new sending profile'
				: 'A new receiving profile'}
	</h3>
	<div class="fields">
		<label class="field">
			<span>Profile name</span>
			<input bind:value={name} maxlength="100" required placeholder="Office relay" />
		</label>
		{#if files}
			<label class="field">
				<span>{sending ? 'Send through' : 'Read from'}</span>
				<select bind:value={transport}>
					<option value={sending ? 'smtp' : 'imap'}
						>{sending ? 'An SMTP server' : 'An IMAP mailbox'}</option
					>
					<option value="files">The server's own folder (for tests)</option>
				</select>
			</label>
		{/if}
		{#if !folder}
			<label class="field">
				<span>Host</span>
				<input
					bind:value={host}
					required
					autocomplete="off"
					spellcheck="false"
					placeholder={sending ? 'smtp.example.com' : 'imap.example.com'}
				/>
			</label>
			<label class="field">
				<span>Security</span>
				<select bind:value={security}>
					{#if sending}
						<option value="starttls">STARTTLS</option>
						<option value="tls">TLS</option>
					{:else}
						<option value="tls">TLS</option>
						<option value="starttls">STARTTLS</option>
					{/if}
					<option value="none">None</option>
				</select>
			</label>
			<label class="field">
				<span>Port</span>
				<input
					bind:value={port}
					type="number"
					min="1"
					max="65535"
					inputmode="numeric"
					placeholder={String(defaultPort)}
				/>
			</label>
			{#if !sending}
				<label class="field">
					<span>Sign in with</span>
					<select bind:value={auth}>
						<option value="password">A password</option>
						<option value="microsoft">Microsoft (Outlook.com, Microsoft 365)</option>
					</select>
				</label>
			{/if}
			<label class="field">
				<span>{microsoft ? "The mailbox's address" : 'User name'}</span>
				<input
					bind:value={username}
					autocomplete="off"
					spellcheck="false"
					required={!sending}
					placeholder={microsoft
						? 'tasks@example.com'
						: sending && sameAsPassword
							? 'Same as the password'
							: sending
								? 'Empty for no sign-in'
								: ''}
				/>
			</label>
			{#if !microsoft}
				<div class="field">
					<label for="{id}-password">Password</label>
					<input
						id="{id}-password"
						bind:value={password}
						type="password"
						autocomplete="new-password"
						placeholder={keeps ? 'Saved; leave empty to keep it' : ''}
						aria-describedby="{id}-password-note"
					/>
					<span class="note" id="{id}-password-note"
						>{profile?.passwordSet
							? 'Type it again if you change the host or user name.'
							: 'Kept sealed, and never shown again.'}</span
					>
				</div>
			{/if}
			{#if !sending}
				<label class="field">
					<span>Folder</span>
					<input bind:value={mailbox} autocomplete="off" spellcheck="false" placeholder="INBOX" />
				</label>
			{/if}
			{#if microsoft}
				<label class="field">
					<span>Application (client) ID</span>
					<input
						bind:value={clientId}
						autocomplete="off"
						spellcheck="false"
						required={!microsoftApp}
						placeholder={microsoftApp ? "The server's" : ''}
					/>
				</label>
				<label class="field">
					<span>Directory (tenant) ID</span>
					<input
						bind:value={tenant}
						autocomplete="off"
						spellcheck="false"
						placeholder={microsoftApp ? "The server's" : 'common'}
					/>
				</label>
			{/if}
		{/if}
		{#if sending}
			<label class="field wide">
				<span>From</span>
				<input
					bind:value={from}
					required
					spellcheck="false"
					placeholder="Mila <mila@example.com>"
				/>
			</label>
		{:else}
			<label class="field wide">
				<span>Addresses look like</span>
				<input
					bind:value={address}
					required
					spellcheck="false"
					placeholder={'mila+{token}@example.com'}
					aria-describedby="{id}-address-note"
				/>
				<span class="note" id="{id}-address-note"
					>Mail to this mailbox, with {'{token}'} where each person's own part goes.</span
				>
			</label>
			<label class="field">
				<span>Check every (seconds)</span>
				<input bind:value={poll} type="number" min="1" max="86400" inputmode="numeric" />
			</label>
			<label class="field">
				<span>Mail dealt with</span>
				<select bind:value={after}>
					<option value="keep">Stays in the mailbox</option>
					<option value="delete">Is deleted</option>
				</select>
			</label>
		{/if}
	</div>
	{#if !folder && security === 'none'}
		<p class="hint">
			{sending
				? 'Without TLS, email crosses the network as it is: only for a relay on a network you trust. Mila signs in only to a server on this computer this way.'
				: 'Without TLS, Mila reads only a mailbox on this computer.'}
		</p>
	{/if}
	{#if microsoft}
		<p class="hint">Save, then sign Mila in to the mailbox at Microsoft from its profile.</p>
	{/if}
	{#if error}<p class="problem" role="alert">{error}</p>{/if}
	<div class="actions">
		<!-- Marked busy, not disabled, so a failure leaves focus where it was. -->
		<Button type="submit" variant="primary" aria-disabled={busy}>{profile ? 'Save' : 'Add'}</Button>
		<Button aria-disabled={busy} onclick={() => !busy && oncancel()}>Cancel</Button>
	</div>
</form>

<style>
	.form {
		display: grid;
		gap: var(--space-3);
		padding: calc(var(--space-4) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--surface-1);
	}
	h3 {
		margin: 0;
		font-size: var(--text-md);
	}
	.fields {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 200px), 1fr));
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
	.hint {
		margin: 0;
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	.problem {
		margin: 0;
		color: var(--danger);
		font-size: var(--text-sm);
		overflow-wrap: anywhere;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
	}
</style>
