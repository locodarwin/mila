<script lang="ts">
	// The comments on a wiki page, beside it or over its
	// edge, or in a sheet on a phone: the threads on the page as a whole first,
	// then the open threads in the order they come in the page, those whose
	// words are gone after them, and the resolved below. A comment is Markdown,
	// as a task's is (docs/comments.ts). Loaded when the Comments tab or a
	// thread first shows.
	import MessageSquarePlus from '@lucide/svelte/icons/message-square-plus';
	import { tick } from 'svelte';
	import { DRAFT, type CommentPins } from '../../docs/commentPins.svelte';
	import { label } from '../../keys/chord';
	import { keymap } from '../../keys/keymap.svelte';
	import { session } from '../../session.svelte';
	import { engine } from '../../sync/engine.svelte';
	import type { PageComment } from '../../sync/entities';
	import { startThread } from '../../sync/pageComments';
	import Button from '../Button.svelte';
	import Kbd from '../Kbd.svelte';
	import CommentEditor from '../task/CommentEditor.svelte';
	import { referenceSection, referenceSource, referenceTitle } from '../task/commentSources';
	import PageThread from './PageThread.svelte';

	interface Props {
		ws: string;
		pageId: string;
		projectId: string | null;
		pins: CommentPins;
		/** The page is locked: its comments are read, and none is added or changed. */
		locked?: boolean;
	}

	let { ws, pageId, projectId, pins, locked = false }: Props = $props();

	const replica = $derived(engine.replica(ws));
	const me = $derived(session.user?.id ?? '');
	const people = $derived(session.mentionable(ws, projectId));
	const references = $derived(referenceSource(ws));
	const titleOf = $derived(referenceTitle(ws));
	const sectionOf = $derived(referenceSection(ws));

	const byThread = $derived.by(() => {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- made afresh by each derivation
		const out = new Map<string, PageComment[]>();
		for (const c of replica?.pageComments(pageId) ?? []) {
			const list = out.get(c.threadId);
			if (list) list.push(c);
			else out.set(c.threadId, [c]);
		}
		return out;
	});
	// A thread whose comments have all been deleted is no longer shown.
	const threads = $derived((replica?.pageThreads(pageId) ?? []).filter((t) => byThread.has(t.id)));
	const open = $derived.by(() => {
		const place = new Map(pins.order.map((id, i) => [id, i]));
		// Threads on the whole page come first, oldest first; then the page's order.
		const at = (t: { id: string; quote: string }) =>
			t.quote ? (place.get(t.id) ?? Infinity) : -Infinity;
		return threads.filter((t) => !t.resolvedAt).sort((a, b) => at(a) - at(b));
	});
	const resolved = $derived(threads.filter((t) => t.resolvedAt));

	async function pick(id: string) {
		pins.active = id;
		pins.reveal?.(id);
	}

	// A thread picked elsewhere (its highlight, a notification) comes into view here.
	let list = $state<HTMLElement>();
	$effect(() => {
		const id = pins.active;
		if (!id) return;
		void tick().then(() => {
			list
				?.querySelector(`[data-thread-card="${CSS.escape(id)}"]`)
				?.scrollIntoView({ block: 'nearest' });
		});
	});

	// The first comment of a thread being begun, on the words picked or the page.
	let box = $state<CommentEditor>();
	let empty = $state(true);
	const drafting = $derived(!locked && (!!pins.draft || pins.whole));
	// What opened the box (the words, Comment on the page), for focus to go back to.
	let opener: Element | null = null;
	$effect.pre(() => {
		if (drafting) opener = document.activeElement;
	});
	function clear() {
		box?.clear();
		pins.draft = null;
		pins.whole = false;
		if (pins.active === DRAFT) pins.active = null;
	}
	/** The comment dropped: back to what opened the box, or the button that starts one. */
	async function drop() {
		const back = opener;
		clear();
		await tick();
		const usable = back instanceof HTMLElement && back !== document.body && back.isConnected;
		if (usable) back.focus();
		// Gone, or out of reach (behind a phone's sheet): the button that starts one.
		if (!usable || document.activeElement !== back)
			list?.querySelector<HTMLElement>('.start button')?.focus();
	}
	async function send(e?: Event) {
		e?.preventDefault();
		const pin = pins.draft ?? (pins.whole ? { anchor: '', quote: '' } : null);
		const text = box?.markdown() ?? '';
		if (!pin || !text.trim() || !me) return;
		clear();
		const id = await startThread(ws, pageId, me, pin, text);
		pins.active = id;
		// On to the new thread, as a task's comment stays by its box.
		await tick();
		list
			?.querySelector<HTMLElement>(`[data-thread-card="${CSS.escape(id)}"] button.quote`)
			?.focus();
	}
