<script lang="ts">
	// The phone's Browse tab: what the sidebar holds on a wider screen. The
	// workspace's pages as tiles, then its saved views, projects and Trash.
	// What the person hid from the sidebar is left out here too.
	import { tick } from 'svelte';
	import { resolve } from '$app/paths';
	import Archive from '@lucide/svelte/icons/archive';
	import BookOpen from '@lucide/svelte/icons/book-open';
	import ChartColumn from '@lucide/svelte/icons/chart-column';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Clock from '@lucide/svelte/icons/clock';
	import FolderOpen from '@lucide/svelte/icons/folder-open';
	import Layers from '@lucide/svelte/icons/layers';
	import Plus from '@lucide/svelte/icons/plus';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import Users from '@lucide/svelte/icons/users';
	import { tilesFor } from '../browse';
	import { menu, projectActions, viewActions } from '../contextMenu.svelte';
	import { Growing } from '../growing.svelte';
	import { layout } from '../layout.svelte';
	import { collapse } from '../motion';
	import { preferences } from '../preferences.svelte';
	import { canEditViews, canOrganize, canUseTemplates } from '../roles';
	import { session } from '../session.svelte';
	import { engine } from '../sync/engine.svelte';
	import { toasts } from '../toasts.svelte';
	import ProjectIcon from './ProjectIcon.svelte';
	import { newView } from './ViewNav.svelte';

	// The style guide gives it a sample workspace and person.
	let { ws: sampleWs, me: sampleMe }: { ws?: string; me?: string } = $props();
	const ws = $derived(sampleWs ?? session.workspace?.id ?? '');
	const me = $derived(sampleMe ?? session.user?.id ?? '');
	const role = $derived(sampleWs ? 'owner' : (session.workspace?.role ?? 'guest'));
	const replica = $derived(engine.replica(ws));
	// Nothing is said to be missing before the first sync has brought it.
	const loaded = $derived(engine.hasCopy(ws));
	const views = $derived(replica?.views(me) ?? []);
	const projects = $derived(replica?.projects() ?? []);
	const archived = $derived(replica?.archivedProjects().length ?? 0);
	const hidden = $derived(preferences.current.sidebarHidden);
	const showing = (id: 'views' | 'projects') => !hidden.includes(id) && layout.listOpen(id);
	// Both lists grow as one, projects after views, from the end of the page:
	// however far a flick goes, no list is left cut short above it.
	const viewRows = $derived(showing('views') ? views.length : 0);
	const growing = new Growing(() => viewRows + (showing('projects') ? projects.length : 0));
	const tiles = $derived(tilesFor(hidden, role === 'guest'));

	const TILES = {
		wiki: { href: resolve('/(app)/wiki'), label: 'Wiki', icon: BookOpen },
		files: { href: resolve('/(app)/files'), label: 'Files', icon: FolderOpen },
		time: { href: resolve('/(app)/time'), label: 'Time', icon: Clock },
		reports: { href: resolve('/(app)/reports'), label: 'Reports', icon: ChartColumn }
	};
	const TYPES = {
		list: 'List',
		board: 'Board',
		calendar: 'Calendar',
		table: 'Table',
		timeline: 'Timeline',
		report: 'Report'
	};

	// The two dialogs, each loaded the first time it opens.
	let NewProjectSheet = $state.raw<typeof import('./NewProjectSheet.svelte').default>();
	let FromTemplate = $state.raw<typeof import('./templates/NewProject.svelte').default>();
	let naming = $state(false);
	let templates = $state(false);

	function openCount(projectId: string) {
		return replica?.tasks(projectId).filter((t) => t.completedAt === null).length ?? 0;
	}

	// A dialog that didn't load (offline, or after an update) says so, and the
	// button tries again.
	const failed = () =>
		toasts.error('Could not open New project. Check your connection and try again.');

	async function nameProject() {
		try {
			NewProjectSheet ??= (await import('./NewProjectSheet.svelte')).default;
			naming = true;
		} catch {
			failed();
		}
	}

	async function fromTemplate() {
		naming = false;
		// The sheet gives focus back first, so the template dialog can too.
		await tick();
		try {
			FromTemplate ??= (await import('./templates/NewProject.svelte')).default;
			templates = true;
		} catch {
			failed();
		}
	}
</script>

