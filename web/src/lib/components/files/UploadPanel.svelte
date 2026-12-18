<script lang="ts">
	// The uploads under way, in a corner: each file's name and how far it
	// has gone, or what stopped it. A file whose name is taken asks what to
	// do with it (NameTaken). Hide folds it away until the next upload. On a
	// phone it spans the bottom, over the tabs' place when they are away.
	import { uploads } from '../../fileUploads.svelte';
	import { phoneChrome } from '../../ui.svelte';
	import Button from '../Button.svelte';
	import NameTaken from './NameTaken.svelte';

	let { ws }: { ws: string } = $props();
	const mine = $derived(uploads.jobs.filter((j) => j.ws === ws));
	const done = $derived(mine.filter((j) => j.state === 'done').length);
	const going = $derived(mine.filter((j) => j.state === 'waiting' || j.state === 'sending').length);
	const heading = $derived(
		going
			? `Uploading ${done + 1} of ${mine.filter((j) => j.state !== 'skipped' && j.state !== 'failed').length}`
			: `${done} ${done === 1 ? 'file' : 'files'} uploaded`
	);
	const pathOf = (j: (typeof mine)[number]) => [...j.dirs, j.name].join('/');
</script>

{#if mine.length && !uploads.hidden}
	<section class="uploads" class:whole={phoneChrome.immersive} aria-label="Uploads">
		<div class="top">
			<strong aria-live="polite">{heading}</strong>
			<span class="buttons">
				{#if going}
					<Button size="sm" variant="ghost" onclick={() => uploads.cancel()}>Stop</Button>
				{:else}
					<Button size="sm" variant="ghost" onclick={() => uploads.clear()}>Clear</Button>
				{/if}
				<Button size="sm" onclick={() => (uploads.hidden = true)}>Hide</Button>
			</span>
		</div>
		<ul>
			{#each mine.slice(-50) as j (j.id)}
				<li>
					<div class="line">
						<span class="name">{pathOf(j)}</span>
						<span
							class="state"
							class:taken={j.state === 'taken'}
							class:failed={j.state === 'failed'}
						>
							{#if j.state === 'sending'}{Math.round(
									j.progress * 100
								)}%{:else if j.state === 'waiting'}Waiting{:else}{j.message}{/if}
						</span>
					</div>
					{#if j.state === 'sending' || j.state === 'done'}
						<div
							class="bar"
							role="progressbar"
							aria-label={`${pathOf(j)} uploaded`}
							aria-valuemin={0}
							aria-valuemax={100}
							aria-valuenow={j.state === 'done' ? 100 : Math.round(j.progress * 100)}
						>
							<div class="fill" style:width="{j.state === 'done' ? 100 : j.progress * 100}%"></div>
						</div>
					{/if}
				</li>
			{/each}
		</ul>
	</section>
{/if}

{#if uploads.question && uploads.question.job.ws === ws}
	<NameTaken {ws} question={uploads.question} />
{/if}

<style>
	.uploads {
		position: fixed;
		right: var(--space-5);
		bottom: calc(var(--space-5) + var(--tabbar-height, 0px));
		z-index: 20;
		width: min(360px, calc(100vw - 32px));
		max-height: min(420px, 60vh);
		overflow: auto;
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--dialog-bg);
		box-shadow: var(--shadow-lg);
	}
	.top {
		position: sticky;
		top: 0;
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
		padding: var(--space-2) var(--space-3) calc(var(--space-2) - 1px);
		border-bottom: var(--border-width) solid var(--border);
		background: var(--dialog-bg);
		font-size: var(--text-sm);
	}
	.buttons {
		display: flex;
		gap: var(--space-1);
	}
	ul {
		display: grid;
		gap: var(--space-2);
		margin: 0;
		padding: var(--space-2) var(--space-3) var(--space-3);
		list-style: none;
	}
	.line {
		display: flex;
		justify-content: space-between;
		gap: var(--space-2);
		font-size: var(--text-sm);
	}
	.name {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.state {
		flex: none;
		color: var(--text-secondary);
	}
	.taken {
		color: var(--palette-amber);
	}
	.failed {
		color: var(--danger);
	}
	.bar {
		height: 4px;
		margin-top: 4px;
		overflow: hidden;
		border-radius: var(--radius-full);
		background: var(--surface-2);
	}
	.fill {
		height: 100%;
		background: var(--accent);
	}
	@media (max-width: 720px) {
		.uploads {
			right: var(--space-2);
			bottom: calc(var(--tabbar-height) + var(--space-2) + env(safe-area-inset-bottom));
			left: var(--space-2);
			z-index: 35;
			width: auto;
			max-height: min(220px, 35vh);
		}
		.uploads.whole {
			bottom: calc(var(--space-2) + env(safe-area-inset-bottom));
		}
		.top {
			padding: var(--space-1) var(--space-2) calc(var(--space-1) - 1px) var(--space-3);
		}
	}
</style>
