<script lang="ts">
	import { menu } from '../../contextMenu.svelte';
	import { session } from '../../session.svelte';
	import { engine } from '../../sync/engine.svelte';
	import { addComment, deleteComment, editComment } from '../../sync/data';
	import { canDeleteOthersComments } from '../../roles';
	import { toasts } from '../../toasts.svelte';
	import type { Comment } from '../../sync/entities';
	import { relative } from '../../time';
	import { label } from '../../keys/chord';
	import { keymap } from '../../keys/keymap.svelte';
	import Button from '../Button.svelte';
	import Avatar from './Avatar.svelte';
	import BotBadge from '../BotBadge.svelte';
	import { imageShows, referenceSection, referenceSource, referenceTitle } from './commentSources';
	import CommentEditor from './CommentEditor.svelte';
	import CommentText from './CommentText.svelte';

	// A comment is Markdown (docs/comments.ts): written in the notes' editor,
	// with its formatting bar, and drawn as the notes are.
	let { ws, taskId, items }: { ws: string; taskId: string; items: Comment[] } = $props();
	let box = $state<CommentEditor>();
	let empty = $state(true);
	let editing = $state<string | null>(null);
	let draftBox = $state<CommentEditor>();
	const me = $derived(session.user?.id ?? '');
	const replica = $derived(engine.replica(ws));
	// Who can be mentioned: everyone else who can reach this task. The server
	// checks again before telling anyone.
	const people = $derived(session.mentionable(ws, replica?.task(taskId)?.projectId ?? null));

	const references = $derived(referenceSource(ws, taskId));
	const titleOf = $derived(referenceTitle(ws));

	const sectionOf = $derived(referenceSection(ws));
	const images = $derived(imageShows(ws, { kind: 'task', id: taskId }));

	function post(e?: Event) {
		e?.preventDefault();
		const body = box?.markdown() ?? '';
		if (!body.trim() || !me) return;
		void addComment(ws, taskId, me, body);
		box?.clear();
	}

	function edit(c: Comment) {
		editing = c.id;
	}

	// Saving what was not changed writes nothing, so the comment is not marked edited.
	function save(c: Comment) {
		if (draftBox && !draftBox.unchanged(c.body)) {
			const next = draftBox.markdown();
			if (next.trim() && next !== c.body) void editComment(ws, c.id, next);
		}
		editing = null;
	}

	// An admin taking down what someone else wrote, with a way back.
	function removeOthers(id: string) {
		const { undo } = engine.track(() => deleteComment(ws, id));
		toasts.show('Comment deleted', { onundo: () => void undo() });
	}
</script>

<ul aria-label="Comments">
	{#each items as c (c.id)}
		{@const author = session.personOf(ws, c.authorId)}
		<li
			use:menu={() =>
				import('../../menus').then((m) =>
					m.commentMenu(
						ws,
						taskId,
						c,
						() => edit(c),
						() => removeOthers(c.id)
					)
				)}
		>
			<Avatar name={author.name} src={author.avatar} size={26} />
			<div class="bubble">
				<p class="meta">
					<strong>{author.name}</strong>{#if author.bot}<BotBadge owner={author.owner} />{/if}
					<span>{relative(c.createdAt)}{c.editedAt ? ' · edited' : ''}</span>
				</p>
				{#if editing === c.id}
					<CommentEditor
						bind:this={draftBox}
						{ws}
						target={{ kind: 'task', id: taskId }}
						initial={c.body}
						label="Edit comment"
						{people}
						{references}
						{titleOf}
						{sectionOf}
						autofocus
						onsend={() => save(c)}
					/>
					<div class="actions">
						<Button
							title="Save your changes to this comment"
							size="sm"
							variant="primary"
							onclick={() => save(c)}>Save</Button
						>
						<Button
							title="Discard your changes to this comment"
							size="sm"
							variant="ghost"
							onclick={() => (editing = null)}>Cancel</Button
						>
					</div>
				{:else}
					<CommentText
						body={c.body}
						nameOf={(id) => session.memberName(ws, id)}
						botOf={(id) => session.botOf(ws, id)}
						{titleOf}
						{sectionOf}
						{images}
						ontick={c.authorId === me ? (next) => void editComment(ws, c.id, next) : undefined}
					/>
					{#if c.authorId === me}
						<div class="actions">
							<button title="Edit this comment" type="button" onclick={() => edit(c)}>Edit</button>
							<button
								title="Delete this comment"
								type="button"
								onclick={() => void deleteComment(ws, c.id)}>Delete</button
							>
						</div>
					{:else if session.workspace && canDeleteOthersComments(session.workspace.role)}
						<div class="actions">
							<button title="Delete this comment" type="button" onclick={() => removeOthers(c.id)}
								>Delete</button
							>
						</div>
					{/if}
				{/if}
			</div>
		</li>
	{/each}
</ul>
<form onsubmit={post}>
	<CommentEditor
		bind:this={box}
		bind:empty
		{ws}
		target={{ kind: 'task', id: taskId }}
		label="New comment"
		placeholder="Write a comment. @ mentions someone, / adds a list or refers to a task or page"
		{people}
		{references}
		onsend={() => post()}
	/>
	<div class="send">
		<span class="hint">{label('Mod+Enter', keymap.apple)} to send</span>
		<Button title="Post your comment" type="submit" size="sm" variant="primary" disabled={empty}
			>Comment</Button
		>
	</div>
</form>

<style>
	ul {
		display: grid;
		gap: var(--space-3);
		margin: 0 0 var(--space-3);
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		gap: var(--space-2);
		align-items: flex-start;
	}
	.bubble {
		flex: 1;
		min-width: 0;
	}
	.meta {
		display: flex;
		gap: var(--space-2);
		align-items: baseline;
		font-size: var(--text-sm);
	}
	.meta span {
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
	.actions {
		display: flex;
		gap: var(--space-2);
		margin-top: var(--space-1);
	}
	.actions button {
		padding: 0;
		border: none;
		background: none;
		font-size: var(--text-xs);
		color: var(--text-secondary);
		cursor: pointer;
	}
	.actions button:hover {
		color: var(--text-primary);
		text-decoration: underline;
	}
	.send {
		display: flex;
		align-items: center;
		justify-content: flex-end;
		gap: var(--space-3);
		margin-top: var(--space-2);
	}
	.hint {
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
</style>
