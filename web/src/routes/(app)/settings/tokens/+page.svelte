<script lang="ts">
	import { tick } from 'svelte';
	import { resolve } from '$app/paths';
	import Copy from '@lucide/svelte/icons/copy';
	import { copyText } from '#lib/clipboard.js';
	import { api, call, type Schemas } from '#lib/api/client.js';
	import Button from '#lib/components/Button.svelte';
	import ShownOnce from '#lib/components/api/ShownOnce.svelte';
	import TokenList from '#lib/components/api/TokenList.svelte';
	import TokenReach from '#lib/components/api/TokenReach.svelte';
	import { reachBody } from '#lib/tokenReach.js';
	import { session } from '#lib/session.svelte.js';
	import { showFailure } from '#lib/signInAgain.js';
	import { toasts } from '#lib/toasts.svelte.js';

	let tokens = $state<Schemas['ApiToken'][]>([]);
	let secret = $state<{ name: string; value: string } | null>(null);
	let busy = $state(false);
	let shown = $state<ReturnType<typeof ShownOnce>>();
	let nameField = $state<HTMLInputElement>();

	let name = $state('');
	let access = $state<'read' | 'write'>('read');
	// The workspace in view, to begin with; null for all of them.
	let reach = $derived<string[] | null>(session.workspace ? [session.workspace.id] : null);
	let days = $state('90');
	let changing = $state<Schemas['ApiToken'] | null>(null);
	const ChangeReach = $derived(
		changing ? import('#lib/components/api/ChangeReach.svelte').then((m) => m.default) : null
	);

	const workspaceName = (id: string) =>
		session.workspaces.find((w) => w.id === id)?.name ?? 'A workspace you left';

	async function load() {
		tokens = await call(api.GET('/me/tokens'));
	}

	$effect(() => {
		load().catch((err) => showFailure(err));
	});

	async function create(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		try {
			const made = await call(
				api.POST('/me/tokens', {
					body: {
						name,
						canWrite: access === 'write',
						...(reach === null ? {} : { workspaceIds: reach }),
						...(days === 'never' ? {} : { expiresInDays: Number(days) })
					}
				})
			);
			secret = { name: made.token.name, value: made.secret };
			name = '';
			await tick();
			shown?.focus();
			await load();
		} catch (err) {
			showFailure(err);
		} finally {
			busy = false;
		}
	}

	async function setReach(t: Schemas['ApiToken'], ids: string[] | null) {
		try {
			await call(
				api.PATCH('/me/tokens/{tokenId}', {
					params: { path: { tokenId: t.id } },
					body: { workspaceIds: reachBody(ids) }
				})
			);
			toasts.show(`Changed what ${t.name} reaches`);
			await load();
		} catch (err) {
			showFailure(err);
		}
	}

	// On this computer: where an agent here finds this place, which is this
	// window's own address.
	const here = typeof location === 'undefined' ? '' : location.origin;
	const agentLines = [
		{
			id: 'agent-server',
			label: 'For mila mcp, mila api and mila queue',
			value: `MILA_SERVER=${here}`
		},
		{
			id: 'agent-mcp',
			label: 'For an agent that takes MCP by address',
			value: `${here}/api/v1/mcp`
		}
	];
	let copied = $state('');

	async function copyLine(value: string, input: HTMLInputElement | null) {
		if (await copyText(value, input)) copied = 'Copied';
		else {
			input?.select();
			copied = 'Copying did not work here. It is selected; copy it from the field.';
		}
	}

	async function revoke(t: Schemas['ApiToken']) {
		try {
			await call(api.DELETE('/me/tokens/{tokenId}', { params: { path: { tokenId: t.id } } }));
			toasts.show(`Revoked ${t.name}`);
			await load();
		} catch (err) {
			showFailure(err);
		}
	}
</script>

<svelte:head><title>API tokens · Mila</title></svelte:head>

