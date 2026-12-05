<script lang="ts">
	// Insert an image's second source: the images in Files, the workspace's and,
	// for a task or page in a project, that project's, with their folders and a
	// search. It shows only what this person can see, as Files does. Picking one
	// hands it on; ImagePicker copies its version into the task's or page's own
	// files. Loaded only when this source is opened.
	import Folder from '@lucide/svelte/icons/folder';
	import { matches, versionUrl } from '../../files';
	import { canOrganize } from '../../roles';
	import { session } from '../../session.svelte';
	import { engine } from '../../sync/engine.svelte';
	import type { StoredFile } from '../../sync/entities';
	import { IMAGE_TYPES } from '../../uploads';

	interface Props {
		ws: string;
		/** The project of the task or page, whose Files come first; null for none. */
		projectId: string | null;
		busy?: boolean;
		onpick: (file: StoredFile) => void;
	}

	let { ws, projectId, busy = false, onpick }: Props = $props();
	const replica = $derived(engine.replica(ws));
	/** Workspace Files are the members'; a guest has only the project's. */
	const roots = $derived.by(() => {
		const out: { projectId: string | null; name: string }[] = [];
		if (projectId)
			out.push({ projectId, name: replica?.project(projectId)?.name ?? 'This project' });
		if (session.workspace && canOrganize(session.workspace.role))
			out.push({ projectId: null, name: 'Workspace Files' });
		return out;
	});
	let root = $state(0);
	let folderId = $state<string | null>(null);
	let words = $state('');
	const here = $derived(roots[root] ?? roots[0]);
	const isImage = (f: StoredFile) => !!f.current && IMAGE_TYPES.includes(f.current.mime);

	/** The folders from the top down to the one shown. */
	const path = $derived.by(() => {
		const out: { id: string; name: string }[] = [];
		for (let id = folderId; id;) {
			const f = replica?.folder(id);
			if (!f) break;
			out.unshift({ id: f.id, name: f.name });
			id = f.parentId;
		}
		return out;
	});
	const folders = $derived(
		here && !words.trim() ? (replica?.folders(here.projectId, folderId) ?? []) : []
	);
	const images = $derived.by(() => {
		const r = replica;
		if (!r || !here) return [];
		if (!words.trim()) return r.files(here.projectId, folderId).filter(isImage);
		const places = new Set(roots.map((p) => p.projectId));
		return r
			.allFiles()
			.filter((f) => places.has(f.projectId) && isImage(f) && matches(f.name, words))
			.sort((a, b) => a.name.localeCompare(b.name))
			.slice(0, 60);
	});

	function go(to: number) {
		root = to;
		folderId = null;
	}
</script>

{#if !roots.length}
	<p class="hint">There are no Files to choose from here.</p>
{:else}
	<div class="files">
		<label class="search">
			<span class="visually-hidden">Find an image in Files</span>
			<input type="search" bind:value={words} placeholder="Find an image by its name" />
		</label>
		{#if !words.trim()}
			<nav class="crumbs" aria-label="Where in Files">
				{#each roots as r, i (r.projectId ?? 'workspace')}
					<button
						type="button"
						class:here={i === root && !folderId}
						aria-current={i === root && !folderId ? 'location' : undefined}
						title={`Show the images in ${r.name}`}
						onclick={() => go(i)}>{r.name}</button
					>
				{/each}
				{#each path as f (f.id)}
					<span aria-hidden="true">›</span>
					<button
						type="button"
						class:here={f.id === folderId}
						aria-current={f.id === folderId ? 'location' : undefined}
						onclick={() => (folderId = f.id)}>{f.name}</button
					>
				{/each}
			</nav>
		{/if}
		{#if folders.length || images.length}
			<ul class="grid" aria-label={words.trim() ? 'Images found in Files' : 'Folders and images'}>
				{#each folders as f (f.id)}
					<li>
						<button
							type="button"
							class="folder"
							title={`Open the folder ${f.name}`}
							onclick={() => (folderId = f.id)}
						>
							<Folder size={28} aria-hidden="true" />
							<span>{f.name}</span>
						</button>
					</li>
				{/each}
				{#each images as f (f.id)}
					<li>
						<button
							type="button"
							disabled={busy}
							title={`Put ${f.name} in: a copy of it, as it is now`}
							onclick={() => onpick(f)}
						>
							<img src={versionUrl(ws, f.current!.id)} alt="" loading="lazy" draggable="false" />
							<span>{f.name}</span>
						</button>
					</li>
				{/each}
			</ul>
		{:else}
			<p class="hint">
				{words.trim() ? 'No image in Files has those words in its name.' : 'No images here.'}
			</p>
		{/if}
	</div>
{/if}

<style>
	.files {
		display: grid;
		gap: var(--space-2);
		margin-top: var(--space-3);
	}
	.search input {
		width: 100%;
		min-height: max(var(--tap-min), 32px);
		padding: calc(var(--space-1) - 1px) calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-sm);
		background: var(--surface-0);
		color: var(--text-primary);
	}
	.crumbs {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1);
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	.crumbs button {
		min-height: max(var(--tap-min), 28px);
		padding: 0 var(--space-1);
		border: none;
		border-radius: var(--radius-sm);
		background: none;
		color: var(--text-secondary);
		cursor: pointer;
	}
	.crumbs button:hover,
	.crumbs button.here {
		color: var(--text-primary);
	}
	.crumbs button.here {
		font-weight: 600;
	}
	.hint {
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(110px, 1fr));
		gap: var(--space-2);
		max-height: 40vh;
		margin: 0;
		padding: 0;
		overflow-y: auto;
		list-style: none;
	}
	.grid button {
		display: grid;
		gap: var(--space-1);
		width: 100%;
		padding: calc(var(--space-1) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		background: var(--surface-1);
		color: var(--text-primary);
		font-size: var(--text-xs);
		text-align: left;
		cursor: pointer;
	}
	.grid button:hover {
		border-color: var(--border-strong);
	}
	.grid button:disabled {
		cursor: progress;
		opacity: 0.6;
	}
	.grid img {
		width: 100%;
		aspect-ratio: 4 / 3;
		object-fit: cover;
		border-radius: var(--radius-sm);
		background: var(--surface-2);
	}
	.folder {
		justify-items: center;
		align-content: center;
		aspect-ratio: auto;
		color: var(--text-secondary);
	}
	.folder :global(svg) {
		margin: var(--space-3) 0;
	}
	.grid span {
		width: 100%;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		color: var(--text-primary);
	}
</style>
