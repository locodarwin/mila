<script lang="ts">
	// Settings, Admin, Sign-in's two parts of the second step: who must use
	// one after the email link, and everyone's, with Reset for a lost phone
	// and Remind for someone who has none yet. Unlink, beside them, is for
	// someone whose sign-in with the organization is refused because their
	// account is linked to another account there.
	import { api, call, messageOf, type Schemas } from '../../api/client';
	import { formatDate } from '../../dates';
	import { session } from '../../session.svelte';
	import { showFailure } from '../../signInAgain';
	import { toasts } from '../../toasts.svelte';
	import Button from '../Button.svelte';

	type Who = Schemas['SecondStepRule']['who'];
	type Person = Schemas['AdminSecondStepPerson'];

	/** Made-up data for the style guide, which then asks the server nothing. */
	let { sample }: { sample?: Schemas['AdminSecondStep'] } = $props();

	let who = $state<Who>('none');
	let days = $state(14);
	let saved = $state<Schemas['SecondStepRule'] | null>(null);
	let people = $state<Person[]>([]);
	let saving = $state(false);
	let confirming = $state<string | null>(null);
	let unlinking = $state<string | null>(null);
	/** Reset takes the person's passkeys too: for a lost device that held one. */
	let removePasskeys = $state(false);
	const uid = $props.id();

	const CHOICES: { value: Who; label: string; more?: string }[] = [
		{ value: 'none', label: 'Not required', more: 'People can turn one on for themselves.' },
		{ value: 'admins', label: 'Required for admins' },
		{ value: 'everyone', label: 'Required for everyone', more: 'Guests too.' }
	];
	const KINDS: Record<string, string> = {
		app: 'authenticator app',
		key: 'security key',
		passkey: 'passkey'
	};

	async function load() {
		const got = sample ?? (await call(api.GET('/admin/second-step')));
		saved = got.rule;
		who = got.rule.who;
		days = got.rule.days;
		people = got.people;
	}

	$effect(() => {
		load().catch((err) => toasts.error(messageOf(err)));
	});

	const changed = $derived(!!saved && (saved.who !== who || saved.days !== days));

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (sample) return;
		saving = true;
		try {
			const rule = await call(api.PUT('/admin/second-step', { body: { who, days } }));
			toasts.show(
				rule.who === 'none'
					? 'A second step is not required'
					: `A second step is required for ${rule.who === 'admins' ? 'admins' : 'everyone'}, with ${rule.days} ${rule.days === 1 ? 'day' : 'days'} to set one up`
			);
			await load();
		} catch (err) {
			// Changing the rule needs a recent sign-in, which this offers.
			showFailure(err);
		} finally {
			saving = false;
		}
	}

	function steps(p: Person): string {
		// After a reset, passkeys from before don't count until a new
		// second step or passkey: their days show beside them.
		let days = '';
		if (p.pastDue) days = 'days to set one up are over';
		else if (p.dueAt) {
			const left = Math.max(1, Math.ceil((Date.parse(p.dueAt) - Date.now()) / 86_400_000));
			days = `${left === 1 ? '1 day' : `${left} days`} left`;
		}
		if (p.kinds.length) {
			const words = p.kinds.map((k) => KINDS[k] ?? k).join(', ');
			return words[0].toUpperCase() + words.slice(1) + (days ? ` · reset, ${days}` : '');
		}
		if (p.organization) return 'None needed · signs in with the organization';
		if (!p.required) return 'None';
		if (days) return p.pastDue ? `None · ${days}` : `None yet · ${days}`;
		return 'None yet · days start at their next sign-in';
	}

	// A passkey alone can be the step asked for, so it can be reset too.
	const resettable = (p: Person) => p.kinds.length > 0 || p.recoveryLeft > 0 || p.pastDue;
	const remindable = (p: Person) => p.required && !p.kinds.length && !p.pastDue;

	async function reset(p: Person) {
		if (sample) return;
		if (confirming !== p.id) {
			confirming = p.id;
			removePasskeys = false;
			return;
		}
		confirming = null;
		const andPasskeys = removePasskeys && p.kinds.includes('passkey');
		try {
			await call(
				api.POST('/admin/users/{userId}/second-step/reset', {
					params: { path: { userId: p.id } },
					body: { removePasskeys: andPasskeys }
				})
			);
			toasts.show(
				andPasskeys
					? `Reset ${p.name}'s second step and removed their passkeys`
					: `Reset ${p.name}'s second step`
			);
			await load();
		} catch (err) {
			showFailure(err);
		}
	}

	async function unlink(p: Person) {
		if (sample) return;
		if (unlinking !== p.id) {
			unlinking = p.id;
			return;
		}
		unlinking = null;
		try {
			await call(
				api.POST('/admin/users/{userId}/organization/unlink', {
					params: { path: { userId: p.id } }
				})
			);
			toasts.show(`Unlinked ${p.name} from their account at the organization`);
			await load();
		} catch (err) {
			// It needs a recent sign-in, which this offers.
			showFailure(err);
		}
	}

	async function remind(p: Person) {
		if (sample) return;
		try {
			await call(
				api.POST('/admin/users/{userId}/second-step/remind', { params: { path: { userId: p.id } } })
			);
			toasts.show(`Reminded ${p.name}`);
			await load();
		} catch (err) {
			toasts.error(messageOf(err));
		}
	}
</script>

