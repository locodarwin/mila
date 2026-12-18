<script lang="ts">
	import { menu } from '../../contextMenu.svelte';
	import Paperclip from '@lucide/svelte/icons/paperclip';
	import X from '@lucide/svelte/icons/x';
	import { hasFile } from '../../fileCache';
	import { deleteAttachment } from '../../sync/data';
	import { engine } from '../../sync/engine.svelte';
	import type { Attachment, StoredFile } from '../../sync/entities';
	import { resolve } from '$app/paths';
	import FolderOpen from '@lucide/svelte/icons/folder-open';
	import { toasts } from '../../toasts.svelte';
	import { fileUrl, uploadFile } from '../../uploads';
	import CheckoutMark from '../files/CheckoutMark.svelte';

	let {
		ws,
		taskId,
		items,
		linked = []
	}: { ws: string; taskId: string; items: Attachment[]; linked?: StoredFile[] } = $props();
	let busy = $state(false);
	let picking = $state(false);

	/** Where a file in Files opens: its project's Files tab, or Workspace Files. */
	const openIn = (f: StoredFile) =>
		f.projectId
			? `${resolve('/(app)/projects/[id]', { id: f.projectId })}?tab=files&file=${f.id}`
			: `${resolve('/(app)/files')}?file=${f.id}`;
	async function unlink(f: StoredFile) {
		const { unlinkFile } = await import('../../sync/files');
		const { done, undo } = engine.track(() => unlinkFile(ws, { kind: 'task', id: taskId }, f.id));
		await done;
		toasts.show(`Took ${f.name} off this task`, { onundo: () => void undo() });
	}

	// Offline, a file opens only if this device has opened it before.
	// The browser knows at once; the engine, when a request or its socket fails.
	let online = $state(navigator.onLine);
	const away = $derived(!online || engine.state === 'offline');
	let held = $state.raw<Set<string> | null>(null);
	$effect(() => {
		held = null;
		if (!away) return;
		const ids = items.map((a) => a.id);
		let stale = false;
		void Promise.all(ids.map((id) => hasFile(fileUrl(ws, id)))).then((found) => {
			if (!stale) held = new Set(ids.filter((_, i) => found[i]));
		});
		return () => {
			stale = true;
		};
	});

	function size(n: number) {
		if (n < 1024) return `${n} B`;
		if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`;
		return `${(n / 1024 / 1024).toFixed(1)} MB`;
	}

	async function upload(e: Event & { currentTarget: HTMLInputElement }) {
		const file = e.currentTarget.files?.[0];
		e.currentTarget.value = '';
		if (!file) return;
		busy = true;
		try {
			await uploadFile(ws, { kind: 'task', id: taskId }, file);
		} catch (err) {
			toasts.error(err instanceof Error ? err.message : 'The upload failed.');
		} finally {
			busy = false;
		}
	}
</script>

<svelte:window ononline={() => (online = true)} onoffline={() => (online = false)} />

{#if linked.length}
	<ul aria-label="From Files">
		{#each linked as f (f.id)}
			<li>
				<FolderOpen size={14} />
				<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- openIn resolves -->
				<a href={openIn(f)} title={`Open ${f.name} in Files`}>{f.name}</a>
				<CheckoutMark {ws} file={f} />
				<span class="size">In Files</span>
				<button
					type="button"
					aria-label={`Take ${f.name} off this task`}
					onclick={() => void unlink(f)}
				>
					<X size={14} />
				</button>
			</li>
		{/each}
	</ul>
{/if}
{#if items.length}
	<ul aria-label="Attachments">
		{#each items as a (a.id)}
			<li use:menu={() => import('../../menus').then((m) => m.fileMenu(ws, a))}>
				<Paperclip size={14} />
				{#if held && !held.has(a.id)}
					<span class="away">{a.filename}</span>
					<span class="size">Needs a connection</span>
				{:else}
					<!-- eslint-disable svelte/no-navigation-without-resolve -- a file, not a page -->
					<a
						href={fileUrl(ws, a.id)}
						target="_blank"
						rel="noopener"
						onclick={(e) => {
							// A picture opens over the page; Ctrl, Shift or the middle
							// button still give it a tab of its own.
							if (!a.mime.startsWith('image/') || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey)
								return;
							e.preventDefault();
							const src = fileUrl(ws, a.id);
							void import('../../imagePeek').then((m) => m.peekImage(src, a.filename));
						}}>{a.filename}</a
					>
					<!-- eslint-enable svelte/no-navigation-without-resolve -->
					<span class="size">{size(a.size)}</span>
				{/if}
				<button
					type="button"
					aria-label={`Remove ${a.filename}`}
					onclick={() => void deleteAttachment(ws, a.id)}
				>
					<X size={14} />
				</button>
			</li>
		{/each}
	</ul>
{/if}
<div class="adds">
	<label class="upload" class:busy>
		<input type="file" class="visually-hidden" onchange={upload} disabled={busy} />
		<Paperclip size={14} />{busy ? 'Uploading…' : 'Add a file'}
	</label>
	<button type="button" class="upload" onclick={() => (picking = true)}
		><FolderOpen size={14} />From Files…</button
	>
</div>
{#if picking}
	{#await import('../files/FilePicker.svelte') then { default: FilePicker }}
		<FilePicker {ws} to={{ kind: 'task', id: taskId }} onclose={() => (picking = false)} />
	{/await}
{/if}

<style>
	ul {
		display: grid;
		gap: 2px;
		margin: 0 0 var(--space-2);
		padding: 0;
		list-style: none;
	}
	.away {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	li {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		color: var(--text-secondary);
	}
	a {
		flex: 1;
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
		font-size: var(--text-xs);
	}
	button {
		display: grid;
		place-items: center;
		width: 24px;
		height: 24px;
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
	.adds {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1);
	}
	.upload {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		padding: var(--space-1) var(--space-2);
		border-radius: var(--radius-md);
		color: var(--text-secondary);
		font-size: var(--text-sm);
		cursor: pointer;
	}
	.upload:hover {
		background: var(--surface-2);
		color: var(--text-primary);
	}
	button.upload {
		display: inline-flex;
		width: auto;
		height: auto;
		font: inherit;
		font-size: var(--text-sm);
	}
	button.upload:hover {
		color: var(--text-primary);
	}
	.upload:has(:focus-visible) {
		box-shadow: var(--focus-ring);
	}
	.busy {
		opacity: 0.6;
	}
	/* A phone: rows a finger can tell apart, in the type of Files' list. */
	@media (max-width: 720px) {
		ul {
			gap: 0;
		}
		li {
			min-height: 52px;
			gap: var(--space-3);
			border-bottom: var(--border-width) solid var(--border);
		}
		a,
		.away {
			font-size: var(--text-lg);
		}
		.size {
			flex: none;
			font-size: var(--text-sm);
		}
		.upload,
		button.upload {
			min-height: var(--touch-target);
			font-size: var(--text-md);
		}
	}
</style>
