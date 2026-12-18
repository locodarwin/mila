<script lang="ts">
	// A Markdown file, drawn as the wiki draws pages, with the wiki's own
	// editor (its blocks and their Markdown, docs/extensions.ts) to change it:
	// Save keeps it as a new version. The editor loads only with the file.
	import type { Editor } from '@tiptap/core';
	import { untrack } from 'svelte';
	import '../../../styles/doctext.css';
	import Button from '../../Button.svelte';

	interface Props {
		src: string;
		name: string;
		canEdit?: boolean;
		sending?: boolean;
		onsave?: (text: string) => Promise<void>;
		onfail?: () => void;
	}

	let { src, name, canEdit = false, sending = false, onsave, onfail }: Props = $props();

	let text = $state<string | null>(null);
	let editing = $state(false);
	let element = $state<HTMLDivElement>();
	let editor = $state.raw<Editor>();
	let version = $state(0);

	$effect(() => {
		const from = src;
		let stale = false;
		text = null;
		editing = false;
		void (async () => {
			try {
				const res = await fetch(from);
				if (!res.ok) throw new Error(String(res.status));
				const t = await res.text();
				if (!stale) text = t;
			} catch {
				if (!stale) onfail?.();
			}
		})();
		return () => {
			stale = true;
		};
	});

	// One editor, read only until Edit; Cancel puts the file's text back.
	$effect(() => {
		const el = element;
		const md = text;
		if (!el || md === null) return;
		let made: Editor | undefined;
		let destroyed = false;
		void Promise.all([
			import('@tiptap/core'),
			import('../../../docs/extensions'),
			import('@tiptap/markdown'),
			import('@tiptap/extensions')
		]).then(([{ Editor }, { docExtensions }, { Markdown }, { Placeholder }]) => {
			if (destroyed) return;
			made = new Editor({
				element: el,
				extensions: [
					...docExtensions({ undo: true }),
					Markdown,
					Placeholder.configure({ placeholder: 'Write here' })
				],
				content: md,
				contentType: 'markdown',
				editable: untrack(() => editing),
				editorProps: {
					attributes: {
						'aria-label': name,
						class: 'doc-body doc-text paper',
						role: 'textbox',
						'aria-multiline': 'true'
					}
				},
				onTransaction: () => untrack(() => version++)
			});
			editor = made;
		});
		return () => {
			destroyed = true;
			made?.destroy();
			editor = undefined;
		};
	});

	$effect(() => {
		const ed = editor;
		const on = editing;
		const md = text;
		if (!ed || ed.isDestroyed) return;
		// The editor's own changes count transactions: none of that is this effect's.
		untrack(() => {
			ed.setEditable(on);
			ed.view.dom.setAttribute('aria-readonly', String(!on));
			if (!on && md !== null) ed.commands.setContent(md, { contentType: 'markdown' });
			if (on) ed.commands.focus('end');
		});
	});

	async function save() {
		if (!editor || !onsave) return;
		try {
			await onsave(editor.getMarkdown());
			editing = false;
		} catch {
			// Said in a toast; the edit stays to try again.
		}
	}

	/** A link in the file opens in a new tab: nothing in it runs here. */
	function click(e: MouseEvent) {
		if (editing) return;
		const a = (e.target as HTMLElement).closest('a[href]');
		if (!a) return;
		e.preventDefault();
		const href = a.getAttribute('href') ?? '';
		if (/^(https?:|mailto:)/i.test(href)) window.open(href, '_blank', 'noopener,noreferrer');
	}

	type Mark = 'bold' | 'italic' | 'code';
	const marks: { id: Mark; label: string }[] = [
		{ id: 'bold', label: 'Bold' },
		{ id: 'italic', label: 'Italic' },
		{ id: 'code', label: 'Code' }
	];
	function mark(id: Mark) {
		const c = editor?.chain().focus();
		if (!c) return;
		if (id === 'bold') c.toggleBold().run();
		else if (id === 'italic') c.toggleItalic().run();
		else c.toggleCode().run();
	}
	type Block = 'h1' | 'h2' | 'h3' | 'bullets' | 'numbers' | 'checks' | 'quote';
	const blocks: { id: Block; label: string }[] = [
		{ id: 'h1', label: 'Heading 1' },
		{ id: 'h2', label: 'Heading 2' },
		{ id: 'h3', label: 'Heading 3' },
		{ id: 'bullets', label: 'Bulleted list' },
		{ id: 'numbers', label: 'Numbered list' },
		{ id: 'checks', label: 'Checklist' },
		{ id: 'quote', label: 'Quote' }
	];
	function block(id: Block) {
		const c = editor?.chain().focus();
		if (!c) return;
		if (id === 'h1' || id === 'h2' || id === 'h3')
			c.toggleHeading({ level: Number(id.slice(1)) as 1 | 2 | 3 }).run();
		else if (id === 'bullets') c.toggleBulletList().run();
		else if (id === 'numbers') c.toggleOrderedList().run();
		else if (id === 'checks') c.toggleTaskList().run();
		else c.toggleBlockquote().run();
	}
	const active = (id: string) => {
		void version;
		if (!editor) return false;
		if (id === 'h1' || id === 'h2' || id === 'h3')
			return editor.isActive('heading', { level: Number(id.slice(1)) });
		const names: Record<string, string> = {
			bullets: 'bulletList',
			numbers: 'orderedList',
			checks: 'taskList',
			quote: 'blockquote'
		};
		return editor.isActive(names[id] ?? id);
	};
