<script lang="ts">
	// Workspace Files' folders: the workspace's own, then Projects with a
	// folder per project and theirs. A folder opens its list; its arrow shows
	// or hides the folders inside. Under it, the room used, where a limit is
	// set. Guests see Projects alone, with the projects shared with them.
	// Each folder has its menu (menuOf), and takes folders and files dragged
	// onto it (Files works out the drag; drop says where it is now, and a
	// closed folder held under the pointer opens).
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import { untrack } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { menu, type MenuSource } from '../../contextMenu.svelte';
	import { pathTo, sizeWords } from '../../files';
	import { engine } from '../../sync/engine.svelte';
	import type { Usage } from '../../sync/files';
	import FolderIcon from './FolderIcon.svelte';

	interface Props {
		ws: string;
		/** The place open: a folder's ID, 'projects', 'p.<project>', or null for the top. */
		current: string | null;
		guest: boolean;
		usage: Usage | null;
		onpick: (param: string | null) => void;
		/** A folder's menu, by its place (as current names it). */
		menuOf?: (param: string | null) => MenuSource;
		/** What is dragged over: a folder's key ('top', 'projects', 'p.<project>' or its ID), and whether it can go there. */
		drop?: { key: string; ok: boolean } | null;
	}

	let { ws, current, guest, usage, onpick, menuOf, drop = null }: Props = $props();
	const replica = $derived(engine.replica(ws));

	interface Node {
		key: string;
		param: string | null;
		name: string;
		project: boolean;
		depth: number;
		/** The folders inside, worked out only when shown. */
		children: () => Node[];
	}

	const folderNodes = (projectId: string | null, folderId: string | null, depth: number): Node[] =>
		(replica?.folders(projectId, folderId) ?? []).map((f) => ({
			key: f.id,
			param: f.id,
			name: f.name,
			project: false,
			depth,
			children: () => folderNodes(f.projectId, f.id, depth + 1)
		}));

	const projectsNode = (depth: number): Node => ({
		key: 'projects',
		param: 'projects',
		name: 'Projects',
		project: true,
		depth,
		children: () =>
			(replica?.projects() ?? []).map((p) => ({
				key: `p.${p.id}`,
				param: `p.${p.id}`,
				name: p.name,
				project: true,
				depth: depth + 1,
				children: () => folderNodes(p.id, null, depth + 2)
			}))
	});

	const roots = $derived.by((): Node[] => {
		void replica;
		if (guest) return [projectsNode(0)];
		return [
			{
				key: 'top',
				param: null,
				name: 'Workspace Files',
				project: false,
				depth: 0,
				children: () => [...folderNodes(null, null, 1), projectsNode(1)]
			}
		];
	});

	const open = new SvelteSet<string>(['top', 'projects']);
	// The way to the place open stays open.
	$effect(() => {
		const r = replica;
		if (!r || !current) return;
		if (current === 'projects') return;
		const keys: string[] = [];
		if (current.startsWith('p.')) keys.push('projects');
		else {
			const f = r.folder(current);
			if (!f) return;
			if (f.projectId) keys.push('projects', `p.${f.projectId}`);
			for (const up of pathTo(f.parentId, (id) => r.folder(id))) keys.push(up.id);
		}
		untrack(() => {
			for (const k of keys) if (!open.has(k)) open.add(k);
		});
	});

	function flip(key: string) {
		if (open.has(key)) open.delete(key);
		else open.add(key);
	}

	// A closed folder held under a drag opens, so a drag can reach the folders in it.
	$effect(() => {
		const key = drop?.key;
		if (!key || open.has(key)) return;
		const t = setTimeout(() => open.add(key), 700);
		return () => clearTimeout(t);
	});

	const isCurrent = (n: Node) => (n.param ?? null) === (current ?? null);
	const percent = $derived(
		usage && usage.workspace_limit > 0
			? Math.min(100, Math.round((usage.used / usage.workspace_limit) * 100))
			: null
	);
</script>

