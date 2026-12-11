<script lang="ts">
	// A bot's page: its name and picture, the workspaces it is in, its
	// tokens and what each reaches, and deleting it.
	import { tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import { api, call, type Role, type Schemas } from '#lib/api/client.js';
	import { addableTo } from '#lib/botList.js';
	import BotBadge from '#lib/components/BotBadge.svelte';
	import Button from '#lib/components/Button.svelte';
	import ShownOnce from '#lib/components/api/ShownOnce.svelte';
	import TokenList from '#lib/components/api/TokenList.svelte';
	import Avatar from '#lib/components/task/Avatar.svelte';
	import { formatDate } from '#lib/dates.js';
	import { session } from '#lib/session.svelte.js';
	import { showFailure } from '#lib/signInAgain.js';
	import { toasts } from '#lib/toasts.svelte.js';
	import { reachBody } from '#lib/tokenReach.js';

	const id = $derived(page.params.id ?? '');
	let bot = $state<Schemas['Bot'] | null>(null);
	let tokens = $state<Schemas['ApiToken'][]>([]);
	let missing = $state(false);
	let secret = $state<{ name: string; value: string } | null>(null);
	let shown = $state<ReturnType<typeof ShownOnce>>();
	let dialog = $state<'profile' | 'token' | null>(null);
	let changing = $state<Schemas['ApiToken'] | null>(null);
	let adding = $state(false);
	let addTo = $state('');
	let addAs = $state<Role>('member');
	let deleting = $state(false);

	const path = $derived({ params: { path: { botId: id } } });
	const places = $derived(
		(bot?.workspaces ?? []).map((w) => ({ id: w.workspaceId, name: w.name }))
	);
	const addable = $derived(bot ? addableTo(session.workspaces, bot, session.local) : []);
	const workspaceName = (wsId: string) =>
		places.find((w) => w.id === wsId)?.name ?? 'A workspace it left';

	async function load() {
		try {
			[bot, tokens] = await Promise.all([
				call(api.GET('/bots/{botId}', path)),
				call(api.GET('/bots/{botId}/tokens', path))
			]);
		} catch (err) {
			missing = true;
			showFailure(err);
		}
	}

	$effect(() => {
		if (id) void load();
	});

	async function add(e: SubmitEvent) {
		e.preventDefault();
		if (!addTo) return;
		try {
			bot = await call(
				api.PUT('/bots/{botId}/workspaces/{workspaceId}', {
					params: { path: { botId: id, workspaceId: addTo } },
					body: { role: addAs as 'member' | 'guest' }
				})
			);
			toasts.show(`Added ${bot.name} to ${workspaceName(addTo)}`);
			adding = false;
			addTo = '';
			void session.refreshPeople();
		} catch (err) {
			showFailure(err);
		}
	}

	async function remove(w: Schemas['BotWorkspace']) {
		try {
			bot = await call(
				api.DELETE('/bots/{botId}/workspaces/{workspaceId}', {
					params: { path: { botId: id, workspaceId: w.workspaceId } }
				})
			);
			toasts.show(`Took ${bot.name} out of ${w.name}`);
			tokens = await call(api.GET('/bots/{botId}/tokens', path));
			void session.refreshPeople();
		} catch (err) {
			showFailure(err);
		}
	}

	async function revoke(t: Schemas['ApiToken']) {
		try {
			await call(
				api.DELETE('/bots/{botId}/tokens/{tokenId}', {
					params: { path: { botId: id, tokenId: t.id } }
				})
			);
			toasts.show(`Revoked ${t.name}`);
			await load();
		} catch (err) {
			showFailure(err);
		}
	}

	async function setReach(t: Schemas['ApiToken'], ids: string[] | null) {
		try {
			await call(
				api.PATCH('/bots/{botId}/tokens/{tokenId}', {
					params: { path: { botId: id, tokenId: t.id } },
					body: { workspaceIds: reachBody(ids) }
				})
			);
			toasts.show(`Changed what ${t.name} reaches`);
			tokens = await call(api.GET('/bots/{botId}/tokens', path));
		} catch (err) {
			showFailure(err);
		}
	}

	async function made(name: string, value: string) {
		dialog = null;
		secret = { name, value };
		await load();
		await tick();
		shown?.focus();
	}

	async function deleteBot() {
		if (!deleting) {
			deleting = true;
			return;
		}
		try {
			await call(api.DELETE('/bots/{botId}', path));
			toasts.show(`Deleted ${bot?.name ?? 'the bot'}`);
			void session.refreshPeople();
			await goto(resolve('/(app)/settings/bots'));
		} catch (err) {
			deleting = false;
			showFailure(err);
		}
	}

	const roleName = (r: Role) => (r === 'guest' ? 'Guest' : 'Member');
</script>

<svelte:head><title>{bot?.name ?? 'Bot'} · Bots · Mila</title></svelte:head>

<a class="back link" href={resolve('/(app)/settings/bots')}><ChevronLeft size={16} />Bots</a>

{#if bot}
	<section class="who">
		<Avatar name={bot.name} src={bot.avatar} size={48} />
		<div class="grow">
			<div class="name">
				<h2>{bot.name}</h2>
				<BotBadge owner={bot.ownerName} />
			</div>
			<p class="sub">
				Owned by {bot.ownerId === session.user?.id ? 'you' : bot.ownerName} · made {formatDate(
					bot.createdAt.slice(0, 10)
				)}{#if bot.botSince}
					· turned into a bot {formatDate(bot.botSince.slice(0, 10))}{/if}
			</p>
		</div>
		<Button onclick={() => (dialog = 'profile')}>Rename or change picture</Button>
	</section>

	<section class="half" aria-labelledby="bot-workspaces">
		<div class="head">
			<h2 id="bot-workspaces">Workspaces</h2>
			<Button
				size="sm"
				disabled={!addable.length}
				title={addable.length
					? 'Add it to a workspace where you may add people'
					: 'It is in every workspace where you may add people'}
				onclick={() => (adding = !adding)}>Add to a workspace</Button
			>
		</div>
		{#if adding}
			<form class="add" onsubmit={add}>
				<select aria-label="Workspace to add it to" bind:value={addTo} required>
					<option value="" disabled>Choose a workspace</option>
					{#each addable as w (w.id)}<option value={w.id}>{w.name}</option>{/each}
				</select>
				{#if !session.local}
					<select aria-label="Its role there" bind:value={addAs}>
						<option value="member">Member</option>
						<option value="guest">Guest</option>
					</select>
				{/if}
				<Button type="submit" size="sm" variant="primary" disabled={!addTo}>Add</Button>
			</form>
		{/if}
		{#if bot.workspaces.length}
			<ul class="rows">
				{#each bot.workspaces as w (w.workspaceId)}
					<li>
						<span class="grow">{w.name}</span>
						<span class="role">{roleName(w.role)}</span>
						<Button
							size="sm"
							title="Take it out of this workspace; its tokens stop reaching it"
							aria-label={`Remove ${bot.name} from ${w.name}`}
							onclick={() => remove(w)}>Remove</Button
						>
					</li>
				{/each}
			</ul>
		{:else}
			<p class="hint">It is in no workspace yet.</p>
		{/if}
		<p class="hint">A workspace's owners and admins can also remove it, as with anyone.</p>
	</section>

	<section class="half" aria-labelledby="bot-tokens">
		<div class="head">
			<h2 id="bot-tokens">Tokens</h2>
			<Button size="sm" onclick={() => (dialog = 'token')}>New token</Button>
		</div>
		{#if secret}
			<ShownOnce
				bind:this={shown}
				title={`${bot.name}'s new token, ${secret.name}`}
				note="This is the only time Mila shows it, so copy it now. It acts as the bot. Send it as Authorization: Bearer, followed by the token."
				value={secret.value}
				ondone={() => (secret = null)}
			/>
		{/if}
		<TokenList
			{tokens}
			{workspaceName}
			whose="its"
			onrevoke={revoke}
			onreach={(t) => (changing = t)}
		/>
		<p class="hint">
			Change picks the workspaces a token reaches; the secret stays the same. Each change it makes
			shows under {bot.name} in a task's history.
		</p>
	</section>

	<section class="danger">
		<p class="hint">
			Delete {bot.name}: its tokens stop at once and it leaves every workspace. Tasks, comments and
			history keep its name.
		</p>
		<Button variant="danger" onclick={deleteBot}
			>{deleting ? `Confirm deleting ${bot.name}` : 'Delete bot'}</Button
		>
	</section>
{:else if missing}
	<p class="hint">No such bot.</p>
{:else}
	<p class="hint">Loading…</p>
{/if}

{#if bot && dialog === 'profile'}
	{#await import('#lib/components/bots/BotProfile.svelte') then { default: BotProfile }}
		<BotProfile
			{bot}
			onchange={(b) => {
				bot = b;
				void session.refreshPeople();
			}}
			onclose={() => (dialog = null)}
		/>
	{/await}
{/if}
{#if bot && dialog === 'token'}
	{#await import('#lib/components/bots/BotToken.svelte') then { default: BotToken }}
		<BotToken {bot} workspaces={places} onmade={made} onclose={() => (dialog = null)} />
	{/await}
{/if}
{#if changing}
	{#await import('#lib/components/api/ChangeReach.svelte') then { default: ChangeReach }}
		{@const t = changing}
		<ChangeReach
			token={t}
			workspaces={places}
			whose="its"
			onsave={(ids) => setReach(t, ids)}
			onclose={() => (changing = null)}
		/>
	{/await}
{/if}

<style>
	.back {
		display: inline-flex;
		align-items: center;
		gap: var(--space-1);
		min-height: max(var(--tap-min), 28px);
		font-size: var(--text-sm);
	}
	.who {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3);
	}
	.grow {
		flex: 1 1 12rem;
		min-width: 0;
	}
	.name {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
	}
	.name h2 {
		margin: 0;
	}
	.sub {
		margin: 0;
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
	}
	.head h2 {
		margin: 0;
	}
	.add {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
	}
	.add select {
		height: max(var(--tap-min), calc(30px * var(--control-scale)));
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-md);
		background: var(--surface-0);
	}
	.rows {
		display: grid;
		gap: var(--space-2);
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.rows li {
		display: flex;
		align-items: center;
		gap: var(--space-3);
	}
	.role {
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
	.danger {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-3);
		padding: calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--danger);
		border-radius: var(--radius-md);
	}
	.danger p {
		flex: 1 1 18rem;
		margin: 0;
	}
</style>
