<script lang="ts">
	// Import and export, under This Mila: four ways in and out, each saying
	// where from and where to, and everything done lately. Each way chooses
	// its own workspaces; the one picked in Settings only starts them off.
	import { resolve } from '$app/paths';
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import { api, call, messageOf, type Schemas } from '#lib/api/client.js';
	import RecentList from '#lib/components/data/RecentList.svelte';
	import { session } from '#lib/session.svelte.js';
	import { settingsWorkspace } from '#lib/settingsWorkspace.svelte.js';
	import { toasts } from '#lib/toasts.svelte.js';

	let exports = $state<Schemas['Export'][]>([]);
	let imports = $state<Schemas['Import'][]>([]);
	let copies = $state<Schemas['Copy'][]>([]);

	// The workspace picked in Settings, as each page's first choice.
	const start = $derived(settingsWorkspace()?.id);
	const withStart = (href: string) => (start ? `${href}?workspace=${start}` : href);

	async function load() {
		[exports, imports, copies] = await Promise.all([
			call(api.GET('/me/exports')),
			call(api.GET('/me/imports')),
			call(api.GET('/me/copies'))
		]);
	}

	// What runs on the server is looked at again every few seconds while
	// any of it is on its way; a workspace an import or copy made then shows.
	const waiting = $derived(
		[...exports, ...imports, ...copies].some((x) => x.status === 'queued' || x.status === 'running')
	);
	$effect(() => {
		load().catch((err) => toasts.error(messageOf(err)));
	});
	$effect(() => {
		if (!waiting) return;
		const timer = setInterval(() => {
			const done = imports.filter((i) => i.status === 'ready').length;
			load()
				.then(() => {
					if (imports.filter((i) => i.status === 'ready').length > done)
						void session.loadWorkspaces();
				})
				.catch(() => {});
		}, 3000);
		return () => clearInterval(timer);
	});

	async function removeExport(id: string) {
		try {
			await call(api.DELETE('/exports/{exportId}', { params: { path: { exportId: id } } }));
			await load();
		} catch (err) {
			toasts.error(messageOf(err));
		}
	}

	const ways = $derived([
		{
			id: 'export',
			title: 'Export a workspace',
			from: "a workspace you're in",
			to: 'a file you download',
			text: 'As JSON to move it or keep a copy, CSV for a spreadsheet, or Markdown for Obsidian and other editors.',
			action: 'Export…',
			href: withStart(resolve('/(app)/settings/data/export'))
		},
		{
			id: 'import',
			title: 'Bring back a Mila export',
			from: 'a Mila export (.zip)',
			to: 'a new workspace of yours',
			text: 'A JSON export from this Mila or another, whole: wikis, attachments and history. A CSV export can come in too, as projects of a workspace you choose.',
			action: 'Choose the export…',
			href: withStart(resolve('/(app)/settings/data/import'))
		},
		{
			id: 'apps',
			title: 'From a spreadsheet or another app',
			from: 'a CSV file, GitHub Issues, ClickUp, Asana, Todoist, monday.com, Notion or Confluence',
			to: 'a workspace, and a project or wiki in it',
			text: 'Each app says what to export there, what comes in and what stays behind. You see a dry run before anything changes.',
			action: "Choose where it's from…",
			href: withStart(resolve('/(app)/settings/data/apps'))
		},
		{
			id: 'copy',
			title: 'Copy between your workspaces',
			from: 'projects or the Inbox of one workspace',
			to: 'another workspace of yours',
			text: 'Tasks with their subtasks, checklists, comments and files, without a file in between. For moving a project into Personal, say.',
			action: 'Copy…',
			href: withStart(resolve('/(app)/settings/data/copy'))
		}
	]);
</script>

<svelte:head><title>Import and export · Mila</title></svelte:head>

<section>
	<h2>Import and export</h2>
	<p class="hint">
		Move work into and out of this Mila. Each way says where it comes from and where it goes, and
		you choose both. The workspace picked in Settings doesn't matter here.
	</p>
</section>

<div class="ways">
	{#each ways as w (w.id)}
		<section class="card" aria-labelledby="way-{w.id}">
			<h3 id="way-{w.id}">{w.title}</h3>
			<p class="route">
				<span class="chip">From: {w.from}</span>
				<ArrowRight size={14} aria-hidden="true" />
				<span class="chip">To: {w.to}</span>
			</p>
			<p class="text">{w.text}</p>
			<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- resolved, with the starting workspace -->
			<a class="go" href={w.href}>{w.action}<span class="visually-hidden"> {w.title}</span></a>
		</section>
	{/each}
</div>

<section aria-labelledby="recent">
	<h2 id="recent">Recent</h2>
	<RecentList {exports} {imports} {copies} onremove={removeExport} />
	<p class="hint">Exports can be downloaded for 7 days. Imports and copies are listed for 30.</p>
</section>

<style>
	.ways {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
		gap: var(--space-4);
	}
	.card {
		align-content: start;
		padding: calc(var(--space-4) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--surface-1);
	}
	h3 {
		font-size: var(--text-md);
	}
	.route {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
		font-size: var(--text-sm);
	}
	.route :global(svg) {
		flex: none;
		color: var(--accent-text);
	}
	.chip {
		padding: 2px var(--space-2);
		border-radius: var(--radius-full);
		background: var(--accent-soft);
	}
	.text {
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	.go {
		justify-self: start;
		display: inline-flex;
		align-items: center;
		min-height: max(var(--tap-min), calc(32px * var(--control-scale)));
		padding: 0 var(--space-3);
		border-radius: var(--button-radius);
		background: var(--button-primary-bg);
		color: var(--button-primary-text);
		font-size: var(--text-sm);
		font-weight: 550;
	}
	.go:hover {
		background: var(--button-primary-hover);
	}
</style>
