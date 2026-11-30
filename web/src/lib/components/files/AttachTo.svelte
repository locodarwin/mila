<script lang="ts">
	// Attaching files to a task or a wiki page, by link: found by words in
	// the title. The task or page then shows each file's newest version.
	import FileText from '@lucide/svelte/icons/file-text';
	import ListTodo from '@lucide/svelte/icons/list-todo';
	import { matches } from '../../files';
	import { engine } from '../../sync/engine.svelte';
	import type { StoredFile } from '../../sync/entities';
	import { linkFile } from '../../sync/files';
	import { toasts } from '../../toasts.svelte';
	import { pageTitle } from '../../wiki';
	import Button from '../Button.svelte';
	import Modal from './Modal.svelte';

	let { ws, files, onclose }: { ws: string; files: StoredFile[]; onclose: () => void } = $props();
	const uid = $props.id();
	const replica = $derived(engine.replica(ws));
	let words = $state('');
	let input = $state<HTMLInputElement>();
	$effect(() => input?.focus());

	interface Target {
		kind: 'task' | 'page';
		id: string;
		title: string;
		where: string;
	}

	const found = $derived.by((): Target[] => {
		const r = replica;
		if (!r || !words.trim()) return [];
		const where = (p: string | null) => (p ? (r.project(p)?.name ?? '') : '');
		const tasks = r
			.activeTasks()
			.filter((t) => !t.completedAt && matches(t.title, words))
			.slice(0, 30)
			.map((t): Target => ({
				kind: 'task',
				id: t.id,
				title: t.title,
				where: where(t.projectId) || 'Inbox'
			}));
		const pages = r
			.allPages()
			.filter((p) => !p.deletedAt && matches(pageTitle(ws, p, r.project(p.projectId ?? '')), words))
			.slice(0, 20)
			.map((p): Target => ({
				kind: 'page',
				id: p.id,
				title: pageTitle(ws, p, r.project(p.projectId ?? '')),
				where: where(p.projectId) ? `${where(p.projectId)} wiki` : 'Workspace Wiki'
			}));
		return [...tasks, ...pages];
	});
	let chosen = $state('');
	const target = $derived(found.find((t) => `${t.kind}:${t.id}` === chosen));
	const what = $derived(files.length === 1 ? files[0].name : `${files.length} files`);

	async function attach() {
		if (!target) return;
		// Said now: closing takes the files away from this dialog.
		const said = `Attached ${what} to ${target.title}`;
		const to = { kind: target.kind, id: target.id };
		const { done, undo } = engine.track(() =>
			engine.group(async () => {
				for (const f of files) await linkFile(ws, to, f.id);
			})
		);
		await done;
		onclose();
		toasts.show(said, { onundo: () => void undo() });
	}
</script>

<Modal title={`Attach ${what}`} wide {onclose} onsubmit={attach}>
	<p>The task or page shows the newest version, and follows the file when it changes.</p>
	<label class="field">
		<span>Find a task or page</span>
		<input bind:this={input} type="search" bind:value={words} placeholder="Words in its title" />
	</label>
	{#if words.trim()}
		{#if found.length}
			<fieldset class="list">
				<legend class="visually-hidden">Tasks and pages found</legend>
				{#each found as t (`${t.kind}:${t.id}`)}
					<label class="item" class:on={`${t.kind}:${t.id}` === chosen}>
						<input
							type="radio"
							name="{uid}-target"
							value={`${t.kind}:${t.id}`}
							bind:group={chosen}
						/>
						{#if t.kind === 'task'}<ListTodo size={15} aria-hidden="true" />{:else}<FileText
								size={15}
								aria-hidden="true"
							/>{/if}
						<span class="title">{t.title}</span>
						<span class="where">{t.kind === 'task' ? 'Task' : 'Page'} · {t.where}</span>
					</label>
				{/each}
			</fieldset>
		{:else}
			<p>No open task or page has those words in its title.</p>
		{/if}
	{/if}
	{#snippet foot()}
		<Button onclick={onclose}>Cancel</Button>
		<Button type="submit" variant="primary" disabled={!target}>Attach</Button>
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
		max-height: 40vh;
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
	.title {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.where {
		flex: none;
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
</style>
