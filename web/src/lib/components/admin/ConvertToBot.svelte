<script lang="ts">
	// Turning an account into a bot, for an instance admin: the account, its
	// owner, what changes, and its name typed to confirm.
	import { api, call, type Schemas } from '../../api/client';
	import { showFailure } from '../../signInAgain';
	import { toasts } from '../../toasts.svelte';
	import Button from '../Button.svelte';
	import Modal from '../files/Modal.svelte';

	interface Props {
		/** The accounts that may be turned into bots. */
		users: Schemas['AdminUser'][];
		/** Who may own it. */
		owners: Schemas['AdminUser'][];
		onconverted: () => void;
		onclose: () => void;
	}

	let { users, owners, onconverted, onclose }: Props = $props();
	const uid = $props.id();
	let account = $state('');
	let owner = $state('');
	let typed = $state('');
	let busy = $state(false);

	const target = $derived(users.find((u) => u.id === account));
	const ownerName = $derived(owners.find((u) => u.id === owner)?.name ?? 'its owner');
	const ready = $derived(!!target && !!owner && owner !== account && typed.trim() === target.name);

	async function convert() {
		if (!target || !ready) return;
		busy = true;
		try {
			const bot = await call(
				api.POST('/admin/users/{userId}/make-bot', {
					params: { path: { userId: target.id } },
					body: { ownerId: owner, confirmName: typed.trim() }
				})
			);
			toasts.show(`${bot.name} is a bot now, owned by ${bot.ownerName}`);
			onconverted();
		} catch (err) {
			showFailure(err);
		} finally {
			busy = false;
		}
	}
</script>

<Modal title="Turn an account into a bot" wide {onclose} onsubmit={convert}>
	<label class="field">
		<span>Account</span>
		<select bind:value={account} required>
			<option value="" disabled>Choose an account</option>
			{#each users as u (u.id)}<option value={u.id}>{u.name} ({u.email})</option>{/each}
		</select>
	</label>
	<label class="field">
		<span>Owner</span>
		<select bind:value={owner} required>
			<option value="" disabled>Choose who owns it</option>
			{#each owners.filter((u) => u.id !== account) as u (u.id)}<option value={u.id}
					>{u.name}</option
				>{/each}
		</select>
	</label>
	<div class="changes">
		<strong>What changes</strong>
		<ul>
			<li>
				Stays: its name, picture, workspaces and roles, every task, comment and change it made, and
				its own API tokens.
			</li>
			<li>
				Goes: its email address, passkeys, second step and the tokens apps were given. It's signed
				out everywhere and can never sign in.
			</li>
			<li>
				An admin or owner role becomes member. Its own Personal workspace goes to the owner, and
				must be empty first, trash included.
			</li>
			<li>It shows with a Bot badge from now on, and is listed in {ownerName}'s Bots.</li>
			<li>
				The person is emailed at the address they had, and each workspace's owners and admins are
				told.
			</li>
		</ul>
	</div>
	{#if target}
		<label class="field">
			<span id="{uid}-confirm">Type {target.name} to confirm</span>
			<input bind:value={typed} aria-labelledby="{uid}-confirm" autocomplete="off" />
		</label>
	{/if}
	<p>
		The owner must be an owner or admin of every shared workspace it is in, and it must own no bots
		of its own. Also from the server: <code
			>mila user make-bot &lt;email&gt; --owner &lt;email&gt;</code
		>
	</p>
	{#snippet foot()}
		<Button onclick={onclose}>Cancel</Button>
		<Button type="submit" variant="danger" disabled={busy || !ready}>Turn into a bot</Button>
	{/snippet}
</Modal>

<style>
	.field {
		display: grid;
		gap: var(--space-1);
	}
	.field > span {
		font-size: var(--text-sm);
		font-weight: 600;
		color: var(--text-secondary);
	}
	select,
	input {
		width: 100%;
		min-height: max(var(--tap-min), calc(34px * var(--control-scale)));
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-md);
		background: var(--surface-0);
	}
	.changes {
		padding: calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		font-size: var(--text-sm);
	}
	.changes ul {
		margin: var(--space-1) 0 0;
		padding-left: var(--space-5);
	}
</style>
