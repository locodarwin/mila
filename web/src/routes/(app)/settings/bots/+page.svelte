<script lang="ts">
	// Settings, Bots: the person's bots, each opening its own page, and
	// making one.
	import { tick } from 'svelte';
	import { resolve } from '$app/paths';
	import { api, call, type Schemas } from '#lib/api/client.js';
	import { tokensLine, workspacesLine } from '#lib/botList.js';
	import BotBadge from '#lib/components/BotBadge.svelte';
	import Button from '#lib/components/Button.svelte';
	import ShownOnce from '#lib/components/api/ShownOnce.svelte';
	import Avatar from '#lib/components/task/Avatar.svelte';
	import { session } from '#lib/session.svelte.js';
	import { showFailure } from '#lib/signInAgain.js';
	import { relative } from '#lib/time.js';

	let list = $state<Schemas['BotList'] | null>(null);
	let making = $state(false);
	let secret = $state<{ name: string; value: string } | null>(null);
	let shown = $state<ReturnType<typeof ShownOnce>>();
	const focusNew = () => document.getElementById('new-bot')?.focus();

	async function load() {
		list = await call(api.GET('/bots'));
	}

	$effect(() => {
		load().catch((err) => showFailure(err));
	});

	async function made(m: Schemas['MadeBot']) {
		making = false;
		if (m.token) {
			secret = { name: m.bot.name, value: m.token.secret };
			await tick();
			shown?.focus();
		}
		await load().catch((err) => showFailure(err));
		void session.refreshPeople();
	}
</script>

<svelte:head><title>Bots · Mila</title></svelte:head>

<section>
	<div class="head">
		<div>
			<h2>Bots</h2>
			<p class="hint">
				A bot is a member that works through API tokens. Assign it tasks and mention it like anyone
				else; its comments and changes show under its own name. Bots never sign in and get no email.
			</p>
		</div>
		<Button
			id="new-bot"
			variant="primary"
			disabled={!list?.canMake}
			title={list && !list.canMake ? list.why : 'Make a bot of your own'}
			onclick={() => (making = true)}>New bot</Button
		>
	</div>
	{#if list && !list.canMake && list.why}
		<p class="hint" role="status">{list.why}</p>
	{/if}
	{#if secret}
		<ShownOnce
			bind:this={shown}
			title={`${secret.name}'s first token`}
			note="This is the only time Mila shows it, so copy it now. It acts as the bot in all its workspaces. Send it as Authorization: Bearer, followed by the token."
			value={secret.value}
			ondone={() => {
				secret = null;
				focusNew();
			}}
		/>
	{/if}
</section>

<section aria-labelledby="your-bots">
	<h2 id="your-bots">Your bots</h2>
	{#if !list}
		<p class="hint">Loading…</p>
	{:else if !list.bots.length}
		<p class="hint">You have no bots yet.</p>
	{:else}
		<ul class="bots">
			{#each list.bots as b (b.id)}
				<li>
					<Avatar name={b.name} src={b.avatar} size={36} />
					<div class="grow">
						<div class="name">
							<a class="link" href={resolve('/(app)/settings/bots/[id]', { id: b.id })}>{b.name}</a>
							<BotBadge owner={b.ownerName} />
						</div>
						<p class="sub">{workspacesLine(b)}</p>
					</div>
					<div class="use">
						<span>{tokensLine(b)}</span>
						<span>{b.lastUsedAt ? `Last used ${relative(b.lastUsedAt)}` : 'Never used'}</span>
					</div>
				</li>
			{/each}
		</ul>
		<p class="hint">At most {list.max} bots each.</p>
	{/if}
</section>

{#if session.local}
	<section class="half">
		<h2>A bot on this computer</h2>
		<p class="hint">
			A bot joins any of your workspaces as a member, Personal included, since nobody else is here.
			Give an agent on this computer one of its tokens, and what it does shows under the bot's name.
			The address to give it is in Settings, API tokens.
		</p>
	</section>
{:else}
	<section class="half">
		<h2>Who sees a bot</h2>
		<p class="hint">
			Everyone in a workspace it belongs to, with a Bot badge beside its name. Only you manage it:
			its name, picture, workspaces and tokens.
		</p>
	</section>
	<section class="half">
		<h2>Already have an account for an agent?</h2>
		<p class="hint">
			An instance admin can turn it into a bot owned by you, in Settings, Admin, keeping its name,
			history and workspaces.
		</p>
	</section>
{/if}

{#if making}
	{#await import('#lib/components/bots/NewBot.svelte') then { default: NewBot }}
		<NewBot
			onmade={made}
			onclose={() => {
				making = false;
				focusNew();
			}}
		/>
	{/await}
{/if}

<style>
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-start;
		justify-content: space-between;
		gap: var(--space-3);
	}
	.head > div {
		flex: 1 1 20rem;
	}
	.bots {
		display: grid;
		gap: var(--space-2);
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.bots li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3);
		padding: calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
	}
	.grow {
		flex: 1 1 14rem;
		min-width: 0;
	}
	.name {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
		font-weight: 600;
	}
	.sub {
		margin: 0;
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
	.use {
		display: grid;
		justify-items: end;
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
</style>
