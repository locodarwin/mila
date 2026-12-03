<script lang="ts">
	// Export a workspace: which one, and as what, each format saying what it
	// holds, whether it comes back into Mila, and what it's for.
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import FileDown from '@lucide/svelte/icons/file-down';
	import { untrack } from 'svelte';
	import { api, call, messageOf, type Schemas } from '#lib/api/client.js';
	import Button from '#lib/components/Button.svelte';
	import Crumb from '#lib/components/data/Crumb.svelte';
	import { session } from '#lib/session.svelte.js';
	import { startingWorkspace } from '#lib/settingsWorkspace.svelte.js';
	import { engine } from '#lib/sync/engine.svelte.js';
	import { toasts } from '#lib/toasts.svelte.js';

	type Format = Schemas['ExportFormat'];

	let ws = $state(untrack(() => startingWorkspace(session.workspaces)));
	let format = $state<Format>('json');
	let busy = $state(false);

	const name = $derived(session.workspaces.find((w) => w.id === ws)?.name ?? 'the workspace');
	const replica = $derived(engine.replica(ws));
	const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
	const counts = $derived(
		replica
			? `${count(replica.projects().length + replica.archivedProjects().length, 'project', 'projects')}, ${count(replica.allTasks().length, 'task', 'tasks')}, ${count(replica.allPages().filter((p) => p.parentId).length, 'wiki page', 'wiki pages')}, as this device has it.`
			: ''
	);

	const FORMATS: {
		value: Format;
		label: string;
		kind: string;
		holds: string;
		back: string;
		forWhat: string;
		summary: string;
	}[] = [
		{
			value: 'json',
			label: 'JSON',
			kind: '.zip',
			holds: 'Everything: tasks, comments, checklists, wikis, attachments and history.',
			back: 'Whole, as a new workspace, on this Mila or another (Bring back a Mila export).',
			forWhat: 'Moving a workspace to another Mila, or keeping a copy.',
			summary: 'a JSON export (.zip)'
		},
		{
			value: 'csv',
			label: 'CSV',
			kind: '.zip of spreadsheets',
			holds:
				'A spreadsheet per project and for the Inbox, a row per task: status, dates, priority, labels, subtasks, dependencies, estimates, notes, fields. Time logged has its own.',
			back: 'As projects of any workspace you choose. Comments, checklists, attachments and wikis are not in it.',
			forWhat: 'Excel, Google Sheets, other apps.',
			summary: 'a CSV export (.zip of spreadsheets)'
		},
		{
			value: 'markdown',
			label: 'Markdown',
			kind: '.zip of folders',
			holds:
				'A folder per project and for the Inbox, a file per task and per wiki page, linked to each other.',
			back: 'No. Export as JSON for that.',
			forWhat: 'Obsidian or any editor.',
			summary: 'a Markdown export (.zip of folders)'
		}
	];
	const chosen = $derived(FORMATS.find((f) => f.value === format)!);

	async function start() {
		busy = true;
		try {
			await call(
				api.POST('/workspaces/{workspaceId}/exports', {
					params: { path: { workspaceId: ws } },
					body: { format }
				})
			);
			toasts.show("Export started. It's under Recent, and you'll be told when it's ready.");
			await goto(resolve('/(app)/settings/data'));
		} catch (err) {
			toasts.error(messageOf(err));
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Export a workspace · Mila</title></svelte:head>

<Crumb here="Export" />

<section>
	<h2>Export a workspace</h2>
	<p class="hint">
		A copy of a workspace as you see it, made in the background. You get a notification when it's
		ready, and can download it for 7 days.
	</p>
</section>

<section class="half card" aria-labelledby="export-from">
	<h3 id="export-from" class="lbl">From</h3>
	<label class="field">
		<span>Workspace<span class="visually-hidden"> to export</span></span>
		<select bind:value={ws} disabled={busy}>
			{#each session.workspaces as w (w.id)}<option value={w.id}>{w.name}</option>{/each}
		</select>
	</label>
	{#if counts}<p class="hint">{counts}</p>{/if}
</section>

<section class="half card" aria-labelledby="export-to">
	<h3 id="export-to" class="lbl">To a file, as</h3>
	<fieldset>
		<legend class="visually-hidden">Format</legend>
		{#each FORMATS as f (f.value)}
			<label class="format" class:on={format === f.value}>
				<input type="radio" name="format" value={f.value} bind:group={format} />
				<span>
					<strong>{f.label}</strong> <span class="kind">{f.kind}</span>
					<dl>
						<dt>Holds</dt>
						<dd>{f.holds}</dd>
						<dt>Back into Mila</dt>
						<dd>{f.back}</dd>
						<dt>For</dt>
						<dd>{f.forWhat}</dd>
					</dl>
				</span>
			</label>
		{/each}
	</fieldset>
</section>

<section>
	<div class="go">
		<p>
			<strong>{name}</strong>
			<ArrowRight size={14} aria-hidden="true" />
			{chosen.summary} to download
		</p>
		<Button variant="primary" onclick={start} disabled={busy || !ws}
			><FileDown size={16} />Export {name}</Button
		>
	</div>
	<p class="hint">
		Three exports can be on the way at once, and you keep up to 10. They are listed under Recent on
		Import and export.
	</p>
</section>

<style>
	.card {
		align-content: start;
		padding: calc(var(--space-4) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--surface-1);
	}
	.lbl {
		font-size: var(--text-xs);
		font-weight: 700;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		color: var(--text-secondary);
	}
	.field {
		display: grid;
		gap: var(--space-1);
		font-size: var(--text-sm);
	}
	.field > span {
		font-size: var(--text-xs);
		font-weight: 600;
		color: var(--text-secondary);
	}
	.field select {
		max-width: 24rem;
		height: max(var(--tap-min), calc(34px * var(--control-scale)));
		padding: 0 calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--input-border);
		border-radius: var(--input-radius);
		background: var(--input-bg);
		color: var(--input-text);
	}
	fieldset {
		display: grid;
		gap: var(--space-2);
		margin: 0;
		padding: 0;
		border: none;
	}
	.format {
		display: flex;
		align-items: flex-start;
		gap: var(--space-2);
		padding: calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		font-size: var(--text-sm);
		cursor: pointer;
	}
	.format.on {
		border-color: var(--accent);
		background: var(--accent-soft);
	}
	.format input {
		flex: none;
		width: max(var(--tap-min), 16px);
		height: max(var(--tap-min), 16px);
		margin: 2px 0 0;
	}
	.kind {
		color: var(--text-secondary);
	}
	dl {
		display: grid;
		grid-template-columns: max-content 1fr;
		gap: var(--space-1) var(--space-3);
		margin: var(--space-2) 0 0;
	}
	dt {
		color: var(--text-secondary);
		font-weight: 600;
	}
	dd {
		margin: 0;
	}
	.go {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-3);
		padding: calc(var(--space-3) - 1px) calc(var(--space-4) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		font-size: var(--text-sm);
	}
	.go :global(svg) {
		flex: none;
		vertical-align: -2px;
	}
</style>
