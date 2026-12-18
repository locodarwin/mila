<script lang="ts">
	// Text and code, with line numbers and the colors of common languages;
	// a CSV as a table. Edit opens the text to change, and Save keeps it as
	// a new version. A very large file shows its first part.
	import { parseCsv } from '../../../csv';
	import { languageOf } from '../../../files';
	import { copyText } from '../../../clipboard';
	import { toasts } from '../../../toasts.svelte';
	import Button from '../../Button.svelte';

	interface Props {
		src: string;
		name: string;
		csv?: boolean;
		canEdit?: boolean;
		sending?: boolean;
		onsave?: (text: string) => Promise<void>;
		onfail?: () => void;
	}

	let {
		src,
		name,
		csv = false,
		canEdit = false,
		sending = false,
		onsave,
		onfail
	}: Props = $props();

	/** What is drawn at most; the rest is left out, and said so. */
	const SHOWN_BYTES = 2 << 20;
	const SHOWN_LINES = 5000;
	const SHOWN_ROWS = 2000;

	let text = $state<string | null>(null);
	let cut = $state(false);
	let wrap = $state(false);
	let editing = $state(false);
	let draft = $state('');
	let asTable = $state(true);

	$effect(() => {
		const from = src;
		let stale = false;
		text = null;
		editing = false;
		void (async () => {
			try {
				const res = await fetch(from);
				if (!res.ok) throw new Error(String(res.status));
				const buf = await res.arrayBuffer();
				if (stale) return;
				cut = buf.byteLength > SHOWN_BYTES;
				text = new TextDecoder().decode(buf.slice(0, SHOWN_BYTES));
			} catch {
				if (!stale) onfail?.();
			}
		})();
		return () => {
			stale = true;
		};
	});

	interface Piece {
		text: string;
		cls: string;
	}

	// The colors, from lowlight, which the editor loads too.
	let lines = $state.raw<Piece[][]>([]);
	$effect(() => {
		const t = text;
		if (t === null || (csv && asTable)) return;
		const all = t.replace(/\n$/, '').split('\n');
		const many = all.length > SHOWN_LINES;
		const shown = all.slice(0, SHOWN_LINES).join('\n');
		if (many) cut = true;
		const plain = () => shown.split('\n').map((l) => [{ text: l, cls: '' }]);
		lines = plain();
		const lang = languageOf(name);
		if (!lang || shown.length > 500_000) return;
		let stale = false;
		void import('lowlight').then(({ common, createLowlight }) => {
			if (stale) return;
			const low = createLowlight(common);
			if (!low.registered(lang)) return;
			const out: Piece[][] = [[]];
			type Node = {
				type: string;
				value?: string;
				children?: Node[];
				properties?: { className?: string[] };
			};
			const walk = (node: Node, cls: string) => {
				if (node.type === 'text') {
					const parts = (node.value ?? '').split('\n');
					parts.forEach((p, i) => {
						if (i > 0) out.push([]);
						if (p) out[out.length - 1].push({ text: p, cls });
					});
					return;
				}
				const own = node.properties?.className?.join(' ') ?? '';
				for (const c of node.children ?? []) walk(c, own || cls);
			};
			walk(low.highlight(lang, shown) as unknown as Node, '');
			lines = out;
		});
		return () => {
			stale = true;
		};
	});

	const table = $derived.by(() => {
		if (!csv || text === null) return null;
		const rows = parseCsv(text, name.toLowerCase().endsWith('.tsv') ? '\t' : undefined);
		return { rows: rows.slice(0, SHOWN_ROWS), more: rows.length > SHOWN_ROWS };
	});

	function edit() {
		draft = text ?? '';
		editing = true;
	}
	async function save() {
		if (!onsave) return;
		try {
			await onsave(draft);
			editing = false;
		} catch {
			// Said in a toast; the words stay to try again.
		}
	}
	async function copy() {
		if (text !== null && (await copyText(text))) toasts.show('Copied');
	}
</script>