{#snippet branch(nodes: Node[])}
	<ul>
		{#each nodes as n (n.key)}
			{@const kids = n.children()}
			<li>
				<div
					class="row"
					class:target={drop?.key === n.key && drop.ok}
					class:refused={drop?.key === n.key && !drop.ok}
					style:--depth={n.depth}
					data-drop={n.key}
					use:menu={menuOf?.(n.param) ?? (() => null)}
				>
					{#if kids.length}
						<button
							type="button"
							class="flip"
							class:open={open.has(n.key)}
							aria-expanded={open.has(n.key)}
							aria-label={`${open.has(n.key) ? 'Hide' : 'Show'} the folders in ${n.name}`}
							onclick={() => flip(n.key)}><ChevronRight size={14} /></button
						>
					{:else}
						<span class="flip" aria-hidden="true"></span>
					{/if}
					<button
						type="button"
						class="pick"
						aria-current={isCurrent(n) ? 'true' : undefined}
						onclick={() => onpick(n.param)}
					>
						<FolderIcon project={n.project && n.depth > 0} />
						<span class="name">{n.name}</span>
					</button>
				</div>
				{#if kids.length && open.has(n.key)}
					{@render branch(kids)}
				{/if}
			</li>
		{/each}
	</ul>
{/snippet}

<nav class="tree" aria-label="Folders">
	<h2 class="heading">Folders</h2>
	{@render branch(roots)}
	{#if usage && !guest}
		<div class="usage">
			{#if percent !== null}
				<div
					class="meter"
					role="meter"
					aria-label="Room used"
					aria-valuemin={0}
					aria-valuemax={100}
					aria-valuenow={percent}
				>
					<div class="fill" style:width="{percent}%"></div>
				</div>
				{sizeWords(usage.used)} used of {sizeWords(usage.workspace_limit)} for this workspace
			{:else}
				{sizeWords(usage.used)} in this workspace's files
			{/if}
		</div>
	{/if}
</nav>

<style>
	.tree {
		flex: 0 0 auto;
		width: clamp(200px, 22%, 280px);
		padding: var(--space-4) var(--space-2);
		overflow-y: auto;
	}
	.heading {
		margin: 0 var(--space-2) var(--space-2);
		color: var(--text-secondary);
		font-size: var(--text-xs);
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.row {
		display: flex;
		align-items: center;
		padding-left: calc(var(--depth) * 14px);
	}
	.row.target .pick {
		outline: 2px solid var(--accent);
		outline-offset: -2px;
		background: var(--accent-soft);
	}
	.row.refused .pick {
		cursor: not-allowed;
	}
	.flip {
		display: grid;
		flex: none;
		place-items: center;
		width: 24px;
		height: 24px;
		padding: 0;
		border: none;
		border-radius: var(--radius-sm);
		background: none;
		color: var(--text-muted);
		cursor: pointer;
	}
	button.flip:hover {
		background: var(--surface-2);
	}
	.flip :global(svg) {
		transition: transform var(--dur-micro) var(--ease);
	}
	.flip.open :global(svg) {
		transform: rotate(90deg);
	}
	.pick {
		display: flex;
		flex: 1;
		align-items: center;
		gap: var(--space-1);
		min-width: 0;
		min-height: max(var(--tap-min), calc(30px * var(--control-scale)));
		padding: 0 var(--space-2) 0 0;
		border: none;
		border-radius: var(--radius-md);
		background: none;
		color: var(--text-primary);
		font-size: var(--text-sm);
		text-align: left;
		cursor: pointer;
	}
	.pick :global(.folder) {
		min-width: 26px;
	}
	.pick:hover {
		background: var(--surface-2);
	}
	.pick[aria-current] {
		background: var(--accent-soft);
		font-weight: 600;
	}
	.name {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.usage {
		margin: var(--space-5) var(--space-2) 0;
		color: var(--text-secondary);
		font-size: var(--text-xs);
		line-height: 1.5;
	}
	.meter {
		height: 6px;
		margin-bottom: var(--space-1);
		overflow: hidden;
		border-radius: var(--radius-full);
		background: var(--surface-2);
	}
	.fill {
		height: 100%;
		background: var(--accent);
	}
	@media (max-width: 720px) {
		.tree {
			display: none;
		}
	}
</style>
