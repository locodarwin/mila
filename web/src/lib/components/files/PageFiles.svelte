<script lang="ts">
	// The files from Files a wiki page links to, under it: each opens in
	// Files at its newest version, says who has it checked out, and can be
	// taken off the page unless the page is locked.
	import { resolve } from '$app/paths';
	import X from '@lucide/svelte/icons/x';
	import { sizeWords } from '../../files';
	import { engine } from '../../sync/engine.svelte';
	import type { StoredFile } from '../../sync/entities';
	import { unlinkFile } from '../../sync/files';
	import { toasts } from '../../toasts.svelte';
	import CheckoutMark from './CheckoutMark.svelte';
	import FileBadge from './FileBadge.svelte';

	let {
		ws,
		pageId,
		files,
		locked = false
	}: { ws: string; pageId: string; files: StoredFile[]; locked?: boolean } = $props();
	const uid = $props.id();

	const openIn = (f: StoredFile) =>
		f.projectId
			? `${resolve('/(app)/projects/[id]', { id: f.projectId })}?tab=files&file=${f.id}`
			: `${resolve('/(app)/files')}?file=${f.id}`;

	async function unlink(f: StoredFile) {
		const { done, undo } = engine.track(() => unlinkFile(ws, { kind: 'page', id: pageId }, f.id));
		await done;
		toasts.show(`Took ${f.name} off this page`, { onundo: () => void undo() });
	}
</script>

<section class="files" aria-labelledby="{uid}-title">
	<h3 id="{uid}-title">Files</h3>
	<ul>
		{#each files as f (f.id)}
			<li>
				<FileBadge name={f.name} mime={f.current?.mime} />
				<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- openIn resolves -->
				<a href={openIn(f)}>{f.name}</a>
				<CheckoutMark {ws} file={f} />
				{#if f.current}<span class="size">{sizeWords(f.current.size)}</span>{/if}
				{#if !locked}
					<button
						type="button"
						aria-label={`Take ${f.name} off this page`}
						onclick={() => void unlink(f)}><X size={14} /></button
					>
				{/if}
			</li>
		{/each}
	</ul>
</section>

<style>
	.files {
		display: grid;
		gap: var(--space-2);
		margin: var(--space-4) 0;
	}
	h3 {
		margin: 0;
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	ul {
		display: grid;
		gap: var(--space-1);
		margin: 0;
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		font-size: var(--text-sm);
	}
	a {
		min-width: 0;
		overflow: hidden;
		color: var(--text-primary);
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	a:hover {
		text-decoration: underline;
	}
	.size {
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
	button {
		display: grid;
		place-items: center;
		width: max(var(--tap-min), 24px);
		height: max(var(--tap-min), 24px);
		border: none;
		border-radius: var(--radius-sm);
		background: none;
		color: var(--text-muted);
		cursor: pointer;
	}
	button:hover {
		background: var(--surface-2);
		color: var(--danger);
	}
</style>