</script>

<div class="comments" bind:this={list}>
	{#if drafting}
		{#key pins.draft?.anchor ?? 'page'}
			<form class="new" aria-label="New comment" onsubmit={send}>
				{#if pins.draft}
					<p class="quote">{pins.draft.quote}</p>
				{:else}
					<p class="quote whole">On the whole page</p>
				{/if}
				<CommentEditor
					bind:this={box}
					bind:empty
					{ws}
					target={{ kind: 'page', id: pageId }}
					label={pins.draft ? 'Your comment on the selected words' : 'Your comment on the page'}
					placeholder="Write a comment. @ mentions someone, / adds a list or refers to a task or page"
					{people}
					{references}
					{titleOf}
					{sectionOf}
					autofocus
					onsend={() => void send()}
					onescape={() => void drop()}
				/>
				<div class="actions">
					<Button
						title="Post your comment"
						type="submit"
						size="sm"
						variant="primary"
						disabled={empty}>Comment</Button
					>
					<Button title="Drop this comment" size="sm" variant="ghost" onclick={() => void drop()}
						>Cancel</Button
					>
					<span class="hint">{label('Mod+Enter', keymap.apple)} to send</span>
				</div>
			</form>
		{/key}
	{:else if locked}
		<p class="empty">This page is locked, so it takes no comments until it is unlocked.</p>
	{:else}
		<div class="start">
			<Button
				title="Start a thread about the whole page, with no words picked"
				size="sm"
				onclick={() => pins.beginWhole()}><MessageSquarePlus size={14} />Comment on the page</Button
			>
		</div>
	{/if}
	{#if !open.length && !drafting && !locked}
		<p class="empty">
			Nothing to discuss yet. Select some words in the page and choose Comment, or press <Kbd
				command="doc.comment"
			/>.
		</p>
	{/if}
	{#each open as t (t.id)}
		<PageThread
			{ws}
			thread={t}
			comments={byThread.get(t.id) ?? []}
			{people}
			active={pins.active === t.id}
			gone={!!t.quote && pins.ready && pins.gone.has(t.id)}
			{locked}
			onpick={pick}
		/>
	{/each}
	{#if resolved.length}
		<h2>Resolved</h2>
		{#each resolved as t (t.id)}
			<PageThread
				{ws}
				thread={t}
				comments={byThread.get(t.id) ?? []}
				{people}
				active={pins.active === t.id}
				gone={false}
				{locked}
				onpick={pick}
			/>
		{/each}
	{/if}
</div>

<style>
	.comments {
		display: grid;
		gap: var(--space-2);
		min-width: 0;
	}
	.new {
		display: grid;
		gap: var(--space-2);
		min-width: 0;
		padding: calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--accent);
		border-radius: var(--radius-md);
		background: var(--surface-0);
	}
	.quote {
		padding-left: var(--space-2);
		border-left: 2px solid var(--border-strong);
		color: var(--text-secondary);
		font-size: var(--text-xs);
		white-space: pre-wrap;
		overflow-wrap: anywhere;
		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 3;
		line-clamp: 3;
		overflow: hidden;
	}
	.quote.whole {
		font-style: italic;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
	}
	.hint {
		margin-left: auto;
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
	.start {
		display: flex;
	}
	.empty {
		padding: var(--space-2);
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	/* A phone has no keys to send with. */
	@media (max-width: 720px) {
		.hint {
			display: none;
		}
	}
	h2 {
		margin-top: var(--space-2);
		padding: 0 var(--space-1);
		color: var(--text-secondary);
		font-size: var(--text-xs);
		font-weight: 600;
	}
</style>
