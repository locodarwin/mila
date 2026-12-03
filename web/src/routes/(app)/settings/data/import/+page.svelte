<script lang="ts">
	// Bring back a Mila export: Mila reads the zip first and says what it
	// is and where it can go. A JSON export comes in whole as a new
	// workspace (the server's import); a CSV export's spreadsheets come in as
	// projects of a workspace chosen here, through the CSV import with Mila's
	// columns matched; a Markdown export can't come back.
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import Upload from '@lucide/svelte/icons/upload';
	import { tick, untrack } from 'svelte';
	import { announce } from '#lib/announce.svelte.js';
	import { ApiError, messageOf, type Schemas } from '#lib/api/client.js';
	import Button from '#lib/components/Button.svelte';
	import Crumb from '#lib/components/data/Crumb.svelte';
	import CsvImport from '#lib/components/data/CsvImport.svelte';
	import { formatDate } from '#lib/dates.js';
	import { MILA_CSV } from '#lib/milacsvimport.js';
	import { readExport, type ExportRead } from '#lib/milaexport.js';
	import { canOrganize } from '#lib/roles.js';
	import { session } from '#lib/session.svelte.js';
	import { startingWorkspace } from '#lib/settingsWorkspace.svelte.js';
	import { toasts } from '#lib/toasts.svelte.js';

	let file = $state<File | null>(null);
	let read = $state<ExportRead | null>(null);
	let reading = $state(false);
	let picker = $state<HTMLInputElement>();
	let busy = $state(false);

	// A JSON export: its new workspace's name, and the IDs.
	let name = $state('');
	let ids = $state<'fresh' | 'keep'>('keep');
	// The original still here: a second copy beside it needs new IDs.
	const originalHere = $derived.by(() => {
		const r = read;
		return r?.kind === 'json' && session.workspaces.some((w) => w.id === r.manifest.workspace.id);
	});

	// A CSV export: which workspace, and which spreadsheets.
	const members = $derived(session.workspaces.filter((w) => canOrganize(w.role)));
	let into = $state(untrack(() => startingWorkspace(members)));
	let skipped = $state<Record<string, boolean>>({});
	const sheets = $derived(read?.kind === 'csv' ? read.sheets.filter((s) => !s.time) : []);
	const chosen = $derived(sheets.filter((s) => !skipped[s.name]));
	const intoName = $derived(members.find((w) => w.id === into)?.name ?? 'the workspace');
	let importer = $state<ReturnType<typeof CsvImport>>();

	const count = (n: number | undefined, one: string, many: string) =>
		`${n ?? 0} ${n === 1 ? one : many}`;

	async function pick(e: Event) {
		const f = (e.currentTarget as HTMLInputElement).files?.[0] ?? null;
		file = f;
		read = null;
		skipped = {};
		if (!f) return;
		reading = true;
		try {
			read = await readExport(new Uint8Array(await f.arrayBuffer()));
		} catch {
			read = { kind: 'other', why: "That file couldn't be read." };
		} finally {
			reading = false;
		}
		if (read.kind === 'json') {
			name = read.manifest.workspace.name.slice(0, 100);
			ids = originalHere ? 'fresh' : 'keep';
			announce(`A JSON export of ${read.manifest.workspace.name}.`);
		} else if (read.kind === 'csv') {
			announce(`A CSV export with ${read.sheets.filter((s) => !s.time).length} spreadsheets.`);
		} else if (read.kind === 'markdown') {
			announce("A Markdown export, which Mila can't import.");
		} else {
			announce(read.why);
		}
	}

	// The spreadsheets chosen go to the CSV import, again whenever the
	// choice or the workspace changes.
	$effect(() => {
		const files = chosen.map((s) => s.file);
		void into;
		if (!files.length) return;
		void tick().then(() => untrack(() => importer?.load(files)));
	});

	async function startImport() {
		if (!file) return;
		busy = true;
		const form = new FormData();
		form.append('ids', ids);
		form.append('name', name.trim());
		form.append('file', file);
		try {
			let res: Response;
			try {
				res = await fetch('/api/v1/imports', { method: 'POST', body: form });
			} catch {
				throw new ApiError('network', 'Mila could not reach the server. Check your connection.', 0);
			}
			if (!res.ok) {
				const body = (await res.json().catch(() => ({}))) as Partial<Schemas['Error']>;
				throw new ApiError(
					body.error ?? 'http',
					body.message ?? 'The import was refused.',
					res.status
				);
			}
			toasts.show("Import started. The workspace appears when it's complete; it's under Recent.");
			file = null;
			read = null;
			if (picker) picker.value = '';
			await goto(resolve('/(app)/settings/data'));
		} catch (err) {
			toasts.error(messageOf(err));
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Bring back a Mila export · Mila</title></svelte:head>

<Crumb here="Bring back a Mila export" />

<section>
	<h2>Bring back a Mila export</h2>
	<p class="hint">
		Choose an export Mila made, here or on another Mila. Mila reads it first and says what it is and
		where it can go, before anything changes.
	</p>
</section>

<section class="card" aria-labelledby="import-from">
	<h3 id="import-from" class="lbl">From</h3>
	<label class="file">
		<span>Export (.zip)</span>
		<input bind:this={picker} type="file" accept=".zip,application/zip" onchange={pick} />
	</label>
	<p class="hint">
		{reading
			? 'Reading it…'
			: 'A JSON export comes back as a workspace; a CSV export as projects of one you have.'}
	</p>
</section>

{#if read?.kind === 'json'}
	{@const m = read.manifest}
	<section class="card" aria-labelledby="import-what">
		<h3 id="import-what">A JSON export of {m.workspace.name || 'a workspace'}</h3>
		<p class="hint">
			{#if m.exportedAt}Made {formatDate(new Date(m.exportedAt), { year: true })}:{/if}
			{count(m.counts.project, 'project', 'projects')},
			{count(m.counts.task, 'task', 'tasks')},
			{count(m.counts.page, 'wiki page', 'wiki pages')},
			{count((m.counts.attachment ?? 0) + (m.counts.page_attachment ?? 0), 'file', 'files')}.
		</p>
		<div class="two">
			<div class="part">
				<h4 class="lbl">To</h4>
				<label class="field">
					<span>A new workspace, named</span>
					<input bind:value={name} maxlength="100" disabled={busy} />
				</label>
				<p class="hint">
					A JSON export always comes in as a workspace of its own. To put its tasks in a workspace
					you have,
					<a class="link" href={resolve('/(app)/settings/data/copy')}>copy them across</a> after.
				</p>
			</div>
			<fieldset class="part">
				<legend class="lbl">IDs</legend>
				<label class="choice">
					<input type="radio" name="ids" value="keep" bind:group={ids} disabled={busy} />
					<span
						><strong>Keep the original IDs</strong>
						<span class="sub"
							>Moving it here from another Mila. Links, scripts and notes that name a task or page
							keep working. Refused if the workspace is still on this Mila.</span
						></span
					>
				</label>
				<label class="choice">
					<input type="radio" name="ids" value="fresh" bind:group={ids} disabled={busy} />
					<span
						><strong>New IDs</strong>
						<span class="sub"
							>A second copy beside the original, on the same Mila. Always works.</span
						></span
					>
				</label>
				<p class="hint">
					{originalHere
						? `Chosen for you: ${m.workspace.name} is still on this Mila.`
						: `Chosen for you: ${m.workspace.name || 'its workspace'} isn't one of yours here.`}
				</p>
			</fieldset>
		</div>
		<p class="changes">
			<strong>What changes on the way in:</strong> what others wrote is credited to you; only your own
			assignments, My Day, reminders and views come; automations arrive switched off.
		</p>
		<div class="go">
			<p>
				{file?.name}
				<ArrowRight size={14} aria-hidden="true" />
				<strong>a new workspace, {name.trim() || m.workspace.name}</strong>
			</p>
			<Button
				variant="primary"
				title="Make a new workspace from this export"
				onclick={startImport}
				disabled={busy}><Upload size={16} />Import as a new workspace</Button
			>
		</div>
	</section>
{:else if read?.kind === 'csv'}
	<section class="card" aria-labelledby="import-what">
		<h3 id="import-what">A CSV export</h3>
		<p class="hint">
			{count(sheets.length, 'spreadsheet', 'spreadsheets')}, one per project and one for the Inbox.
			It can't become a workspace, but its spreadsheets can come in as projects of one you have.
		</p>
		<div class="two">
			<div class="part">
				<h4 class="lbl">To</h4>
				<label class="field">
					<span>Workspace<span class="visually-hidden"> to import into</span></span>
					<select bind:value={into}>
						{#each members as w (w.id)}<option value={w.id}>{w.name}</option>{/each}
					</select>
				</label>
				<p class="hint">
					Each spreadsheet becomes a project of its name, or joins one you have of that name.
					Inbox.csv goes to the Inbox. Time logged.csv stays out.
				</p>
			</div>
			<fieldset class="part">
				<legend class="lbl">Spreadsheets</legend>
				{#each read.sheets as s (s.name)}
					<label class="choice">
						<input
							type="checkbox"
							checked={!s.time && !skipped[s.name]}
							disabled={s.time}
							onchange={(e) => (skipped = { ...skipped, [s.name]: !e.currentTarget.checked })}
						/>
						<span
							>{s.name}
							<span class="sub"
								>{s.time ? 'Time logged, which stays out' : count(s.rows, 'task', 'tasks')}</span
							></span
						>
					</label>
				{/each}
			</fieldset>
		</div>
		<div class="two">
			<p class="hint">
				<strong>Comes in:</strong> tasks with status, dates, priority, labels, subtasks, dependencies,
				estimates, notes and fields. Mila's own columns are matched for you below.
			</p>
			<p class="hint">
				<strong>Stays out:</strong> comments, checklists, attachments and wiki pages, which a CSV export
				doesn't hold, and repeats and time logged. Export as JSON to keep them.
			</p>
		</div>
		<p class="go">
			{count(chosen.length, 'spreadsheet', 'spreadsheets')}
			<ArrowRight size={14} aria-hidden="true" />
			<strong>projects in {intoName}</strong>
		</p>
	</section>
	{#if chosen.length}
		{#key into}
			<CsvImport
				bind:this={importer}
				dialect={MILA_CSV}
				workspace={into}
				ownRest="inbox"
				ownLabel="A project for each spreadsheet, of its name"
				fallbackName="Imported"
			/>
		{/key}
	{/if}
{:else if read?.kind === 'markdown'}
	<section class="card" role="status">
		<p>
			<strong>This is a Markdown export</strong>, made for Obsidian and other editors, so Mila can't
			bring it back. Export the workspace as JSON to move it, or as CSV to bring its tasks into
			another workspace.
		</p>
	</section>
{:else if read?.kind === 'other'}
	<section class="card" role="status">
		<p>{read.why}</p>
		<p>
			<a class="link" href={resolve('/(app)/settings/data/apps')}
				>From a spreadsheet or another app</a
			>
		</p>
	</section>
{/if}

<style>
	.card {
		align-content: start;
		padding: calc(var(--space-4) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--surface-1);
	}
	h3 {
		font-size: var(--text-md);
	}
	.lbl {
		margin: 0;
		font-size: var(--text-xs);
		font-weight: 700;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		color: var(--text-secondary);
	}
	.two {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
		gap: var(--space-4);
	}
	.part {
		display: grid;
		gap: var(--space-2);
		align-content: start;
		margin: 0;
		padding: 0;
		border: none;
	}
	.file,
	.field {
		display: grid;
		gap: var(--space-1);
		font-size: var(--text-sm);
	}
	.file > span,
	.field > span {
		font-size: var(--text-xs);
		font-weight: 600;
		color: var(--text-secondary);
	}
	.file input {
		max-width: 100%;
		min-height: var(--tap-min);
	}
	.field input,
	.field select {
		max-width: 24rem;
		height: max(var(--tap-min), calc(34px * var(--control-scale)));
		padding: 0 calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--input-border);
		border-radius: var(--input-radius);
		background: var(--input-bg);
		color: var(--input-text);
	}
	.choice {
		display: flex;
		align-items: flex-start;
		gap: var(--space-2);
		font-size: var(--text-sm);
		cursor: pointer;
	}
	.choice input {
		flex: none;
		width: max(var(--tap-min), 16px);
		height: max(var(--tap-min), 16px);
		margin: 2px 0 0;
	}
	.changes {
		padding: var(--space-3);
		border-radius: var(--radius-md);
		background: var(--surface-2);
		font-size: var(--text-sm);
	}
	.link {
		color: var(--accent-text);
		font-weight: 550;
	}
	.link:hover {
		text-decoration: underline;
	}
	.go {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-3);
		padding-top: var(--space-3);
		border-top: var(--border-width) solid var(--border);
		font-size: var(--text-sm);
	}
	.go :global(svg) {
		flex: none;
		vertical-align: -2px;
	}
</style>
