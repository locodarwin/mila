<script lang="ts">
	// Making a bot: its name, the workspaces it joins (only those where the
	// person may add people) with a role each, and its first token if wanted.
	import { api, call, type Role, type Schemas } from '../../api/client';
	import { addableTo } from '../../botList';
	import { session } from '../../session.svelte';
	import { showFailure } from '../../signInAgain';
	import Button from '../Button.svelte';
	import Modal from '../files/Modal.svelte';

	interface Props {
		onmade: (made: Schemas['MadeBot']) => void;
		onclose: () => void;
	}

	let { onmade, onclose }: Props = $props();
	const uid = $props.id();

	const offered = $derived(addableTo(session.workspaces, { workspaces: [] }, session.local));
	let name = $state('');
	let picked = $state<Record<string, Role | undefined>>({});
	let token = $state(true);
	let access = $state<'read' | 'write'>('read');
	let busy = $state(false);

	const guests = $derived(offered.filter((w) => picked[w.id] === 'guest'));

	async function make() {
		if (!name.trim()) return;
		busy = true;
		try {
			const made = await call(
				api.POST('/bots', {
					body: {
						name,
						workspaces: offered
							.filter((w) => picked[w.id])
							.map((w) => ({ workspaceId: w.id, role: picked[w.id] as 'member' | 'guest' })),
						...(token ? { token: { canWrite: access === 'write' } } : {})
					}
				})
			);
			onmade(made);
		} catch (err) {
			showFailure(err);
		} finally {
			busy = false;
		}
	}
</script>

<Modal title="New bot" wide {onclose} onsubmit={make}>
	<label class="field">
		<span>Name</span>
		<!-- svelte-ignore a11y_autofocus -->
		<input bind:value={name} maxlength="100" required autofocus aria-describedby="{uid}-name" />
		<span class="note" id="{uid}-name"
			>Shown with a Bot badge wherever people see it. You can change it, and give it a picture, on
			its page.</span
		>
	</label>

	<fieldset>
		<legend>Workspaces</legend>
		<span class="note"
			>{session.local
				? 'Any of your workspaces, Personal too. It joins as a member.'
				: 'Only workspaces where you may add people. It joins with the role you pick.'}</span
		>
		{#each offered as w (w.id)}
			<div class="place">
				<label class="choice">
					<input
						type="checkbox"
						checked={!!picked[w.id]}
						onchange={(e) => (picked[w.id] = e.currentTarget.checked ? 'member' : undefined)}
					/>
					{w.name}
				</label>
				{#if picked[w.id] && session.local}
					<!-- No guests on this computer: nobody would share a project with it. -->
					<span class="note">As a member</span>
				{:else if picked[w.id]}
					<select
						aria-label={`Role in ${w.name}`}
						value={picked[w.id]}
						onchange={(e) => (picked[w.id] = e.currentTarget.value as Role)}
					>
						<option value="member">Member</option>
						<option value="guest">Guest</option>
					</select>
				{:else}
					<span class="note">Not added</span>
				{/if}
			</div>
		{:else}
			<span class="note"
				>You may add people to none of your workspaces, so it joins none yet. You can add it to a
				workspace later, where you're an owner or admin.</span
			>
		{/each}
		{#if guests.length}
			<span class="note"
				>As a guest, it sees only the projects shared with it. Share them from a project's Share.</span
			>
		{/if}
	</fieldset>

	<fieldset>
		<legend>Its first token</legend>
		<label class="choice"
			><input type="checkbox" bind:checked={token} /> Make a token now, shown once</label
		>
		{#if token}
			<div class="row">
				<label class="choice"
					><input type="radio" name="{uid}-access" value="read" bind:group={access} /> Read only</label
				>
				<label class="choice"
					><input type="radio" name="{uid}-access" value="write" bind:group={access} /> Read and write</label
				>
			</div>
			<span class="note"
				>It reaches all its workspaces and never expires. Choose fewer on its page.</span
			>
		{/if}
	</fieldset>

	{#snippet foot()}
		<Button onclick={onclose}>Cancel</Button>
		<Button type="submit" variant="primary" disabled={busy || !name.trim()}>Make bot</Button>
	{/snippet}
</Modal>

<style>
	.field {
		display: grid;
		gap: var(--space-1);
	}
	.field > span:first-child,
	legend {
		padding: 0;
		font-size: var(--text-sm);
		font-weight: 600;
		color: var(--text-secondary);
	}
	.field input {
		min-height: max(var(--tap-min), 32px);
		padding: calc(var(--space-1) - 1px) calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-sm);
		background: var(--surface-0);
	}
	fieldset {
		display: grid;
		gap: var(--space-1);
		margin: 0;
		padding: 0;
		border: none;
	}
	.note {
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
	.place,
	.row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
	}
	.row {
		justify-content: flex-start;
		gap: var(--space-4);
	}
	.choice {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		min-height: max(var(--tap-min), 28px);
		font-size: var(--text-sm);
	}
	select {
		height: max(var(--tap-min), calc(30px * var(--control-scale)));
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-md);
		background: var(--surface-0);
	}
</style>
