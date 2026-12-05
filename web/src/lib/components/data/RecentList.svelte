<script lang="ts">
	// Import and export's Recent: every export, import and copy of the
	// person's, newest first, each with what it was, where from and to,
	// when, and how it went.
	import { resolve } from '$app/paths';
	import Download from '@lucide/svelte/icons/download';
	import type { Schemas } from '../../api/client';
	import { relative } from '../../time';
	import Button from '../Button.svelte';
	import { counted, fileSize, FORMAT_NAMES, STATUS_NAMES } from './format';

	interface Props {
		exports: Schemas['Export'][];
		imports: Schemas['Import'][];
		copies: Schemas['Copy'][];
		/** Removes an export; pressed twice, since it cannot be undone. */
		onremove?: (id: string) => void;
	}

	let { exports, imports, copies, onremove }: Props = $props();
	let confirming = $state<string | null>(null);

	type Item =
		| { kind: 'export'; at: string; e: Schemas['Export'] }
		| { kind: 'import'; at: string; i: Schemas['Import'] }
		| { kind: 'copy'; at: string; c: Schemas['Copy'] };
	const items = $derived<Item[]>(
		[
			...exports.map((e): Item => ({ kind: 'export', at: e.createdAt, e })),
			...imports.map((i): Item => ({ kind: 'import', at: i.createdAt, i })),
			...copies.map((c): Item => ({ kind: 'copy', at: c.createdAt, c }))
		].sort((a, b) => b.at.localeCompare(a.at))
	);

	function remove(id: string) {
		if (confirming !== id) {
			confirming = id;
			return;
		}
		confirming = null;
		onremove?.(id);
	}

	const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
	const left = (r: Record<string, number>) => Object.values(r).some((n) => n > 0);
</script>

{#if items.length}
	<div class="scroll">
		<table>
			<thead>
				<tr>
					<th scope="col">What</th>
					<th scope="col">From</th>
					<th scope="col">To</th>
					<th scope="col">When</th>
					<th scope="col">Result</th>
				</tr>
			</thead>
			<tbody>
				{#each items as item (item.kind + (item.kind === 'export' ? item.e.id : item.kind === 'import' ? item.i.id : item.c.id))}
					<tr>
						{#if item.kind === 'export'}
							{@const e = item.e}
							{@const name = `${FORMAT_NAMES[e.format]} export of ${e.workspaceName}`}
							<td>Export, {FORMAT_NAMES[e.format]}</td>
							<td>{e.workspaceName}</td>
							<td class="file">{e.fileName}</td>
							<td class="when">{relative(e.createdAt)}</td>
							<td>
								<span class="result">
									{#if e.status === 'ready'}
										<!-- A plain link: the browser downloads the zip with the session cookie. -->
										<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- an API download, not an app page -->
										<a class="link" href="/api/v1/exports/{e.id}/download" download={e.fileName}>
											<Download size={14} aria-hidden="true" />Download<span
												class="visually-hidden"
											>
												{name}</span
											>
										</a>
										<span class="sub">{fileSize(e.size)}, expires {relative(e.expiresAt)}</span>
									{:else if e.status === 'failed'}
										<span class="status failed">Failed:</span> {e.error}
									{:else}
										<span class="status">{STATUS_NAMES[e.status]}</span>
									{/if}
									{#if e.status === 'ready' || e.status === 'failed'}
										<Button
											size="sm"
											variant="danger"
											aria-label={`${confirming === e.id ? 'Confirm delete' : 'Delete'} ${name}`}
											onclick={() => remove(e.id)}
										>
											{confirming === e.id ? 'Confirm delete' : 'Delete'}
										</Button>
									{/if}
								</span>
							</td>
						{:else if item.kind === 'import'}
							{@const im = item.i}
							<td>Mila export</td>
							<td class="file">{im.fileName}</td>
							<td>{im.workspaceName ? `${im.workspaceName} (new)` : 'A new workspace'}</td>
							<td class="when">{relative(im.createdAt)}</td>
							<td>
								{#if im.status === 'ready' && im.report}
									Done{im.workspaceId ? '.' : ''}
									{#if im.workspaceId}
										<!-- Opening the app with ?ws switches to the new workspace. -->
										<a
											class="link"
											href="{resolve('/(app)')}?ws={encodeURIComponent(im.workspaceId)}"
											>Open {im.workspaceName}</a
										>
									{/if}
									<span class="sub">
										{counted(im.report.restored) || 'Nothing'} came in{im.report.files
											? `, with ${plural(im.report.files, 'file', 'files')}`
											: ''}, {im.keepIds ? 'original IDs' : 'new IDs'}.
										{#if left(im.report.dropped) || im.report.missingFiles}
											Left out: {counted(im.report.dropped)}{im.report.missingFiles
												? `${left(im.report.dropped) ? ', ' : ''}${plural(im.report.missingFiles, 'attachment', 'attachments')} with no file in the zip`
												: ''}, private to someone else or pointing at something the export did not
											hold.
										{/if}
										{#if im.report.credited}
											{im.report.credited} by other people credited to you.
										{/if}
									</span>
								{:else if im.status === 'failed'}
									<span class="status failed">Failed:</span> {im.error}
								{:else}
									<span class="status">{STATUS_NAMES[im.status]}</span>
								{/if}
							</td>
						{:else}
							{@const c = item.c}
							<td>{c.request.move ? 'Move' : 'Copy'}</td>
							<td>{c.fromName}</td>
							<td>{c.toName}</td>
							<td class="when">{relative(c.createdAt)}</td>
							<td>
								{#if c.status === 'ready' && c.report}
									Done.
									<span class="sub">
										{plural(c.report.copied.task ?? 0, 'task', 'tasks')} and {plural(
											c.report.copied.page ?? 0,
											'page',
											'pages'
										)} came across{c.report.moved
											? `; ${plural(c.report.moved, 'original', 'originals')} in the trash of ${c.fromName}`
											: ''}{c.report.locked
											? `; ${plural(c.report.locked, 'original', 'originals')} left in ${c.fromName}, held by a locked page`
											: ''}.
										{#if left(c.report.left)}
											Left out: {counted(c.report.left)}.
										{/if}
									</span>
								{:else if c.status === 'failed'}
									<span class="status failed">Failed:</span> {c.error}
								{:else}
									<span class="status">{STATUS_NAMES[c.status]}</span>
								{/if}
							</td>
						{/if}
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
{:else}
	<p class="hint">Nothing yet. Exports, imports and copies show here.</p>
{/if}

<style>
	.scroll {
		overflow-x: auto;
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
	}
	table {
		width: 100%;
		min-width: 720px;
		border-collapse: collapse;
		font-size: var(--text-sm);
	}
	th {
		padding: var(--space-2) var(--space-3);
		background: var(--surface-1);
		color: var(--text-secondary);
		font-weight: 600;
		text-align: left;
	}
	td {
		padding: calc(var(--space-3) + 1px - var(--border-width)) var(--space-3) var(--space-3);
		border-top: var(--border-width) solid var(--border);
		vertical-align: top;
	}
	.file {
		overflow-wrap: anywhere;
	}
	.when {
		color: var(--text-secondary);
		white-space: nowrap;
	}
	.result {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1) var(--space-3);
	}
	.link {
		display: inline-flex;
		align-items: center;
		gap: var(--space-1);
		min-height: var(--tap-min);
		color: var(--accent-text);
		font-weight: 550;
	}
	.link:hover {
		text-decoration: underline;
	}
	.sub {
		display: block;
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
	.status {
		font-weight: 600;
	}
	.status.failed {
		color: var(--danger);
	}
</style>
