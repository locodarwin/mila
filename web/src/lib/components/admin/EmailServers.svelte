<script lang="ts">
	// Settings, Admin, Email: the servers Mila sends email through and the
	// mailboxes email to task reads, as profiles, one of each kind in use.
	// Choosing one takes effect at once. The server's own settings show as
	// the read-only "Server settings". Exports hold no password or sign-in,
	// so an imported profile needs its password before it can be used.
	import { tick, untrack } from 'svelte';
	import { announce } from '../../announce.svelte';
	import { ApiError, api, call, messageOf, type Schemas } from '../../api/client';
	import { showFailure } from '../../signInAgain';
	import { toasts } from '../../toasts.svelte';
	import Button from '../Button.svelte';
	import HelpLink from '../help/HelpLink.svelte';
	import EmailServerForm from './EmailServerForm.svelte';
	import MicrosoftMailbox from './MicrosoftMailbox.svelte';

	type Kind = Schemas['EmailServerKind'];
	type Profile = Schemas['EmailServer'];

	interface Props {
		/** A list to show without asking the server (the style guide). */
		sample?: Schemas['EmailServerList'];
	}

	let { sample }: Props = $props();

	let list = $state<Schemas['EmailServerList'] | null>(untrack(() => sample ?? null));
	let loadError = $state('');
	/** The form open: a kind's new profile, or a profile to change. */
	let open = $state<{ kind: Kind; profile?: Profile } | null>(null);
	let confirming = $state('');
	let busy = $state('');
	/** What the last Check or test of each profile found. */
	let found = $state<Record<string, { ok: boolean; text: string }>>({});
	let importing = $state<HTMLInputElement>();

	async function load() {
		if (sample) return;
		try {
			list = await call(api.GET('/admin/email-servers'));
			loadError = '';
		} catch (err) {
			loadError = messageOf(err);
		}
	}
	$effect(() => {
		void load();
	});

	const SECURITY: Record<string, string> = { starttls: 'STARTTLS', tls: 'TLS', none: 'no TLS' };

	/** A profile in a line: where it connects, and as whom. */
	function summary(p: Profile): string {
		const s = p.settings;
		const parts: string[] = [];
		if (s.transport === 'files') parts.push("The server's own folder, for tests");
		else {
			parts.push(`${s.host}:${s.port}, ${SECURITY[s.security ?? ''] ?? ''}`);
			if (s.auth === 'microsoft') parts.push(`Microsoft sign-in for ${s.username}`);
			else if (s.username) parts.push(`as ${s.username}`);
			else if (s.usernameSecret) parts.push('user name same as the password');
			else if (p.kind === 'sending' && !p.server) parts.push('no sign-in');
		}
		if (p.kind === 'sending' && s.from) parts.push(`from ${s.from}`);
		if (p.kind === 'receiving') {
			if (s.mailbox && s.transport !== 'files') parts.push(`folder ${s.mailbox}`);
			if (s.address) parts.push(`addresses like ${s.address}`);
		}
		return parts.join(' · ');
	}

	const inUse = (kind: Kind) => list?.inUse[kind] ?? '';

	/**
	 * Puts focus on an element of the page by its ID once the page shows it:
	 * where a form closed from, or what a change left. A button that is
	 * working is only marked so (aria-disabled), never disabled, which would
	 * drop focus to the page.
	 */
	async function focusOn(id: string) {
		await tick();
		document.getElementById(id)?.focus();
	}
	const rowId = (id: string) => `email-profile-${id}`;

	/** Runs an action on a profile, saying a failure; a change that wants a recent sign-in offers one. */
	async function act(id: string, fn: () => Promise<void>) {
		if (busy) return;
		busy = id;
		try {
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.code === 'sign_in_again') showFailure(err);
			else found[id] = { ok: false, text: messageOf(err) };
		} finally {
			busy = '';
		}
	}

	const use = (kind: Kind, p: Profile | null) =>
		act(p?.id ?? `none-${kind}`, async () => {
			list = await call(
				api.PUT('/admin/email-servers/in-use', { body: { kind, ...(p ? { id: p.id } : {}) } })
			);
			const said = p
				? `${p.name} is in use`
				: kind === 'sending'
					? 'Email now goes to the server log'
					: 'Email to task is off';
			toasts.show(said);
			// The Use button goes with the change: on to the row in use, or the line saying it's off.
			void focusOn(p ? rowId(p.id) : kind === 'sending' ? rowId('log') : 'email-receiving-state');
		});

	const check = (p: Profile) =>
		act(p.id, async () => {
			delete found[p.id];
			const { what } = await call(
				api.POST('/admin/email-servers/{serverId}/check', { params: { path: { serverId: p.id } } })
			);
			found[p.id] = { ok: true, text: `It works: ${what}.` };
			announce(found[p.id].text);
		});

	const test = (p: Profile) =>
		act(p.id, async () => {
			delete found[p.id];
			const { to } = await call(
				api.POST('/admin/email-servers/{serverId}/test', { params: { path: { serverId: p.id } } })
			);
			found[p.id] = { ok: true, text: `Sent a test email to ${to}.` };
			announce(found[p.id].text);
		});

	const remove = (p: Profile) =>
		act(p.id, async () => {
			await call(
				api.DELETE('/admin/email-servers/{serverId}', { params: { path: { serverId: p.id } } })
			);
			confirming = '';
			toasts.show(`Deleted ${p.name}`);
			await load();
			void focusOn(`email-add-${p.kind}`);
		});

	/** Saves an export as a file. */
	function download(text: string, name: string) {
		const url = URL.createObjectURL(new Blob([text], { type: 'application/json' }));
		const a = document.createElement('a');
		a.href = url;
		a.download = name;
		a.click();
		setTimeout(() => URL.revokeObjectURL(url), 1000);
	}
	const fileName = (p?: Profile) =>
		p
			? `mila-email-server-${p.name.replace(/[^A-Za-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'profile'}.json`
			: 'mila-email-servers.json';

	const exportOne = (p?: Profile) =>
		act(p?.id ?? 'export', async () => {
			const e = await call(
				api.GET('/admin/email-servers/export', { params: { query: p ? { id: p.id } : {} } })
			);
			download(JSON.stringify(e, null, 2), fileName(p));
			toasts.show(p ? `Exported ${p.name}` : 'Exported every profile');
		});

	async function importFile(e: Event & { currentTarget: HTMLInputElement }) {
		const file = e.currentTarget.files?.[0];
		e.currentTarget.value = '';
		if (!file) return;
		await act('import', async () => {
			const made = await call(
				api.POST('/admin/email-servers/import', { body: { text: await file.text() } })
			);
			const needing = made.filter((p) => p.needs).length;
			toasts.show(
				`Imported ${made.length} ${made.length === 1 ? 'profile' : 'profiles'}` +
					(needing
						? `. ${needing === 1 ? 'One needs' : `${needing} need`} a password or sign-in before use.`
						: '')
			);
			await load();
		});
	}

	/** The form closes, saved or not: focus goes back to what opened it, or to a profile just added. */
	async function closeForm(made?: Profile) {
		const was = open;
		open = null;
		if (!was) return;
		if (made) await load();
		void focusOn(
			was.profile
				? `email-change-${was.profile.id}`
				: made
					? rowId(made.id)
					: `email-add-${was.kind}`
		);
	}

	const NEEDS: Record<string, string> = {
		password: 'Needs a password',
		microsoft: 'Needs a Microsoft sign-in'
	};
