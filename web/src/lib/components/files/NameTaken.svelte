<script lang="ts">
	// A file uploaded where one of its name is already: make it the new
	// version of that one, keep both, or skip it; and whether the answer
	// stands for the other files whose names are taken.
	import { formatDate } from '../../dates';
	import { freeName } from '../../files';
	import { uploads, type Answer, type Question } from '../../fileUploads.svelte';
	import { session } from '../../session.svelte';
	import { engine } from '../../sync/engine.svelte';
	import Button from '../Button.svelte';
	import Modal from './Modal.svelte';

	let { ws, question }: { ws: string; question: Question } = $props();
	const uid = $props.id();
	let choice = $state<Answer>('version');
	let always = $state(false);

	const existing = $derived(question.existing);
	const links = $derived(engine.replica(ws)?.fileLinks(existing.id).length ?? 0);
	const when = $derived(existing.current ? formatDate(new Date(existing.current.at)) : '');
	const who = $derived(
		existing.current?.uploadedBy ? session.nameOf(ws, existing.current.uploadedBy) : ''
	);
	const others = $derived(
		uploads.jobs.filter((j) => j.ws === ws && j.state === 'waiting').length > 0
	);
	const both = $derived(freeName(question.job.name, [existing.name]));
</script>

<Modal
	title={`${existing.name} is already here`}
	onclose={() => uploads.answer('cancel')}
	onsubmit={() => uploads.answer(choice, always)}
>
	<p>
		{#if who}It was changed by {who} on {when}{:else}It was changed on {when}{/if}{#if links}
			and is used in {links} {links === 1 ? 'place' : 'places'}{/if}.
	</p>
	<fieldset>
		<legend class="visually-hidden">What to do</legend>
		<label class="choice">
			<input type="radio" name="{uid}-what" value="version" bind:group={choice} />
			<span
				><strong>Make it the new version</strong>
				<span class="muted"
					>{links ? 'The tasks and pages show the new one; ' : ''}the old one stays under Versions.</span
				></span
			>
		</label>
		<label class="choice">
			<input type="radio" name="{uid}-what" value="both" bind:group={choice} />
			<span><strong>Keep both</strong> <span class="muted">Upload this one as {both}.</span></span>
		</label>
		<label class="choice">
			<input type="radio" name="{uid}-what" value="skip" bind:group={choice} />
			<span><strong>Skip it</strong></span>
		</label>
	</fieldset>
	{#if others}
		<label class="choice">
			<input type="checkbox" bind:checked={always} />
			<span>Do this for the other files with taken names</span>
		</label>
	{/if}
	{#snippet foot()}
		<Button onclick={() => uploads.answer('cancel')}>Cancel upload</Button>
		<Button type="submit" variant="primary">Go on</Button>
	{/snippet}
</Modal>

<style>
	fieldset {
		display: grid;
		gap: var(--space-2);
		margin: 0;
		padding: 0;
		border: none;
	}
	.choice {
		display: flex;
		align-items: flex-start;
		gap: var(--space-2);
		font-size: var(--text-sm);
		line-height: 1.45;
		cursor: pointer;
	}
	.choice input {
		width: 18px;
		height: 18px;
		margin: 2px 0 0;
		flex: none;
		accent-color: var(--accent);
	}
	.muted {
		color: var(--text-secondary);
	}
</style>
