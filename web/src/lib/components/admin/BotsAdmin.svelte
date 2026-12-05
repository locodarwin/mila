<script lang="ts">
	// Settings, Admin, Bots: the switch that lets people make bots, every bot
	// with its owner, giving one to another owner or deleting it, and
	// turning an account into a bot.
	import { api, call, type Schemas } from '../../api/client';
	import { session } from '../../session.svelte';
	import { showFailure } from '../../signInAgain';
	import { relative } from '../../time';
	import { toasts } from '../../toasts.svelte';
	import BotBadge from '../BotBadge.svelte';
	import Button from '../Button.svelte';
	import Checkbox from '../Checkbox.svelte';
	import Avatar from '../task/Avatar.svelte';

	let info = $state<Schemas['AdminBots'] | null>(null);
	let users = $state<Schemas['AdminUser'][]>([]);
	let converting = $state(false);
	let confirming = $state<string | null>(null);
	let giving = $state<Record<string, string>>({});

	async function load() {
		[info, users] = await Promise.all([
			call(api.GET('/admin/bots')),
			call(api.GET('/admin/users'))
		]);
	}

	$effect(() => {
		load().catch((err) => showFailure(err));
	});

	async function setAllowed(on: boolean) {
		try {
			info = await call(api.PUT('/admin/bots', { body: { allowed: on } }));
			toasts.show(on ? 'People may make bots' : 'Bots are off');
		} catch (err) {
			showFailure(err);
		}
	}

	async function give(b: Schemas['AdminBot']) {
		const ownerId = giving[b.id];
		if (!ownerId) return;
		try {
			const now = await call(
				api.PATCH('/admin/bots/{botId}', {
					params: { path: { botId: b.id } },
					body: { ownerId }
				})
			);
			toasts.show(`${now.name} is ${now.ownerName}'s now`);
			delete giving[b.id];
			await load();
		} catch (err) {
			showFailure(err);
		}
	}

	async function remove(b: Schemas['AdminBot']) {
		if (confirming !== b.id) {
			confirming = b.id;
			return;
		}
		confirming = null;
		try {
			await call(api.DELETE('/admin/bots/{botId}', { params: { path: { botId: b.id } } }));
			toasts.show(`Deleted ${b.name}`);
			await load();
		} catch (err) {
			showFailure(err);
		}
	}
</script>

<section>
	<h2>Bots on this Mila</h2>
	{#if info}
		<Checkbox
			label="People may make bots"
			checked={info.allowed}
			onchange={(on) => void setAllowed(on)}
		/>
		<p class="hint">
			Off: nobody can make a bot, and every bot's tokens stop working until it's on again.
		</p>
	{:else}
		<p class="hint">Loading…</p>
	{/if}
</section>

<section aria-labelledby="every-bot">
	<h2 id="every-bot">Every bot</h2>
	{#if info?.bots.length}
		<ul class="list" aria-label="Every bot">
			{#each info.bots as b (b.id)}
				{@const others = users.filter((u) => u.id !== b.ownerId)}
				<li>
					<Avatar name={b.name} src={b.avatar} size={28} />
					<span class="grow">
						<span class="name">{b.name} <BotBadge owner={b.ownerName} /></span>
						<span class="sub"
							>Owned by {b.ownerName || 'nobody'} · {b.workspaces}
							{b.workspaces === 1 ? 'workspace' : 'workspaces'} · {b.lastUsedAt
								? `last used ${relative(b.lastUsedAt)}`
								: 'never used'}</span
						>
					</span>
					<span class="acts">
						<select
							aria-label={`Give ${b.name} to`}
							title="Give it to another owner"
							value={giving[b.id] ?? ''}
							onchange={(e) => (giving[b.id] = e.currentTarget.value)}
						>
							<option value="">Give to…</option>
							{#each others as u (u.id)}<option value={u.id}>{u.name}</option>{/each}
						</select>
						<Button
							size="sm"
							disabled={!giving[b.id]}
							title="Give it to the owner chosen; its tokens stop, and they make new ones"
							aria-label={`Give ${b.name} to the owner chosen`}
							onclick={() => give(b)}>Give</Button
						>
						<Button
							size="sm"
							variant="danger"
							title="Its tokens stop at once and it leaves every workspace; its work keeps its name"
							aria-label={`${confirming === b.id ? 'Confirm deleting' : 'Delete'} ${b.name}`}
							onclick={() => remove(b)}>{confirming === b.id ? 'Confirm delete' : 'Delete'}</Button
						>
					</span>
				</li>
			{/each}
		</ul>
	{:else if info}
		<p class="hint">There are no bots yet.</p>
	{/if}
	<p class="hint">
		Each bot's owner manages it in Settings, Bots. An admin can give a bot to another owner, who
		must be able to add it to each of its workspaces, or delete it; its owner's security log says
		so. Giving a bot away revokes its tokens: the new owner makes their own.
	</p>
</section>

<section aria-labelledby="convert-heading">
	<h2 id="convert-heading">Turn an account into a bot</h2>
	<p class="hint">
		For an account that was made for an agent. It keeps its name, picture, history, workspaces and
		tokens, and can never sign in again.
	</p>
	<div>
		<Button onclick={() => (converting = true)}>Turn an account into a bot</Button>
	</div>
</section>

{#if converting}
	{#await import('./ConvertToBot.svelte') then { default: ConvertToBot }}
		<ConvertToBot
			users={users.filter((u) => u.id !== session.user?.id)}
			owners={users}
			onconverted={() => {
				converting = false;
				void load().catch((err) => showFailure(err));
			}}
			onclose={() => (converting = false)}
		/>
	{/await}
{/if}

<style>
	.list {
		display: grid;
		gap: var(--space-2);
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.list li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3);
	}
	.grow {
		display: grid;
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
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
	.acts {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
	}
	select {
		height: max(var(--tap-min), calc(30px * var(--control-scale)));
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-md);
		background: var(--surface-0);
	}
</style>
