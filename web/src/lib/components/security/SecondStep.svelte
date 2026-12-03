<script lang="ts">
	// Settings, Security's Second step: authenticator apps, recovery codes,
	// and whether this Mila requires one. Its dialogs load only when opened.
	import Smartphone from '@lucide/svelte/icons/smartphone';
	import ListOrdered from '@lucide/svelte/icons/list-ordered';
	import { api, call, messageOf, type Schemas } from '../../api/client';
	import { browserSupportsWebAuthn } from '../../api/passkeys';
	import { formatDate } from '../../dates';
	import { session } from '../../session.svelte';
	import { showFailure } from '../../signInAgain';
	import { relative } from '../../time';
	import { toasts } from '../../toasts.svelte';
	import Button from '../Button.svelte';
	import KeyFob from './KeyFob.svelte';

	interface Props {
		/** Open the authenticator app's setup at once (from ?add=app). */
		adding?: boolean;
		/** Something changed that the page's other parts show (the log). */
		onchange?: () => void;
		/** Made-up data for the style guide, which then asks the server nothing. */
		sample?: Schemas['SecondStepStatus'];
	}

	let { adding = false, onchange, sample }: Props = $props();
	let status = $state<Schemas['SecondStepStatus'] | null>(null);
	let setup = $state(false);
	let keySetup = $state(false);
	let codes = $state<string[] | null>(null);
	let confirming = $state<string | null>(null);
	let busy = $state(false);
	const email = $derived(session.user?.email ?? '');
	const uid = $props.id();

	const apps = $derived(status?.steps.filter((s) => s.kind === 'app') ?? []);
	const keys = $derived(status?.steps.filter((s) => s.kind === 'key') ?? []);
	const canKey = $derived(session.passkeys && browserSupportsWebAuthn());
	const on = $derived((status?.steps.length ?? 0) > 0);

	async function load() {
		status = sample ?? (await call(api.GET('/me/second-step')));
	}

	$effect(() => {
		load().catch((err) => toasts.error(messageOf(err)));
	});
	$effect(() => {
		if (adding) setup = true;
	});

	function changed() {
		onchange?.();
		return load();
	}

	async function added(result: Schemas['SecondStepAdded']) {
		setup = false;
		keySetup = false;
		toasts.show(`${result.step.name} is on`);
		if (result.recoveryCodes) codes = result.recoveryCodes;
		await changed();
	}

	async function rename(step: Schemas['SecondStep']) {
		if (sample) return;
		const name = prompt('Name it', step.name)?.trim();
		if (!name || name === step.name) return;
		try {
			await call(
				api.PATCH('/me/second-step/steps/{stepId}', {
					params: { path: { stepId: step.id } },
					body: { name }
				})
			);
			await changed();
		} catch (err) {
			toasts.error(messageOf(err));
		}
	}

	// Removing one cannot be undone, so it takes a second click.
	async function remove(step: Schemas['SecondStep']) {
		if (sample) return;
		if (confirming !== step.id) {
			confirming = step.id;
			return;
		}
		confirming = null;
		try {
			await call(
				api.DELETE('/me/second-step/steps/{stepId}', { params: { path: { stepId: step.id } } })
			);
			toasts.show(`Removed ${step.name}`);
			await changed();
		} catch (err) {
			showFailure(err);
		}
	}

	async function newCodes() {
		if (sample) return;
		busy = true;
		try {
			codes = (await call(api.POST('/me/second-step/recovery-codes'))).codes;
			await changed();
		} catch (err) {
			showFailure(err);
		} finally {
			busy = false;
		}
	}

	function setupFailed(err: unknown) {
		setup = false;
		keySetup = false;
		showFailure(err);
	}

	const daysLeft = (at: string) =>
		Math.max(1, Math.ceil((Date.parse(at) - Date.now()) / 86_400_000));
</script>