</script>

{#snippet row(p: Profile)}
	{@const used = inUse(p.kind) === p.id}
	<li class="profile" class:used id={rowId(p.id)} tabindex="-1">
		<div class="top">
			<div class="what">
				<span class="name">{p.name}</span>
				{#if used}<span class="pill on">In use</span>{/if}
				{#if p.server}<span class="pill">From how Mila was started</span>{/if}
				{#if p.needs}<span class="pill bad">{NEEDS[p.needs]}</span>{/if}
				<span class="sub">{summary(p)}</span>
			</div>
			<div class="actions">
				{#if !used}
					<Button
						size="sm"
						variant="primary"
						disabled={!!p.needs}
						aria-disabled={!!busy}
						title={p.needs ? NEEDS[p.needs] : `Put ${p.name} in use now`}
						aria-label={`Use ${p.name}`}
						onclick={() => use(p.kind, p)}>Use</Button
					>
				{/if}
				<Button
					size="sm"
					disabled={!!p.needs}
					aria-disabled={!!busy}
					aria-busy={busy === p.id}
					title="Connect and sign in, sending and reading nothing"
					aria-label={`Check ${p.name}`}
					onclick={() => check(p)}>Check</Button
				>
				{#if p.kind === 'sending'}
					<Button
						size="sm"
						disabled={!!p.needs}
						aria-disabled={!!busy}
						aria-busy={busy === p.id}
						title="Send yourself a test email through it now"
						aria-label={`Send a test email through ${p.name}`}
						onclick={() => test(p)}>Send a test</Button
					>
				{/if}
				{#if !p.server}
					<Button
						size="sm"
						id="email-change-{p.id}"
						aria-disabled={!!busy}
						aria-label={`Change ${p.name}`}
						title="Change its settings"
						onclick={() => {
							if (!busy) open = { kind: p.kind, profile: p };
						}}>Change</Button
					>
				{/if}
				<Button
					size="sm"
					variant="ghost"
					aria-disabled={!!busy}
					title="Save it as a file, without its password"
					aria-label={`Export ${p.name}`}
					onclick={() => exportOne(p)}>Export</Button
				>
				{#if !p.server && !used}
					<Button
						size="sm"
						variant="ghost"
						id="email-delete-{p.id}"
						aria-disabled={!!busy}
						aria-label={`Delete ${p.name}`}
						onclick={() => {
							if (!busy) confirming = p.id;
						}}>Delete</Button
					>
				{/if}
			</div>
		</div>
		{#if found[p.id]}
			<p class={found[p.id].ok ? 'found' : 'problem'} role={found[p.id].ok ? 'status' : 'alert'}>
				{found[p.id].text}
			</p>
		{/if}
		{#if confirming === p.id}
			<div class="confirm" role="group" aria-label={`Delete ${p.name}`}>
				<p>Delete {p.name}? Its password or sign-in goes with it.</p>
				<div class="actions">
					<Button variant="danger" aria-disabled={!!busy} onclick={() => remove(p)}>Delete</Button>
					<Button
						onclick={() => {
							confirming = '';
							void focusOn(`email-delete-${p.id}`);
						}}>Keep it</Button
					>
				</div>
			</div>
		{/if}
		{#if p.microsoft && !p.server}
			<MicrosoftMailbox
				mailbox={p.microsoft}
				heading={`Microsoft sign-in for ${p.name}`}
				refresh={load}
				calls={{
					connect: () =>
						call(
							api.POST('/admin/email-servers/{serverId}/microsoft', {
								params: { path: { serverId: p.id } }
							})
						),
					cancel: () =>
						call(
							api.POST('/admin/email-servers/{serverId}/microsoft/cancel', {
								params: { path: { serverId: p.id } }
							})
						),
					disconnect: () =>
						call(
							api.DELETE('/admin/email-servers/{serverId}/microsoft', {
								params: { path: { serverId: p.id } }
							})
						)
				}}
			/>
		{/if}
		{#if open?.profile?.id === p.id && list}
			<EmailServerForm
				kind={p.kind}
				profile={p}
				files={list.files[p.kind]}
				microsoftApp={list.microsoftApp}
				onsaved={closeForm}
				oncancel={() => closeForm()}
			/>
		{/if}
	</li>
{/snippet}

{#snippet kindSection(kind: Kind)}
	{@const profiles = kind === 'sending' ? (list?.sending ?? []) : (list?.receiving ?? [])}
	{@const hasServer = profiles.some((p) => p.server)}
	<section aria-labelledby="email-{kind}">
		<h2 id="email-{kind}">
			{kind === 'sending' ? 'Sending' : 'Receiving'}
			{#if kind === 'sending'}<HelpLink topic="email-servers" label="About email servers" />{/if}
		</h2>
		<p class="hint">
			{kind === 'sending'
				? 'The server Mila sends email through: sign-in links, invitations, notifications and reminders.'
				: "The mailbox email to task reads: mail to each person's own address there becomes a task."}
			The one in use changes at once, with no restart.
		</p>
		{#if list?.problems[kind]}<p class="problem" role="alert">{list.problems[kind]}</p>{/if}
		<ul
			class="profiles"
			aria-label={kind === 'sending' ? 'Sending profiles' : 'Receiving profiles'}
		>
			{#each profiles as p (p.id)}
				{@render row(p)}
			{/each}
			{#if kind === 'sending' && !hasServer}
				<li class="profile" class:used={!inUse(kind)} id={rowId('log')} tabindex="-1">
					<div class="top">
						<div class="what">
							<span class="name">The server log</span>
							{#if !inUse(kind)}<span class="pill on">In use</span>{/if}
							<span class="sub"
								>No email is sent: each is written to the log, as when nothing is set up.</span
							>
						</div>
						{#if inUse(kind)}
							<div class="actions">
								<Button size="sm" aria-disabled={!!busy} onclick={() => use(kind, null)}
									>Use the log</Button
								>
							</div>
						{/if}
					</div>
				</li>
			{/if}
		</ul>
		{#if kind === 'receiving'}
			<p class="hint" id="email-receiving-state" tabindex="-1">
				{inUse(kind) ? 'Email to task is on.' : 'Email to task is off: no mailbox is in use.'}
			</p>
		{/if}
		<div class="actions">
			<Button
				id="email-add-{kind}"
				disabled={!list}
				aria-disabled={!!busy}
				onclick={() => {
					if (!busy) open = { kind };
				}}
				aria-expanded={open?.kind === kind && !open.profile}
			>
				{kind === 'sending' ? 'Add a sending profile' : 'Add a receiving profile'}
			</Button>
			{#if kind === 'receiving' && inUse(kind)}
				<Button
					aria-disabled={!!busy}
					title="Stop reading any mailbox; addresses stop working until one is in use"
					onclick={() => use(kind, null)}>Turn off email to task</Button
				>
			{/if}
		</div>
		{#if open && open.kind === kind && !open.profile && list}
			<EmailServerForm
				{kind}
				files={list.files[kind]}
				microsoftApp={list.microsoftApp}
				onsaved={closeForm}
				oncancel={() => closeForm()}
			/>
		{/if}
	</section>
{/snippet}

{#if loadError}
	<section>
		<h2>Email</h2>
		<p class="problem" role="alert">{loadError}</p>
	</section>
{:else if !list}
	<section>
		<h2>Email</h2>
		<p class="hint">Loading…</p>
	</section>
{:else}
	{@render kindSection('sending')}
	{@render kindSection('receiving')}
	<section class="half" aria-labelledby="email-exchange">
		<h2 id="email-exchange">Export and import</h2>
		<p class="hint">
			Profiles go to another Mila as a file, without their passwords or sign-ins. Imported ones come
			in beside those here, never over them, and need their password before they can be used.
		</p>
		<div class="actions">
			<Button aria-disabled={!!busy} onclick={() => exportOne()}>Export every profile</Button>
			<Button aria-disabled={!!busy} onclick={() => !busy && importing?.click()}
				>Import profiles…</Button
			>
			<input
				bind:this={importing}
				class="visually-hidden"
				type="file"
				accept="application/json,.json"
				aria-label="Import profiles from a file"
				tabindex="-1"
				onchange={importFile}
			/>
		</div>
		{#if found['import']}
			<p class="problem" role="alert">{found['import'].text}</p>
		{/if}
	</section>
{/if}

<style>
	section {
		position: relative;
	}
	.profiles {
		display: grid;
		gap: var(--space-2);
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.profile {
		display: grid;
		gap: var(--space-2);
		padding: calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
	}
	.profile.used {
		border-color: var(--accent);
	}
	.top {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-start;
		justify-content: space-between;
		gap: var(--space-2) var(--space-3);
	}
	.what {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1) var(--space-2);
		min-width: 0;
		flex: 1 1 280px;
	}
	.name {
		font-weight: 600;
		overflow-wrap: anywhere;
	}
	.sub {
		flex-basis: 100%;
		color: var(--text-secondary);
		font-size: var(--text-sm);
		overflow-wrap: anywhere;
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
	.pill.bad,
	.problem {
		color: var(--danger);
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
	}
	.problem,
	.found {
		margin: 0;
		font-size: var(--text-sm);
		overflow-wrap: anywhere;
	}
	.found {
		color: var(--text-secondary);
	}
	.confirm {
		display: grid;
		gap: var(--space-2);
	}
	.confirm p {
		margin: 0;
	}
</style>
