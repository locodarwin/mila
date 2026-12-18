<script lang="ts">
	// An Excel workbook, read only: each sheet a tab, its cells as last saved
	// (files/xlsxView.ts, the app's own reader).
	import Button from '../../Button.svelte';
	import {
		columnName,
		readWorkbook,
		SHOWN_COLUMNS,
		SHOWN_ROWS,
		type ViewSheet
	} from '../../../files/xlsxView';

	let { src, name, onfail }: { src: string; name: string; onfail?: () => void } = $props();

	let sheets = $state.raw<ViewSheet[] | null>(null);
	let failed = $state('');
	let at = $state(0);
	let frozen = $state(true);

	$effect(() => {
		const from = src;
		let stale = false;
		sheets = null;
		failed = '';
		at = 0;
		void (async () => {
			try {
				const res = await fetch(from);
				if (!res.ok) throw new Error(String(res.status));
				const read = await readWorkbook(await res.arrayBuffer());
				if (!stale) sheets = read;
			} catch {
				if (stale) return;
				failed = "Mila couldn't read this workbook.";
				onfail?.();
			}
		})();
		return () => {
			stale = true;
		};
	});

	const sheet = $derived(sheets?.[at] ?? null);
	const cut = $derived(
		sheet !== null &&
			(sheet.totalRows > sheet.rows.length || sheet.totalColumns > sheet.columns.length)
	);

	// The sheet tabs: Left and Right move between them, as a tab list's do.
	function tabKeys(e: KeyboardEvent) {
		if (!sheets) return;
		const n = sheets.length;
		const to =
			e.key === 'ArrowRight'
				? (at + 1) % n
				: e.key === 'ArrowLeft'
					? (at - 1 + n) % n
					: e.key === 'Home'
						? 0
						: e.key === 'End'
							? n - 1
							: -1;
		if (to < 0) return;
		e.preventDefault();
		at = to;
		requestAnimationFrame(() => document.getElementById(`sheet-tab-${to}`)?.focus());
	}
</script>

<div class="xlsx">
	<div class="bar" role="toolbar" aria-label="Workbook">
		<Button
			size="sm"
			variant="ghost"
			aria-pressed={frozen}
			title="Keep the top row in view as the sheet scrolls"
			onclick={() => (frozen = !frozen)}>Freeze top row</Button
		>
		{#if cut && sheet}
			<span class="note"
				>Showing {Math.min(sheet.rows.length, SHOWN_ROWS).toLocaleString()} of {sheet.totalRows.toLocaleString()}
				rows and {Math.min(sheet.columns.length, SHOWN_COLUMNS)} of {sheet.totalColumns} columns. Download
				it for the rest.</span
			>
		{/if}
	</div>
	{#if failed}
		<p class="failed" role="alert">{failed}</p>
	{:else if !sheets}
		<p class="loading">Reading {name}…</p>
	{:else if !sheet}
		<p class="loading">This workbook has no sheets to show.</p>
	{:else}
		<div
			class="body"
			id="sheet-panel"
			role="tabpanel"
			aria-labelledby={`sheet-tab-${at}`}
			tabindex="0"
		>
			<table class:frozen aria-label={sheet.name}>
				<colgroup>
					<col class="numbers" />
					{#each sheet.columns as c (c.index)}
						<col style:width="{c.width}px" />
					{/each}
				</colgroup>
				<thead>
					<tr>
						<td class="corner"></td>
						{#each sheet.columns as c (c.index)}
							<th scope="col">{columnName(c.index)}</th>
						{/each}
					</tr>
				</thead>
				<tbody>
					{#each sheet.rows as r, i (r.index)}
						<tr class:first={i === 0}>
							<th scope="row">{r.index + 1}</th>
							{#each r.cells as cell, j (j)}
								{#if cell}
									<td
										colspan={cell.colspan > 1 ? cell.colspan : undefined}
										rowspan={cell.rowspan > 1 ? cell.rowspan : undefined}
										class:bold={cell.bold}
										class:number={cell.number}>{cell.text}</td
									>
								{/if}
							{/each}
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		{#if sheets.length > 1}
			<div class="sheets" role="tablist" aria-label="Sheets">
				{#each sheets as s, i (i)}
					<button
						type="button"
						role="tab"
						id={`sheet-tab-${i}`}
						aria-selected={i === at}
						aria-controls="sheet-panel"
						tabindex={i === at ? 0 : -1}
						onclick={() => (at = i)}
						onkeydown={tabKeys}>{s.name || `Sheet ${i + 1}`}</button
					>
				{/each}
			</div>
		{/if}
	{/if}
</div>

<style>
	.xlsx {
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
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	.loading,
	.failed {
		padding: var(--space-5);
	}
	.failed {
		color: var(--text-primary);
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
	table {
		border-collapse: separate;
		border-spacing: 0;
		table-layout: fixed;
		font-size: var(--text-sm);
		color: var(--text-primary);
	}
	col.numbers {
		width: 48px;
	}
	th,
	td {
		padding: 2px calc(var(--space-2) + 1px - var(--border-width)) calc(3px - var(--border-width))
			var(--space-2);
		border-right: var(--border-width) solid var(--border);
		border-bottom: var(--border-width) solid var(--border);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		vertical-align: top;
	}
	thead th,
	.corner,
	tbody th {
		background: var(--surface-2);
		color: var(--text-secondary);
		font-weight: 500;
		text-align: center;
	}
	thead th,
	.corner {
		position: sticky;
		top: 0;
		z-index: 2;
		box-sizing: border-box;
		height: 26px;
	}
	tbody th {
		position: sticky;
		left: 0;
		z-index: 1;
	}
	.corner {
		left: 0;
		z-index: 3;
	}
	/* The first row under the letters, kept in view. */
	.frozen tr.first td,
	.frozen tr.first th {
		position: sticky;
		top: 26px;
		z-index: 1;
		background: var(--surface-1);
	}
	.frozen tr.first th {
		z-index: 2;
		background: var(--surface-2);
	}
	td.bold {
		font-weight: 650;
	}
	td.number {
		text-align: right;
		font-variant-numeric: tabular-nums;
	}
	.sheets {
		display: flex;
		gap: 2px;
		overflow-x: auto;
		padding: calc(var(--space-1) + 1px - var(--border-width)) var(--space-2) 0;
		border-top: var(--border-width) solid var(--border);
		background: var(--surface-1);
	}
	.sheets button {
		min-height: max(var(--tap-min), 30px);
		padding: 0 var(--space-3);
		border: none;
		border-bottom: 2px solid transparent;
		background: none;
		color: var(--text-secondary);
		font: inherit;
		font-size: var(--text-sm);
		white-space: nowrap;
		cursor: pointer;
	}
	.sheets button[aria-selected='true'] {
		border-bottom-color: var(--accent);
		color: var(--text-primary);
		font-weight: 600;
	}
	.sheets button:focus-visible {
		outline: none;
		box-shadow: var(--focus-ring);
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