{#snippet item(step: Schemas['SecondStep'], what: string)}
	<li class="item">
		<span class="grow">
			{step.name}
			<span class="sub">
				Added {relative(step.createdAt)}{step.lastUsedAt
					? ` · last used ${relative(step.lastUsedAt)}`
					: ''}
			</span>
		</span>
		<Button title="Rename it" size="sm" variant="ghost" onclick={() => rename(step)}>Rename</Button>
		<Button size="sm" variant="danger" title="Remove this {what}" onclick={() => remove(step)}>
			{confirming === step.id ? 'Confirm remove' : 'Remove'}
		</Button>
	</li>
{/snippet}

<section aria-labelledby="{uid}-title">
	<div class="head">
		<h2 id="{uid}-title">Second step</h2>
		{#if status}
			<span class="pill" class:on>{on ? 'On' : 'Off'}</span>
			{#if status.required}<span class="pill required">Required by this Mila</span>{/if}
		{/if}
	</div>
	<p class="hint">
		After the email link, Mila asks for one of these. Signing in with a passkey doesn't ask again: a
		passkey counts as one, and works as the second step too.
		{#if session.organization}Signing in with your organization's button doesn't ask either.{/if}
	</p>
	{#if status?.required && status.dueAt && !status.pastDue}
		<p class="due">
			{daysLeft(status.dueAt) === 1 ? '1 day' : `${daysLeft(status.dueAt)} days`} left to set one up,
			until {formatDate(new Date(status.dueAt))}. After that you can't sign in by email link without
			one.
		</p>
	{:else if status?.required && status.pastDue}
		<p class="due">
			Your days to set one up are over, so an email link alone no longer signs you in. Set one up
			now.
		</p>
	{/if}
	<ul class="rows" aria-label="Second step">
		<li>
			<Smartphone size={16} />
			<strong class="grow">Authenticator apps</strong>
			<Button size="sm" onclick={() => (setup = !sample)}>Add an authenticator app</Button>
		</li>
		{#each apps as app (app.id)}{@render item(app, 'authenticator app')}{/each}
		<li>
			<KeyFob />
			<strong class="grow">Security keys</strong>
			{#if canKey}
				<Button size="sm" onclick={() => (keySetup = !sample)}>Add a security key</Button>
			{:else if !session.passkeys}
				<span class="left">Need this Mila to be served from a domain name</span>
			{/if}
		</li>
		{#each keys as key (key.id)}{@render item(key, 'security key')}{/each}
		<li>
			<ListOrdered size={16} />
			<strong class="grow">Recovery codes</strong>
			{#if status && (on || status.recoveryLeft > 0)}
				<span class="left">{status.recoveryLeft} of 10 left</span>
				<Button size="sm" disabled={busy} onclick={newCodes}>Make new codes</Button>
			{:else}
				<span class="left">Come with your first second step</span>
			{/if}
		</li>
	</ul>
	<p class="hint">
		Removing the last one turns the second step off, unless this Mila requires it: then it asks you
		to add another first.
	</p>
</section>

{#if setup}
	{#await import('./AuthenticatorSetup.svelte') then { default: AuthenticatorSetup }}
		<AuthenticatorSetup
			{email}
			onfail={setupFailed}
			onadded={added}
			oncancel={() => (setup = false)}
		/>
	{/await}
{/if}
{#if keySetup}
	{#await import('./SecurityKeySetup.svelte') then { default: SecurityKeySetup }}
		<SecurityKeySetup onfail={setupFailed} onadded={added} oncancel={() => (keySetup = false)} />
	{/await}
{/if}
{#if codes}
	{#await import('./RecoveryCodes.svelte') then { default: RecoveryCodes }}
		<RecoveryCodes {codes} {email} ondone={() => (codes = null)} />
	{/await}
{/if}

<style>
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-3);
	}
	.head h2 {
		margin-right: auto;
	}
	.pill {
		padding: 1px var(--space-2);
		border-radius: var(--radius-full);
		background: var(--surface-2);
		font-size: var(--text-xs);
		font-weight: 600;
	}
	.pill.on {
		background: var(--accent-soft);
	}
	.pill.required {
		background: var(--palette-amber-soft);
	}
	.due {
		max-width: 72ch;
		padding: calc(var(--space-2) - 1px) calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--palette-amber);
		border-radius: var(--radius-md);
		background: var(--palette-amber-soft);
		font-size: var(--text-sm);
	}
	.item {
		padding-left: calc(var(--space-4) + 16px + var(--space-3)) !important;
	}
	.left {
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
</style>
