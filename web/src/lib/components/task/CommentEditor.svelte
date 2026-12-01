<script lang="ts">
	// A comment's box: the notes' editor with what a comment may hold
	// (docs/comments.ts), and the notes' formatting bar and menus (DocTools),
	// where `@` mentions someone and `/task` or `/wiki` refers to a task or a
	// page. What is typed as Markdown (**bold**, "- ", "1. ", "[ ] ", "> ",
	// "```") turns into what it makes, as in the notes. Loaded only when shown.
	import type { Editor } from '@tiptap/core';
	import { untrack, type Component } from 'svelte';
	import '../../styles/doctext.css';
	import '../../styles/commenttext.css';
	import type { Person } from '../../mentions';
	import type { DocToolsApi } from '../../docs/toolbar';
	import type { ReferenceSource } from './MentionInput.svelte';

	interface Props {
		ws: string;
		/** The task the comment is on, which its links leave out. */
		taskId: string;
		/** The Markdown to start from: the comment being edited. */
		initial?: string;
		/** The box's name for screen readers: "New comment", "Edit comment". */
		label: string;
		placeholder?: string;
		/** Who can be mentioned. */
		people: Person[];
		/** What `/task` and `/wiki` find. */
		references: ReferenceSource;
		autofocus?: boolean;
		/** Whether the box holds nothing, once it has drawn. */
		empty?: boolean;
		/** Ctrl+Enter (Command+Enter on a Mac): send. */
		onsend?: () => void;
	}

	let {
		ws,
		taskId,
		initial = '',
		label,
		placeholder = '',
		people,
		references,
		autofocus = false,
		// eslint-disable-next-line no-useless-assignment -- read by the parent, through bind:empty
		empty = $bindable(true),
		onsend
	}: Props = $props();

	let element = $state<HTMLDivElement>();
	let frame = $state<HTMLDivElement>();
	let editor: Editor | undefined;
	let shownEditor = $state.raw<Editor>();
	let Tools = $state.raw<Component<Record<string, unknown>, DocToolsApi>>();
	let tools = $state<DocToolsApi>();
	let version = $state(0);
	let focused = $state(false);
	let serialize: ((doc: ReturnType<Editor['getJSON']>) => string) | null = null;

	/** The comment as Markdown, as it is stored; empty for an empty box. */
	export function markdown(): string {
		if (!editor || editor.isDestroyed || editor.isEmpty || !serialize) return '';
		return serialize(editor.getJSON());
	}

	/** Empties the box, ready for the next comment. */
	export function clear() {
		if (editor && !editor.isDestroyed) editor.commands.clearContent(true);
	}

	export function focus() {
		editor?.commands.focus('end');
	}

	$effect(() => {
		if (!element) return;
		const el = element;
		let made: Editor | undefined;
		let destroyed = false;
		void Promise.all([
			import('@tiptap/core'),
			import('@tiptap/markdown'),
			import('@tiptap/extensions'),
			import('../../docs/comments'),
			import('../doc/DocTools.svelte')
		]).then(
			([
				{ Editor },
				{ Markdown },
				{ Placeholder },
				{ commentExtensions, commentMarked, serializeComment },
				{ default: DocTools }
			]) => {
				if (destroyed) return;
				serialize = serializeComment;
				made = editor = new Editor({
					element: el,
					extensions: [
						...commentExtensions(),
						Markdown.configure({ marked: commentMarked() }),
						Placeholder.configure({ placeholder: untrack(() => placeholder) })
					],
					content: untrack(() => initial),
					contentType: 'markdown',
					editorProps: {
						attributes: {
							'aria-label': untrack(() => label),
							role: 'textbox',
							'aria-multiline': 'true',
							class: 'comment-body doc-text comment-text'
						},
						handleKeyDown: (_view, e) => {
							if (tools?.keydown(e)) return true;
							if (e.key === 'Enter' && (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey) {
								e.preventDefault();
								onsend?.();
								return true;
							}
							return false;
						}
					},
					onTransaction: ({ editor: ed }) => {
						version++;
						empty = ed.isEmpty;
					},
					onFocus: () => (focused = true),
					onBlur: () => (focused = false)
				});
				empty = made.isEmpty;
				Tools = DocTools as never;
				shownEditor = made;
				if (untrack(() => autofocus)) made.commands.focus('end');
			}
		);
		return () => {
			destroyed = true;
			if (editor === made) editor = undefined;
			if (shownEditor === made) shownEditor = undefined;
			focused = false;
			made?.destroy();
		};
	});
</script>

<div class="frame" bind:this={frame}>
	<div class="box" bind:this={element}></div>
	{#if Tools && shownEditor && frame}
		<Tools
			bind:this={tools}
			{ws}
			target={{ kind: 'task', id: taskId }}
			editor={shownEditor}
			{version}
			{focused}
			{frame}
			comment={{ people, references }}
		/>
	{/if}
</div>

<style>
	/* The bar and the menus are placed inside this. */
	.frame {
		position: relative;
	}
	/* Two lines at least, as the box was, so a placeholder that wraps fits. */
	.box :global(.comment-body) {
		min-height: calc(3em + 2 * var(--space-2) + 2 * var(--border-width));
		max-height: 60vh;
		overflow-y: auto;
		padding: var(--space-2);
		border: var(--border-width) solid var(--border-strong);
		border-radius: var(--radius-md);
		background: var(--surface-0);
		color: var(--text-primary);
		outline: none;
	}
	/* A border and a ring inside it, two pixels of accent in all. */
	.box :global(.comment-body:focus) {
		border-color: var(--accent);
		box-shadow: inset 0 0 0 1px var(--accent);
	}
	.box :global(p.is-editor-empty:first-child::before) {
		content: attr(data-placeholder);
		float: left;
		height: 0;
		color: var(--text-muted);
		pointer-events: none;
	}
</style>