<div class="text">
	<div class="bar" role="toolbar" aria-label="Text">
		{#if editing}
			<Button size="sm" variant="primary" disabled={sending} onclick={save}
				>{sending ? 'Saving…' : 'Save as a new version'}</Button
			>
			<Button size="sm" onclick={() => (editing = false)}>Cancel</Button>
		{:else}
			{#if csv}
				<Button size="sm" aria-pressed={asTable} onclick={() => (asTable = !asTable)}
					>As a table</Button
				>
			{/if}
			{#if !csv || !asTable}
				<Button size="sm" aria-pressed={wrap} onclick={() => (wrap = !wrap)}>Wrap lines</Button>
			{/if}
			<Button size="sm" onclick={copy} disabled={text === null}>Copy</Button>
			{#if canEdit && !cut}
				<Button size="sm" onclick={edit} disabled={text === null}>Edit</Button>
			{/if}
		{/if}
		{#if cut}<span class="note">Showing the first part of a large file</span>{/if}
	</div>
	{#if text === null}
		<p class="loading">Loading…</p>
	{:else if editing}
		<textarea class="edit" bind:value={draft} aria-label={`${name}, editing`} spellcheck="false"
		></textarea>
	{:else if table && asTable}
		<!-- the table scrolls, so keys reach it -->
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="body" tabindex="0" role="group" aria-label={name}>
			<table>
				<tbody>
					{#each table.rows as row, i (i)}
						<tr>
							<th scope="row">{i + 1}</th>
							{#each row as cell, j (j)}
								{#if i === 0}<th scope="col">{cell}</th>{:else}<td>{cell}</td>{/if}
							{/each}
						</tr>
					{/each}
				</tbody>
			</table>
			{#if table.more}<p class="note pad">Showing the first {SHOWN_ROWS} rows.</p>{/if}
		</div>
	{:else}
		<!-- the text scrolls, so keys reach it -->
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div class="body" tabindex="0" role="group" aria-label={name}>
			<pre class="code" class:wrap>{#each lines as line, i (i)}<span class="line"
						><span class="ln" aria-hidden="true">{i + 1}</span><span class="src"
							>{#each line as p, k (k)}{#if p.cls}<span class={p.cls}>{p.text}</span
									>{:else}{p.text}{/if}{/each}&#10;</span
						></span
					>{/each}</pre>
		</div>
	{/if}
</div>

<style>
	.text {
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
	.note,
	.loading {
		color: var(--text-secondary);
		font-size: var(--text-sm);
	}
	.loading,
	.pad {
		padding: var(--space-3);
	}
	.body {
		flex: 1;
		min-height: 0;
		overflow: auto;
		background: var(--surface-0);
	}
	.body:focus-visible {
		outline: none;
		box-shadow: inset var(--focus-ring);
	}
	.code {
		margin: 0;
		padding: var(--space-3) 0;
		font-family: var(--font-mono);
		font-size: var(--text-sm);
		line-height: 1.55;
		tab-size: 4;
	}
	.line {
		display: flex;
	}
	.ln {
		flex: none;
		width: 5ch;
		padding-right: var(--space-3);
		color: var(--text-muted);
		text-align: right;
		user-select: none;
	}
	.src {
		flex: 1;
		min-width: 0;
		white-space: pre;
	}
	.wrap .src {
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
	.code :global(.hljs-keyword),
	.code :global(.hljs-built_in),
	.code :global(.hljs-literal),
	.code :global(.hljs-number),
	.code :global(.hljs-attr) {
		color: var(--accent-text);
	}
	.code :global(.hljs-title),
	.code :global(.hljs-section),
	.code :global(.hljs-type) {
		font-weight: 600;
	}
	.code :global(.hljs-string),
	.code :global(.hljs-regexp) {
		color: var(--text-secondary);
	}
	.code :global(.hljs-comment),
	.code :global(.hljs-quote) {
		color: var(--text-secondary);
		font-style: italic;
	}
	.edit {
		flex: 1;
		min-height: 0;
		margin: 0;
		padding: var(--space-3);
		border: none;
		background: var(--surface-0);
		color: var(--text-primary);
		font-family: var(--font-mono);
		font-size: var(--text-sm);
		line-height: 1.55;
		resize: none;
	}
	.edit:focus-visible {
		outline: none;
		box-shadow: inset var(--focus-ring);
	}
	table {
		border-collapse: collapse;
		font-size: var(--text-sm);
	}
	th,
	td {
		padding: calc(3px - var(--border-width)) calc(var(--space-2) + 1px - var(--border-width));
		border: var(--border-width) solid var(--border);
		text-align: left;
		white-space: nowrap;
	}
	tbody tr:first-child th,
	th[scope='row'] {
		background: var(--surface-1);
		color: var(--text-secondary);
	}
	tbody tr:first-child th[scope='col'] {
		color: var(--text-primary);
		font-weight: 600;
	}
	/* A phone: the controls on one row, scrolled sideways if they need more. */
	@media (max-width: 720px) {
		.bar {
			flex-wrap: nowrap;
			overflow-x: auto;
			scrollbar-width: none;
		}
		.bar > * {
			flex: none;
		}
	}
</style>