<section aria-labelledby="{uid}-require">
	<h2 id="{uid}-require">Require a second step</h2>
	<p class="hint">
		For signing in by email link. An authenticator app, a security key or a passkey counts. Passkey
		sign-ins, and sign-ins with the organization, already count.
	</p>
	<form class="rule" onsubmit={save}>
		<fieldset>
			<legend class="visually-hidden">Who must use a second step</legend>
			{#each CHOICES as c (c.value)}
				<label class="opt" class:on={who === c.value}>
					<input type="radio" name="{uid}-who" value={c.value} bind:group={who} />
					<span>
						{c.label}
						{#if c.more}<small>{c.more}</small>{/if}
					</span>
				</label>
			{/each}
		</fieldset>
		<div class="days">
			<label>
				<span>Days to set one up</span>
				<input type="number" min="1" max="90" required bind:value={days} />
			</label>
			<p class="hint">
				Until then people are reminded at each sign-in; after it, the email link stops working for
				them until they set one up. They're emailed when this is turned on.
			</p>
		</div>
		<div><Button type="submit" variant="primary" disabled={saving || !changed}>Save</Button></div>
	</form>
</section>

<section aria-labelledby="{uid}-people">
	<h2 id="{uid}-people">People's second steps</h2>
	<ul class="rows" aria-label="People's second steps">
		{#each people as p (p.id)}
			<li>
				<span class="grow person">
					{p.name}{#if p.id === session.user?.id}<span class="badge">You</span>{/if}
					<span class="sub">{p.email}</span>
				</span>
				<span class="grow">
					{steps(p)}
					<span class="sub">
						{p.recoveryLeft
							? `${p.recoveryLeft} recovery ${p.recoveryLeft === 1 ? 'code' : 'codes'} left`
							: 'No recovery codes'}{p.dueAt && !p.kinds.length
							? ` · until ${formatDate(new Date(p.dueAt))}`
							: ''}{p.organizationLinked ? ' · linked to their account at the organization' : ''}
					</span>
				</span>
				{#if remindable(p)}
					<Button
						size="sm"
						title="Email {p.name} to set one up"
						aria-label="Remind: {p.name}"
						onclick={() => remind(p)}>Remind</Button
					>
				{/if}
				{#if p.organizationLinked}
					<Button
						size="sm"
						variant="danger"
						title="Unlink {p.name}'s account from their account at the organization, so that the next sign-in with it links it again"
						aria-label="{unlinking === p.id ? 'Confirm unlink' : 'Unlink'}: {p.name}"
						onclick={() => unlink(p)}>{unlinking === p.id ? 'Confirm unlink' : 'Unlink'}</Button
					>
				{/if}
				{#if resettable(p) && confirming === p.id && p.kinds.includes('passkey')}
					<label class="also">
						<input type="checkbox" bind:checked={removePasskeys} />
						Remove their passkeys too
					</label>
				{/if}
				{#if resettable(p)}
					<Button
						size="sm"
						variant="danger"
						title="Take away {p.name}'s authenticator apps, security keys and recovery codes"
						aria-label="{confirming === p.id ? 'Confirm reset' : 'Reset'}: {p.name}"
						onclick={() => reset(p)}>{confirming === p.id ? 'Confirm reset' : 'Reset'}</Button
					>
				{/if}
			</li>
		{/each}
	</ul>
	<p class="hint">
		Reset removes someone's authenticator apps, security keys and recovery codes, for a lost phone.
		Their passkeys stay, unless you choose Remove their passkeys too, and still sign in on their
		own; until they set up a new second step or add a passkey, an email link signs them in without
		one and lets them set one up, for the days the rule gives them (14 if it asks nothing of them).
		It's written to both of your security logs. Someone locked out of every admin account can run
		<code>mila user reset-second-step</code> at the server.
	</p>
	{#if people.some((p) => p.organization || p.organizationLinked)}
		<p class="hint">
			Someone's first sign-in with the organization links their account to their account there, and
			only that one signs in to it from then on. Unlink is for someone refused because of it: their
			account there was made anew, or their address has passed to someone who should have this
			account. Their next sign-in with the organization links it again, so make sure the right
			person signs in first. It needs a sign-in from the last 10 minutes and is written to both of
			your security logs; at the server, <code>mila user unlink-organization</code> does the same.
		</p>
	{/if}
</section>

<style>
	fieldset {
		display: grid;
		gap: var(--space-2);
		margin: 0;
		padding: 0;
		border: 0;
	}
	.rule {
		display: grid;
		gap: var(--space-3);
	}
	.opt {
		display: flex;
		align-items: flex-start;
		gap: var(--space-3);
		padding: calc(var(--space-3) - 1px) calc(var(--space-4) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		font-size: var(--text-sm);
		cursor: pointer;
	}
	.opt.on {
		border-color: var(--accent);
		background: var(--accent-soft);
	}
	.opt input {
		flex: none;
		width: 18px;
		height: 18px;
		margin-top: 1px;
	}
	.opt small {
		display: block;
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
	.days {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-end;
		gap: var(--space-3) var(--space-4);
	}
	.days label {
		display: grid;
		gap: var(--space-1);
		font-size: var(--text-xs);
		font-weight: 600;
		color: var(--text-secondary);
	}
	.days input {
		width: 120px;
		height: calc(34px * var(--control-scale));
		min-height: var(--tap-min);
		padding: 0 calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--input-border);
		border-radius: var(--input-radius);
		background: var(--input-bg);
		color: var(--input-text);
	}
	.days .hint {
		flex: 1 1 280px;
	}
	.person .badge {
		margin-left: var(--space-2);
	}
	.also {
		min-height: var(--tap-min);
		display: flex;
		align-items: center;
		gap: var(--space-2);
		font-size: var(--text-sm);
		cursor: pointer;
	}
	.also input {
		width: 18px;
		height: 18px;
	}
</style>