{#snippet heading(id: 'views' | 'projects', label: string, add: string, onadd: (() => void) | null)}
	{@const open = layout.listOpen(id)}
	<div class="heading">
		<h2>
			<button
				class="fold"
				type="button"
				title={`${open ? 'Hide' : 'Show'} ${id}`}
				aria-expanded={open}
				aria-controls={open ? `browse-${id}` : undefined}
				onclick={() => layout.setSidebarList(id, !open)}
			>
				<ChevronRight size={16} class={open ? 'turned' : undefined} />{label}
			</button>
		</h2>
		{#if onadd}
			<button class="icon" type="button" aria-label={add} onclick={onadd}><Plus size={20} /></button
			>
		{/if}
	</div>
{/snippet}

{#if tiles.length}
	<nav class="tiles" aria-label="Workspace">
		{#each tiles as id (id)}
			{@const tile = TILES[id]}
			<a href={tile.href}>
				<span class="chip {id}"><tile.icon size={20} /></span>
				<span class="name">{tile.label}</span>
			</a>
		{/each}
	</nav>
{/if}

{#if !hidden.includes('views')}
	<section>
		{@render heading(
			'views',
			'Views',
			'New view',
			canEditViews(role) ? () => newView(ws, me) : null
		)}
		{#if layout.listOpen('views')}
			<div id="browse-views" transition:collapse>
				{#if views.length}
					<ul aria-label="Saved views">
						{#each views.slice(0, growing.limit) as v (v.id)}
							<li>
								<a
									class="row"
									href={resolve('/(app)/views/[id]', { id: v.id })}
									use:menu={viewActions(ws, v.id)}
								>
									{#if v.ownerId}<Layers size={20} />{:else}<Users size={20} />{/if}
									<span class="name">{v.name}</span>
									<span class="meta">{TYPES[v.type]}</span>
								</a>
							</li>
						{/each}
					</ul>
				{:else if loaded}
					<p>No saved views yet</p>
				{/if}
			</div>
		{/if}
	</section>
{/if}

{#if !hidden.includes('projects')}
	<section>
		{@render heading('projects', 'Projects', 'New project', canOrganize(role) ? nameProject : null)}
		{#if layout.listOpen('projects')}
			<div id="browse-projects" transition:collapse>
				{#if projects.length}
					<ul aria-label="Projects">
						{#each projects.slice(0, Math.max(0, growing.limit - viewRows)) as p (p.id)}
							<li>
								<a
									class="row"
									href={resolve('/(app)/projects/[id]', { id: p.id })}
									use:menu={projectActions(ws, p.id)}
								>
									<ProjectIcon icon={p.icon} color={p.color} size={20} />
									<span class="name">{p.name}</span>
									<span class="meta tabular">{openCount(p.id)} open</span>
								</a>
							</li>
						{/each}
					</ul>
				{:else if loaded}
					<p>No projects yet</p>
				{/if}
				{#if archived}
					<a class="row" href={resolve('/(app)/projects')}>
						<Archive size={20} />
						<span class="name">Archived projects</span>
						<span class="meta tabular">{archived}</span>
					</a>
				{/if}
			</div>
		{/if}
	</section>
{/if}

<div use:growing.more aria-hidden="true"></div>
<a class="row trash" href={resolve('/(app)/trash')}>
	<Trash2 size={20} />
	<span class="name">Trash</span>
</a>

{#if naming && NewProjectSheet}
	<NewProjectSheet
		{ws}
		onclose={() => (naming = false)}
		ontemplate={canUseTemplates(role) ? fromTemplate : undefined}
	/>
{/if}
{#if FromTemplate}<FromTemplate bind:open={templates} {ws} />{/if}

<style>
	.tiles {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: var(--space-2);
		padding: var(--space-1) var(--space-4) var(--space-2);
	}
	/* A name with no room beside its icon (a narrow phone, large type) goes under it. */
	.tiles a {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1) var(--space-3);
		min-height: 56px;
		padding: var(--space-2) calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--surface-1);
		font-size: var(--text-lg);
		font-weight: 500;
	}
	.tiles a:hover,
	.row:hover {
		background: var(--row-hover-bg);
	}
	.chip {
		display: grid;
		flex: none;
		place-items: center;
		width: 36px;
		height: 36px;
		border-radius: var(--radius-md);
	}
	.wiki {
		background: var(--palette-blue-soft);
		color: var(--palette-blue);
	}
	.files {
		background: var(--palette-amber-soft);
		color: var(--palette-amber);
	}
	.time {
		background: var(--palette-green-soft);
		color: var(--palette-green);
	}
	.reports {
		background: var(--palette-purple-soft);
		color: var(--palette-purple);
	}
	.heading {
		display: flex;
		align-items: center;
		padding: var(--space-3) var(--space-1) 0 var(--space-2);
		border-bottom: var(--border-width) solid var(--border);
	}
	h2 {
		flex: 1;
		font-family: var(--font-ui);
		font-size: var(--text-md);
		font-weight: 600;
	}
	.fold {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		width: 100%;
		min-height: var(--touch-target);
		padding: 0 var(--space-2);
		border: none;
		border-radius: var(--radius-md);
		background: none;
		color: var(--text-secondary);
		font: inherit;
		cursor: pointer;
	}
	.fold :global(.turned) {
		transform: rotate(90deg);
	}
	.icon {
		display: grid;
		flex: none;
		place-items: center;
		width: var(--touch-target);
		height: var(--touch-target);
		padding: 0;
		border: none;
		border-radius: var(--radius-md);
		background: none;
		color: var(--text-secondary);
		cursor: pointer;
	}
	.fold:hover,
	.icon:hover {
		color: var(--text-primary);
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.row {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		min-height: 52px;
		padding: 0 var(--space-4);
		border-bottom: var(--border-width) solid var(--border);
		font-size: var(--text-lg);
	}
	.row > :global(svg) {
		flex: none;
		color: var(--text-secondary);
	}
	/* A long name ends in an ellipsis; the type or count beside it always shows. */
	.name {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.tiles .name {
		flex: 0 1 auto;
	}
	.meta {
		flex: none;
		color: var(--text-secondary);
		font-size: var(--text-md);
	}
	p {
		padding: var(--space-4);
		border-bottom: var(--border-width) solid var(--border);
		color: var(--text-secondary);
	}
	.trash {
		margin: var(--space-5) 0;
		border-top: var(--border-width) solid var(--border);
	}
</style>