</script>

<div class="markdown">
	<div class="bar" role="toolbar" aria-label="Markdown">
		<div class="show" role="group" aria-label="Show">
			<Button size="sm" aria-pressed={!editing} onclick={() => (editing = false)}>Read</Button>
			{#if canEdit}
				<Button
					size="sm"
					aria-pressed={editing}
					disabled={text === null}
					onclick={() => (editing = true)}>Edit</Button
				>
			{/if}
		</div>
		{#if editing}
			<span class="tools" role="group" aria-label="Formatting">
				{#each marks as m (m.id)}
					<Button size="sm" variant="ghost" aria-pressed={active(m.id)} onclick={() => mark(m.id)}
						>{m.label}</Button
					>
				{/each}
				{#each blocks as b (b.id)}
					<Button size="sm" variant="ghost" aria-pressed={active(b.id)} onclick={() => block(b.id)}
						>{b.label}</Button
					>
				{/each}
			</span>
			<span class="end">
				<Button size="sm" onclick={() => (editing = false)}>Cancel</Button>
				<Button size="sm" variant="primary" disabled={sending} onclick={save}
					>{sending ? 'Saving…' : 'Save as a new version'}</Button
				>
			</span>
		{/if}
	</div>
	<!-- links in the text keep their own keys -->
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div class="body" onclick={click}>
		{#if text === null}<p class="loading">Loading…</p>{/if}
		<div class="doc" bind:this={element}></div>
	</div>
</div>

<style>
	.markdown {
		display: flex;
		flex-direction: column;
		height: 100%;
		min-height: 0;
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
		padding: var(--space-2) var(--space-3) calc(var(--space-2) + 1px - var(--border-width));
		border-bottom: var(--border-width) solid var(--border);
	}
	.show,
	.tools,
	.end {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1);
	}
	.end {
		margin-left: auto;
	}
	.body {
		flex: 1;
		min-height: 0;
		overflow: auto;
		background: var(--surface-0);
	}
	.loading {
		padding: var(--space-4);
		color: var(--text-secondary);
	}
	.doc {
		max-width: 820px;
		margin: 0 auto;
		padding: var(--space-5);
	}
	@media (max-width: 720px) {
		.doc {
			padding: var(--space-4);
		}
	}
	.doc :global(.doc-body) {
		min-height: 200px;
		outline: none;
		line-height: 1.55;
	}
	.doc :global(.doc-body[contenteditable='true']) {
		padding: calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--accent);
		border-radius: var(--radius-md);
	}
	.doc :global(p.is-editor-empty:first-child::before) {
		content: attr(data-placeholder);
		float: left;
		height: 0;
		color: var(--text-muted);
		pointer-events: none;
	}
</style>
