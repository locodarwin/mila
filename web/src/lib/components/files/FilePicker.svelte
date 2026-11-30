<script lang="ts">
	// Choosing files from Files for a task or a page, which links to them
	// and shows each one's newest version: the latest first, or by name.
	import { matches, pathTo } from '../../files';
	import { engine } from '../../sync/engine.svelte';
	import { linkFile } from '../../sync/files';
	import { toasts } from '../../toasts.svelte';
	import Button from '../Button.svelte';
	import FileBadge from './FileBadge.svelte';
	import Modal from './Modal.svelte';

	interface Props {
		ws: string;
		to: { kind: 'task' | 'page'; id: string };
		onclose: () => void;
	}

	let { ws, to, onclose }: Props = $props();
	const replica = $derived(engine.replica(ws));
	let words = $state('');
	let input = $state<HTMLInputElement>();
	$effect(() => input?.focus());
	let chosen = $state<string[]>([]);

	const there = $derived(new Set((replica?.linkedFiles(to.kind, to.id) ?? []).map((f) => f.id)));
	const files = $derived.by(() => {
		const r = replica;
		if (!r) return [];
		const all = r.allFiles().filter((f) => !there.has(f.id) && f.current);
		const found = words.trim()
			? all.filter((f) => matches(f.name, words))
			: all.sort((a, b) => ((a.current?.at ?? '') < (b.current?.at ?? '') ? 1 : -1));
		return found.slice(0, 40);
	});
	const where = (projectId: string | null, folderId: string | null) => {
		const top = projectId ? (replica?.project(projectId)?.name ?? 'Project') : 'Workspace Files';
		const up = replica ? pathTo(folderId, (id) => replica.folder(id)).map((f) => f.name) : [];
		return [top, ...up].join(' › ');
	};

	async function attach() {
		const picked = files.filter((f) => chosen.includes(f.id));
		if (!picked.length) return;
		const { done, undo } = engine.track(() =>
			engine.group(async () => {
				for (const f of picked) await linkFile(ws, to, f.id);
			})
		);
		await done;
		onclose();
		toasts.show(
			picked.length === 1 ? `Attached ${picked[0].name}` : `Attached ${picked.length} files`,
			{
				onundo: () => void undo()
			}
		);
	}
</script>

<Modal title="Attach from Files" wide {onclose} onsubmit={attach}>
	<p>It shows each file's newest version, and follows the file when it changes.</p>
	<label class="field">
		<span>Find a file</span>
		<input bind:this={input} type="search" bind:value={words} placeholder="Words in its name" />
	</label>
	{#if files.length}
		<fieldset class="list">
			<legend class="visually-hidden"
				>{words.trim() ? 'Files found' : 'Files changed lately'}</legend
			>
			{#each files as f (f.id)}
				<label class="item" class:on={chosen.includes(f.id)}>
					<input type="checkbox" value={f.id} bind:group={chosen} />
					<FileBadge name={f.name} mime={f.current?.mime} />
					<span class="name">{f.name}</span>
					<span class="where">{where(f.projectId, f.folderId)}</span>
				</label>
			{/each}
		</fieldset>
	{:else}
		<p>
			{words.trim() ? 'No file has those words in its name.' : 'There are no files to attach yet.'}
		</p>
	{/if}
	{#snippet foot()}
		<Button onclick={onclose}>Cancel</Button>
		<Button type="submit" variant="primary" disabled={!chosen.length}>Attach</Button>
	{/snippet}
</Modal>

<style>
	.field {
		display: grid;
		gap: var(--space-1);
	}
	.field span {
		color: var(--text-secondary);
		font-size: var(--text-sm);
		font-weight: 600;
	}
	.field input {
		min-height: max(var(--tap-min), 32px);
		padding: var(--space-1) var(--space-2);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-sm);
		background: var(--surface-0);
		color: var(--text-primary);
	}
	.list {
		display: grid;
		max-height: 45vh;
		margin: 0;
		padding: 0;
		overflow-y: auto;
		border: none;
	}
	.item {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		min-height: max(var(--tap-min), 36px);
		padding: 0 var(--space-2);
		border-radius: var(--radius-md);
		font-size: var(--text-sm);
		cursor: pointer;
	}
	.item:hover {
		background: var(--surface-2);
	}
	.item.on {
		background: var(--accent-soft);
	}
	.item input {
		accent-color: var(--accent);
	}
	.name {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.where {
		flex: none;
		max-width: 40%;
		overflow: hidden;
		color: var(--text-secondary);
		font-size: var(--text-xs);
		text-overflow: ellipsis;
		white-space: nowrap;
	}
</style>