<section>
	<h2>API tokens</h2>
	<p class="hint">
		A token lets a script or another app use Mila as you. It can read and change your work, and can
		never do more than you can in the workspaces it reaches. It cannot sign in, manage your account
		or other tokens, or use admin powers. The
		<a class="link" href={resolve('/api/docs')}>API reference</a> lists what it can do.
	</p>
	<form class="new" onsubmit={create}>
		<label class="field">
			<span>Name</span>
			<input
				bind:this={nameField}
				bind:value={name}
				maxlength="80"
				required
				placeholder="What will use it"
			/>
		</label>
		<fieldset class="field">
			<legend>What it can do</legend>
			<label><input type="radio" bind:group={access} value="read" /> Read only</label>
			<label><input type="radio" bind:group={access} value="write" /> Read and write</label>
		</fieldset>
		<TokenReach bind:value={reach} workspaces={session.workspaces} legend="Where" />
		<label class="field">
			<span>Expires</span>
			<select bind:value={days}>
				<option value="30">In 30 days</option>
				<option value="90">In 90 days</option>
				<option value="365">In a year</option>
				<option value="never">Never</option>
			</select>
		</label>
		<div>
			<Button
				type="submit"
				variant="primary"
				disabled={busy || !name.trim() || (reach !== null && !reach.length)}>Make a token</Button
			>
		</div>
	</form>
	{#if secret}
		<ShownOnce
			bind:this={shown}
			title={`Your new token, ${secret.name}`}
			note="This is the only time Mila shows it, so copy it now. Mila keeps only a fingerprint of it, so nobody can read it back. Send it as Authorization: Bearer, followed by the token."
			value={secret.value}
			ondone={() => {
				secret = null;
				nameField?.focus();
			}}
		/>
	{/if}
</section>

{#if session.local}
	<section aria-labelledby="agent-here">
		<h2 id="agent-here">An agent on this computer</h2>
		<p class="hint">
			A script or agent on this computer reaches this place at its address, with a token from here
			or one of a bot's. Give it the token in a file only you can read.
		</p>
		{#each agentLines as line (line.id)}
			<div class="line">
				<label for={line.id}>{line.label}</label>
				<div class="row">
					<input
						id={line.id}
						readonly
						value={line.value}
						spellcheck="false"
						onfocus={(e) => e.currentTarget.select()}
					/>
					<Button
						title="Copy it"
						onclick={() =>
							copyLine(line.value, document.getElementById(line.id) as HTMLInputElement | null)}
						><Copy size={15} />Copy</Button
					>
				</div>
			</div>
		{/each}
		<p class="status" role="status">{copied}</p>
		<p class="hint">
			The address works only while the Mila app is open. The app keeps this place on the same port
			each time it starts, unless another program has taken that port by then: it then picks another
			and keeps that one, so look here again if an agent can no longer reach it. Use the address as
			it is, with 127.0.0.1: this place answers to no other name, not even localhost.
		</p>
		<p class="hint">
			Nothing outside this computer can reach it, and a website can't use a token through your
			browser. But any program running as you can use a token it can read, just as it can read this
			place's folder.
		</p>
		<p class="hint">
			While the app is closed, another program on this computer could take the port and receive a
			token an agent sends. On a computer shared with other people, give agents' tokens no more than
			they need, and stop agents when you close the app. A token lasts until it expires or you
			revoke it, and a bot's first token never expires, so revoke the ones you no longer use.
		</p>
	</section>
{/if}

<section>
	<h2>Your tokens</h2>
	<TokenList {tokens} {workspaceName} onrevoke={revoke} onreach={(t) => (changing = t)} />
	{#if changing && ChangeReach}
		{#await ChangeReach then Dialog}
			{@const t = changing}
			<Dialog
				token={t}
				workspaces={session.workspaces}
				onsave={(ids) => setReach(t, ids)}
				onclose={() => (changing = null)}
			/>
		{/await}
	{/if}
	{#if session.local}
		<p class="hint">
			Each change a token makes is yours in a task's history, marked with the token's name. Change
			picks the workspaces a token reaches without a new secret. Making, changing and revoking a
			token go in Recent activity, in Settings, Security. For an agent, make a bot in Settings, Bots
			instead: its work shows under its own name.
		</p>
	{:else}
		<p class="hint">
			Each change a token makes is yours in a task's history, marked with the token's name. Change
			picks the workspaces a token reaches without a new secret. Making a token asks for a recent
			sign-in, and it goes in your security log, with an email to you. An app you connected by OAuth
			has a token here too, named after it, which reaches only the agents' tools. For an agent, make
			a bot in Settings, Bots instead: its work shows under its own name.
		</p>
	{/if}
</section>

<style>
	.line {
		display: grid;
		gap: var(--space-1);
		max-width: 40rem;
		margin-bottom: var(--space-2);
		font-size: var(--text-sm);
	}
	.line > label {
		font-size: var(--text-xs);
		font-weight: 600;
		color: var(--text-secondary);
	}
	.row {
		display: flex;
		gap: var(--space-2);
	}
	.row > input {
		flex: 1;
		min-width: 0;
		height: calc(32px * var(--control-scale));
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-md);
		background: var(--surface-1);
		font-family: var(--font-mono);
		font-size: var(--text-sm);
	}
	.status {
		min-height: 1.2em;
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
	.new {
		display: grid;
		gap: var(--space-3);
		max-width: 32rem;
	}
	.field {
		display: grid;
		gap: var(--space-1);
		padding: 0;
		border: none;
		font-size: var(--text-sm);
	}
	.field > span,
	legend {
		padding: 0;
		font-size: var(--text-xs);
		font-weight: 600;
		color: var(--text-secondary);
	}
	.field > label {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		min-height: max(var(--tap-min), 28px);
	}
	.field > input,
	select {
		width: 100%;
		height: calc(34px * var(--control-scale));
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-md);
		background: var(--surface-0);
	}
</style>
