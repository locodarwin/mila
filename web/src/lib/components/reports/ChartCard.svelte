<script lang="ts" module>
	/** A chart's numbers as a table: its headings and rows, as the table view and the CSV have them. */
	export interface ChartTable {
		head: string[];
		rows: (string | number)[][];
	}
</script>

<script lang="ts">
	// A chart in a panel of its own: a strip with its heading, what it
	// shows and Show as table, which puts the same numbers in a table
	// (scrolled in its own box on a narrow screen) in place of the picture;
	// then a legend for two series or more, the chart and its note. In a
	// page (Reports with only) it keeps no frame.
	import type { Snippet } from 'svelte';

	interface Props {
		id: string;
		title: string;
		/** What it counts, beside the title. */
		sub?: string;
		/** The series, for the legend: their names and color tokens. Only shown for two or more. */
		legend?: { name: string; color: string }[];
		table: ChartTable;
		/** Words under the chart or table. */
		note?: Snippet;
		children: Snippet;
	}

	let { id, title, sub, legend = [], table, note, children }: Props = $props();
	let asTable = $state(false);
</script>

<section class="card" aria-labelledby={`${id}-h`}>
	<div class="head">
		<div class="what">
			<h2 id={`${id}-h`}>{title}</h2>
			{#if sub}<span class="sub">{sub}</span>{/if}
		</div>
		<button
			type="button"
			class="toggle"
			aria-pressed={asTable}
			title={asTable
				? `Show ${title.toLowerCase()} as a chart`
				: `Show the numbers behind ${title.toLowerCase()} as a table`}
			onclick={() => (asTable = !asTable)}>Show as table</button
		>
	</div>
	<div class="body">
		{#if asTable}
			<!-- Focusable, so the keyboard can scroll it sideways on a narrow screen. -->
			<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
			<div class="scroll" tabindex="0" role="region" aria-label={`${title}, as a table`}>
				<table>
					<thead>
						<tr>
							{#each table.head as h, i (i)}<th scope="col" class:n={i > 0}>{h}</th>{/each}
						</tr>
					</thead>
					<tbody>
						{#each table.rows as r, i (i)}
							<tr>
								{#each r as c, j (j)}
									{#if j === 0}<th scope="row">{c}</th>
									{:else}<td class="n tabular">{c}</td>{/if}
								{/each}
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{:else}
			{#if legend.length > 1}
				<ul class="legend" aria-hidden="true">
					{#each legend as l (l.name)}<li>
							<i style:background={`var(${l.color})`}></i>{l.name}
						</li>{/each}
				</ul>
			{/if}
			{@render children()}
		{/if}
		{#if note}<p class="note">{@render note()}</p>{/if}
	</div>
</section>

<style>
	/* A panel a step above the page, the rings in its charts matching it
	   (--chart-ground); charts in a row of the grid share one height. */
	.card {
		--chart-ground: var(--surface-1);
		display: flex;
		flex-direction: column;
		min-width: 0;
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--surface-1);
	}
	.head {
		display: flex;
		align-items: flex-start;
		gap: var(--space-1) var(--space-3);
		padding: calc(var(--space-3) - 1px) var(--space-4) calc(var(--space-3) - 2px);
		border-bottom: var(--border-width) solid var(--border);
	}
	.what {
		display: grid;
		flex: 1;
		gap: 2px;
		min-width: 0;
	}
	h2 {
		font-size: var(--text-md);
	}
	.sub {
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
	.body {
		display: grid;
		flex: 1;
		grid-template-columns: minmax(0, 1fr);
		gap: var(--space-2);
		align-content: start;
		padding: var(--space-3) var(--space-4) var(--space-4);
	}
	/* One chart in a page: as wide as the page, with no frame of its own. */
	:global(.only) .card {
		--chart-ground: var(--surface-0);
		border: none;
		border-radius: 0;
		background: none;
	}
	:global(.only) .head {
		align-items: baseline;
		padding: 0 0 var(--space-2);
		border-bottom: none;
	}
	:global(.only) .body {
		padding: 0;
	}
	.toggle {
		flex: none;
		min-height: max(var(--tap-min), 24px);
		padding: 0 var(--space-1);
		border: none;
		border-radius: var(--radius-sm);
		background: none;
		color: var(--accent-text);
		font-size: var(--text-xs);
		text-decoration: underline;
		text-underline-offset: 2px;
		cursor: pointer;
	}
	.toggle[aria-pressed='true'] {
		font-weight: 600;
	}
	.legend {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1) var(--space-4);
		margin: 0;
		padding: 0;
		color: var(--text-secondary);
		font-size: var(--text-xs);
		list-style: none;
	}
	.legend i {
		display: inline-block;
		width: 10px;
		height: 10px;
		margin-right: var(--space-1);
		border-radius: 2px;
		vertical-align: -1px;
	}
	.scroll {
		overflow-x: auto;
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
	}
	table {
		width: 100%;
		border-collapse: collapse;
		font-size: var(--text-sm);
	}
	th,
	td {
		padding: var(--space-1) var(--space-3) calc(var(--space-1) - 1px);
		border-bottom: var(--border-width) solid var(--border);
		text-align: left;
		white-space: nowrap;
	}
	tbody tr:last-child > * {
		border-bottom: none;
	}
	thead th {
		background: var(--surface-2);
		color: var(--text-secondary);
		font-size: var(--text-xs);
		font-weight: 600;
	}
	tbody th {
		font-weight: 500;
	}
	.n {
		text-align: right;
	}
	.note {
		margin: 0;
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
	@media print {
		.card {
			break-inside: avoid;
		}
	}
</style>
