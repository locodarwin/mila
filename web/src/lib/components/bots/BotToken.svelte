<script lang="ts">
	// A new token for a bot: what it may do, the bot's workspaces it reaches,
	// and when it ends. Its secret is shown once, by the page.
	import { api, call, type Schemas } from '../../api/client';
	import { showFailure } from '../../signInAgain';
	import Button from '../Button.svelte';
	import TokenReach from '../api/TokenReach.svelte';
	import Modal from '../files/Modal.svelte';

	interface Props {
		bot: Schemas['Bot'];
		workspaces: { id: string; name: string }[];
		onmade: (name: string, secret: string) => void;
		onclose: () => void;
	}

	let { bot, workspaces, onmade, onclose }: Props = $props();
	const uid = $props.id();
	let name = $state('');
	let access = $state<'read' | 'write'>('read');
	let reach = $state<string[] | null>(null);
	let days = $state('never');
	let busy = $state(false);

	async function make() {
		if (!name.trim() || (reach !== null && !reach.length)) return;
		busy = true;
		try {
			const made = await call(
				api.POST('/bots/{botId}/tokens', {
					params: { path: { botId: bot.id } },
					body: {
						name,
						canWrite: access === 'write',
						...(reach === null ? {} : { workspaceIds: reach }),
						...(days === 'never' ? {} : { expiresInDays: Number(days) })
					}
				})
			);
			onmade(made.token.name, made.secret);
		} catch (err) {
			showFailure(err);
		} finally {
			busy = false;
		}
	}
</script>

<Modal title={`New token for ${bot.name}`} {onclose} onsubmit={make}>
	<label class="field">
		<span>Name</span>
		<!-- svelte-ignore a11y_autofocus -->
		<input bind:value={name} maxlength="80" required autofocus placeholder="Where it runs" />
	</label>
	<fieldset class="field">
		<legend>What it can do</legend>
		<label class="choice"
			><input type="radio" name="{uid}-access" value="read" bind:group={access} /> Read only</label
		>
		<label class="choice"
			><input type="radio" name="{uid}-access" value="write" bind:group={access} /> Read and write</label
		>
	</fieldset>
	<TokenReach bind:value={reach} {workspaces} whose="its" legend="Where" />
	<label class="field">
		<span>Expires</span>
		<select bind:value={days}>
			<option value="30">In 30 days</option>
			<option value="90">In 90 days</option>
			<option value="365">In a year</option>
			<option value="never">Never</option>
		</select>
	</label>
	<p>It acts as {bot.name}. Making it asks for a recent sign-in and goes in your security log.</p>
	{#snippet foot()}
		<Button onclick={onclose}>Cancel</Button>
		<Button
			type="submit"
			variant="primary"
			disabled={busy || !name.trim() || (reach !== null && !reach.length)}>Make a token</Button
		>
	{/snippet}
</Modal>

<style>
	.field {
		display: grid;
		gap: var(--space-1);
		margin: 0;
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
	.choice {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		min-height: max(var(--tap-min), 28px);
	}
	input:not([type='radio']),
	select {
		width: 100%;
		min-height: max(var(--tap-min), calc(34px * var(--control-scale)));
		padding: 0 calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-md);
		background: var(--surface-0);
	}
</style>
