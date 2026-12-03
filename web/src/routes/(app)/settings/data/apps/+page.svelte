<script lang="ts">
	import { page } from '$app/state';
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import FileUp from '@lucide/svelte/icons/file-up';
	import { tick, untrack } from 'svelte';
	import { announce } from '#lib/announce.svelte.js';
	import Button from '#lib/components/Button.svelte';
	import CsvImport from '#lib/components/data/CsvImport.svelte';
	import Crumb from '#lib/components/data/Crumb.svelte';
	import { ANY_CSV, type Dialect } from '#lib/csvimport.js';
	import ImportDone from '#lib/components/data/ImportDone.svelte';
	import ImportPlan from '#lib/components/data/ImportPlan.svelte';
	import {
		IssueFileError,
		MAX_BYTES,
		planIssues,
		readIssues,
		repoName,
		type IssueFile
	} from '#lib/githubimport.js';
	import { runImport, type Destination, type Plan } from '#lib/importplan.js';
	import { SOURCES, type SourceId } from '#lib/importSources.js';
	import { canOrganize } from '#lib/roles.js';
	import { session } from '#lib/session.svelte.js';
	import { startingWorkspace } from '#lib/settingsWorkspace.svelte.js';
	import { engine } from '#lib/sync/engine.svelte.js';
	import { toasts } from '#lib/toasts.svelte.js';

	// Where work can come from: a CSV file, a Mila CSV export, or an app.
	// Each has its own steps for getting the file and its own reader; the dry
	// run and the import are shared. A CSV file's opens the CSV import's
	// column screen, its columns matched by its reader.
	type Reader = { dialect: Dialect; recognized: (headers: string[]) => boolean };
	const CSV = { kind: 'CSV', accept: '.csv,text/csv' };
	// The sources whose file opens the column screen, and how it starts. Each
	// one's reader, and its steps, load only when it is chosen.
	const CSV_APPS = {
		csv: {
			kind: 'CSV',
			accept: '.csv,.tsv,.txt,text/csv',
			load: async (): Promise<Reader> => ({ dialect: ANY_CSV, recognized: () => true }),
			ownLabel: 'The project each row names',
			steps: null,
			several: false
		},
		// The export's zip, every spreadsheet in it.
		milacsv: {
			kind: 'zip',
			accept: '.zip,application/zip',
			load: async (): Promise<Reader> => {
				const m = await import('#lib/milacsvimport.js');
				return { dialect: m.MILA_CSV_ZIP, recognized: m.isMilaCsv };
			},
			ownLabel: 'A project for each spreadsheet, of its name',
			steps: null,
			several: false
		},
		clickup: {
			...CSV,
			load: async (): Promise<Reader> => {
				const m = await import('#lib/clickupimport.js');
				return { dialect: m.CLICKUP, recognized: m.isClickUp };
			},
			ownLabel: 'A project for each list',
			steps: () => import('#lib/components/data/ClickupSteps.svelte'),
			several: false
		},
		asana: {
			...CSV,
			load: async (): Promise<Reader> => {
				const m = await import('#lib/asanaimport.js');
				return { dialect: m.ASANA, recognized: m.isAsana };
			},
			ownLabel: 'The project each task is in',
			steps: () => import('#lib/components/data/AsanaSteps.svelte'),
			several: false
		},
		// A file for each project, chosen together.
		todoist: {
			...CSV,
			load: async (): Promise<Reader> => {
				const m = await import('#lib/todoistimport.js');
				return { dialect: m.TODOIST, recognized: m.isTodoist };
			},
			ownLabel: 'A project for each file',
			steps: () => import('#lib/components/data/TodoistSteps.svelte'),
			several: true
		},
		// A file for each board, chosen together; Excel, read by its own reader.
		monday: {
			kind: 'Excel',
			accept: '.xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
			load: async (): Promise<Reader> => {
				const m = await import('#lib/mondayimport.js');
				return { dialect: m.MONDAY, recognized: () => true };
			},
			ownLabel: 'A project for each board',
			steps: () => import('#lib/components/data/MondaySteps.svelte'),
			several: true
		}
	} as const;

	// The workspace it goes to: any the person is a member of, not a guest.
	const members = $derived(session.workspaces.filter((w) => canOrganize(w.role)));
	let wsId = $state(untrack(() => startingWorkspace(members)));
	const ws = $derived(members.find((w) => w.id === wsId) ?? null);
	const replica = $derived(ws ? engine.replica(ws.id) : undefined);

	const asked = page.url.searchParams.get('from');
	let app = $state<SourceId>(SOURCES.some((s) => s.id === asked) ? (asked as SourceId) : 'github');
	const source = $derived(SOURCES.find((s) => s.id === app)!);
	const csvApp = $derived(
		app === 'github' || app === 'notion' || app === 'confluence' ? null : CSV_APPS[app]
	);
	// Notion's and Confluence's imports have screens of their own, loaded only when chosen.
	const notionScreen = () => import('#lib/components/data/NotionImport.svelte');
	const confluenceScreen = () => import('#lib/components/data/ConfluenceImport.svelte');
	/** The chosen app's reader, once it has loaded, and its loading. */
	let reader = $state<{ app: string; reader: Reader } | null>(null);
	const loaded = $derived(reader?.app === app ? reader.reader : null);
	let loading: Promise<unknown> = Promise.resolve();
	let fileName = $state('');
	let file = $state<IssueFile | null>(null);
	let where = $state<'new' | 'inbox' | string>('new');
	let newName = $state('');
	let progress = $state<{ done: number; total: number } | null>(null);
	let made = $state<{ ids: string[]; project: string | null } | null>(null);

	const appName = $derived(source.name);
	/** Where the file comes from, in words. */
	const getFrom = $derived(
		app === 'csv' ? 'your spreadsheet' : app === 'milacsv' ? 'Mila' : appName
	);
	const projects = $derived(replica?.projects() ?? []);
	const destination = $derived<Destination>(
		where === 'new'
			? { kind: 'new', name: newName.trim() || 'GitHub issues' }
			: where === 'inbox'
				? { kind: 'inbox' }
				: { kind: 'project', id: where }
	);
	// The dry run follows the file and the place chosen. It reads the
	// workspace as it is then, and not again as the import itself changes it.
	const plan = $derived.by((): Plan | null => {
		const f = file;
		const d = destination;
		if (!f || !ws) return null;
		return untrack(() => {
			const r = engine.replica(ws.id);
			if (!r) return null;
			return planIssues(f, d, {
				projects: r.projects(),
				statuses: (id) => r.statuses(id),
				labels: r.labels(),
				fields: r.fields(),
				members: session.members(ws.id),
				reaches: (userId, projectId) =>
					session.reachable(ws.id, projectId).some((m) => m.userId === userId)
			});
		});
	});
	const placeName = $derived(
		destination.kind === 'new'
			? `a new project, ${destination.name}`
			: destination.kind === 'inbox'
				? 'the inbox'
				: (projects.find((p) => p.id === where)?.name ?? 'the project')
	);
	const counts = $derived.by(() => {
		const tasks = plan?.tasks ?? [];
		const closed = tasks.filter((t) => t.completedAt).length;
		return {
			open: tasks.length - closed,
			closed,
			comments: tasks.reduce((n, t) => n + t.comments.length, 0)
		};
	});

	let csvImport = $state<ReturnType<typeof CsvImport>>();

	// A source asked for by the address loads its reader at once.
	$effect(() => {
		if (asked && asked === app) untrack(() => choose(app));
	});

	function choose(id: SourceId) {
		app = id;
		file = null;
		made = null;
		if (id === 'github' || id === 'notion' || id === 'confluence' || reader?.app === id) return;
		loading = CSV_APPS[id]
			.load()
			.then((r) => (reader = { app: id, reader: r }))
			.catch(() =>
				toasts.error(`The ${appName} import could not be loaded. Try again when online.`)
			);
	}

	async function pickCsv(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const files = [...(input.files ?? [])];
		// A file chosen before the app's reader has loaded waits for it.
		await loading;
		await tick();
		if (!(await csvImport?.load(files))) input.value = '';
	}

	async function pick(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const f = input.files?.[0];
		file = null;
		made = null;
		if (!f) return;
		if (f.size > MAX_BYTES) {
			toasts.error('That file is over 20 MB, more than an import takes.');
			input.value = '';
			return;
		}
		try {
			const read = readIssues(await f.text());
			if (!read.entries) throw new IssueFileError('That file has no issues in it.');
			fileName = f.name;
			newName = (repoName(read.repo) ?? 'GitHub issues').slice(0, 200);
			where = 'new';
			file = read;
			const p = plan;
			if (p) announce(`Dry run: ${p.tasks.length} tasks would come in.`);
		} catch (err) {
			toasts.error(
				err instanceof IssueFileError ? err.message : 'That file could not be read as issues.'
			);
			input.value = '';
		}
	}

	async function run() {
		if (!ws || !plan) return;
		const p = plan;
		progress = { done: 0, total: p.tasks.length };
		try {
			const ids = await runImport(ws.id, p, (done, total) => (progress = { done, total }));
			const first = ids.length ? engine.replica(ws.id)?.task(ids[0]) : undefined;
			made = { ids, project: first?.projectId ?? null };
			file = null;
			toasts.show(`Imported ${ids.length} ${ids.length === 1 ? 'task' : 'tasks'}`);
		} catch (err) {
			toasts.error(err instanceof Error ? err.message : 'The import stopped.');
		} finally {
			progress = null;
		}
	}
</script>

<svelte:head><title>From a spreadsheet or another app · Mila</title></svelte:head>

<Crumb here="From a spreadsheet or another app" />

<section>
	<h2>From a spreadsheet or another app</h2>
	<p class="hint">
		Pick where your work is now. Mila says what to export there, what comes in and what stays
		behind, then shows a dry run before anything changes. Runs in your browser; up to 5,000 tasks at
		a time.
	</p>
</section>

{#if !members.length}
	<section>
		<p class="hint">Importing needs a workspace you're a member of, not a guest.</p>
	</section>
{:else}
	<section aria-labelledby="step-from">
		<h3 id="step-from" class="lbl"><span class="step" aria-hidden="true">1</span>From</h3>
		<div class="tiles" role="group" aria-label="Where it's from">
			{#each SOURCES as s (s.id)}
				<button
					type="button"
					class="tile"
					title="Import from {s.name}"
					aria-label={s.name}
					aria-describedby="source-{s.id}"
					aria-pressed={app === s.id}
					onclick={() => choose(s.id)}
					><strong>{s.name}</strong><small id="source-{s.id}">{s.short}</small></button
				>
			{/each}
		</div>
	</section>

	<section class="card" aria-labelledby="step-get">
		<h3 id="step-get" class="lbl">
			<span class="step" aria-hidden="true">2</span>Get the file from {getFrom}
		</h3>
		<dl class="kv">
			<dt>In {getFrom}</dt>
			<dd>
				{#if app === 'github'}
					{#await import('#lib/components/data/GithubSteps.svelte') then { default: GithubSteps }}
						<GithubSteps />
					{/await}
				{:else if app === 'notion'}
					{#await import('#lib/components/data/NotionSteps.svelte') then { default: NotionSteps }}
						<NotionSteps />
					{/await}
				{:else if csvApp?.steps}
					{#await csvApp.steps() then { default: Steps }}
						<Steps />
					{/await}
				{:else}
					{source.get}
				{/if}
			</dd>
			<dt>The file</dt>
			<dd>{source.file}</dd>
			<dt>Comes in</dt>
			<dd>{source.comesIn}</dd>
			<dt>Stays behind</dt>
			<dd>{source.stays}</dd>
		</dl>
		{#if app === 'github'}
			<label class="file">
				<span>Issues file (JSON)</span>
				<input type="file" accept=".json,application/json" onchange={pick} />
			</label>
		{:else if csvApp}
			{#key app}
				<label class="file">
					<span
						>{app === 'csv'
							? 'Spreadsheet file'
							: app === 'milacsv'
								? 'Mila CSV export'
								: `${appName} ${csvApp.several ? 'files' : 'file'}`} ({csvApp.kind})</span
					>
					<input type="file" accept={csvApp.accept} multiple={csvApp.several} onchange={pickCsv} />
				</label>
			{/key}
		{:else}
			<p class="hint">
				Choose the {source.fileShort} under To, once you have picked the workspace.
			</p>
		{/if}
	</section>

	<section class="card" aria-labelledby="step-to">
		<h3 id="step-to" class="lbl"><span class="step" aria-hidden="true">3</span>To</h3>
		<label class="field">
			<span>Workspace<span class="visually-hidden"> to import into</span></span>
			<select bind:value={wsId} disabled={!!progress}>
				{#each members as w (w.id)}<option value={w.id}>{w.name}</option>{/each}
			</select>
		</label>
		<p class="hint">
			Lands in {source.lands.charAt(0).toLowerCase() + source.lands.slice(1)}, unless you choose
			another place in {ws?.name ?? 'it'} below.
		</p>
		{#key wsId}
			{#if app === 'notion'}
				{#await notionScreen()}
					<p class="hint">Loading the Notion import…</p>
				{:then { default: NotionImport }}
					<NotionImport workspace={wsId} />
				{:catch}
					<p class="hint">The Notion import could not be loaded. Try again when online.</p>
				{/await}
			{:else if app === 'confluence'}
				{#await confluenceScreen()}
					<p class="hint">Loading the Confluence import…</p>
				{:then { default: ConfluenceImport }}
					<ConfluenceImport workspace={wsId} />
				{:catch}
					<p class="hint">The Confluence import could not be loaded. Try again when online.</p>
				{/await}
			{/if}
		{/key}
	</section>

	<section class="go" aria-label="Where it goes">
		<p>
			<span class="step" aria-hidden="true">4</span><strong>{appName}</strong>
			<ArrowRight size={14} aria-hidden="true" />
			<strong>{ws?.name ?? 'the workspace'}</strong>, {source.lands.charAt(0).toLowerCase() +
				source.lands.slice(1)}
		</p>
		<p class="hint">
			Check the import below once the file is read; nothing changes before you import.
		</p>
	</section>

	<section>
		<details class="glance">
			<summary>Every source at a glance</summary>
			<p class="hint">
				Assignees are matched to people in the workspace; anyone else is left off, and the dry run
				lists them.
			</p>
			<div class="scroll">
				<table>
					<thead>
						<tr>
							<th scope="col">From</th>
							<th scope="col">File</th>
							<th scope="col">Tasks</th>
							<th scope="col">Subtasks</th>
							<th scope="col">Comments</th>
							<th scope="col">Wiki pages</th>
							<th scope="col">Lands in</th>
						</tr>
					</thead>
					<tbody>
						{#each SOURCES as s (s.id)}
							<tr>
								<th scope="row">{s.name}</th>
								<td>{s.fileShort}</td>
								{#each s.has as h, i (i)}<td class:no={h === 'No'}>{h}</td>{/each}
								<td>{s.lands}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		</details>
	</section>
{/if}

{#if csvApp && loaded && ws}
	{#key app + wsId}
		<CsvImport
			bind:this={csvImport}
			dialect={loaded.dialect}
			ownLabel={csvApp.ownLabel}
			fallbackName={app === 'csv' ? 'Imported' : appName}
			recognized={loaded.recognized}
			workspace={wsId}
			ownRest={app === 'milacsv' ? 'inbox' : 'new'}
		/>
	{/key}
{/if}

{#if file && plan && ws}
	<section>
		<h2>What would come in</h2>
		<p class="hint">
			{fileName}: {file.entries}
			{file.entries === 1 ? 'entry' : 'entries'}{file.repo ? `, from ${file.repo}` : ''}.
		</p>
		<div class="where">
			<label class="field">
				<span>Put it in</span>
				<select bind:value={where} disabled={!!progress}>
					<option value="new">A new project</option>
					{#each projects as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
					<option value="inbox">The inbox</option>
				</select>
			</label>
			{#if where === 'new'}
				<label class="field">
					<span>New project's name</span>
					<input bind:value={newName} maxlength="200" disabled={!!progress} />
				</label>
			{/if}
		</div>
		<ImportPlan
			{plan}
			destination={placeName}
			item={(line) => file?.names.get(line) ?? `Entry ${line}`}
			unit={['entry', 'entries']}
		>
			<ul>
				<li>{counts.open} open and {counts.closed} closed; closed ones come in done</li>
				{#if counts.comments}
					<li>
						{counts.comments}
						{counts.comments === 1 ? 'comment' : 'comments'}, each starting with who wrote it and
						when
					</li>
				{/if}
				<li>Each task's notes start with a link back to its issue</li>
				<li>
					Pull requests, reactions and project boards are not in the file, so they stay behind
				</li>
			</ul>
		</ImportPlan>
		<div class="actions">
			<Button variant="primary" onclick={run} disabled={plan.tasks.length === 0 || !!progress}>
				<FileUp size={16} />Import {plan.tasks.length}
				{plan.tasks.length === 1 ? 'task' : 'tasks'}
			</Button>
		</div>
		<p class="hint">
			Importing the same file again makes a second copy of each task; the dry run cannot tell.
		</p>
		{#if progress}
			<p class="hint" role="status">
				<progress max={progress.total} value={progress.done}></progress>
				Imported {progress.done} of {progress.total}
			</p>
		{/if}
	</section>
{/if}

{#if made && ws}
	<ImportDone ws={ws.id} ids={made.ids} project={made.project} ontrash={() => (made = null)} />
{/if}

<style>
	.lbl {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		font-size: var(--text-xs);
		font-weight: 700;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		color: var(--text-secondary);
	}
	.step {
		display: inline-grid;
		place-items: center;
		width: 22px;
		height: 22px;
		border-radius: var(--radius-full);
		background: var(--accent-soft);
		color: var(--text-primary);
		font-size: var(--text-xs);
		font-weight: 700;
		letter-spacing: 0;
	}
	.tiles {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(170px, 1fr));
		gap: var(--space-2);
	}
	.tile {
		display: grid;
		gap: 2px;
		min-height: max(var(--tap-min), 56px);
		padding: calc(var(--space-2) - 1px) calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--button-secondary-border);
		border-radius: var(--radius-md);
		background: var(--button-secondary-bg);
		color: var(--button-secondary-text);
		font-size: var(--text-sm);
		text-align: left;
		cursor: pointer;
	}
	.tile small {
		color: var(--text-secondary);
		font-size: var(--text-xs);
	}
	.tile[aria-pressed='true'] {
		border-color: var(--accent);
		background: var(--accent-soft);
	}
	.card {
		align-content: start;
		padding: calc(var(--space-4) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--surface-1);
	}
	.kv {
		display: grid;
		grid-template-columns: max-content 1fr;
		gap: var(--space-2) var(--space-4);
		margin: 0;
		font-size: var(--text-sm);
	}
	.kv dt {
		color: var(--text-secondary);
		font-weight: 600;
	}
	.kv dd {
		margin: 0;
	}
	@media (max-width: 720px) {
		.kv {
			grid-template-columns: 1fr;
		}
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
	.where {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-3);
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
	.go {
		padding: calc(var(--space-3) - 1px) calc(var(--space-4) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		font-size: var(--text-sm);
	}
	.go p:first-child {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
	}
	.go :global(svg) {
		flex: none;
	}
	.glance summary {
		font-weight: 600;
		cursor: pointer;
	}
	.glance[open] summary {
		margin-bottom: var(--space-2);
	}
	.scroll {
		overflow-x: auto;
		margin-top: var(--space-2);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
	}
	table {
		width: 100%;
		min-width: 720px;
		border-collapse: collapse;
		font-size: var(--text-sm);
	}
	th,
	td {
		padding: calc(var(--space-2) + 1px - var(--border-width)) var(--space-3) var(--space-2);
		border-top: var(--border-width) solid var(--border);
		text-align: left;
		vertical-align: top;
	}
	thead th {
		border-top: none;
		background: var(--surface-1);
		color: var(--text-secondary);
	}
	td.no {
		color: var(--text-secondary);
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3);
	}
	progress {
		vertical-align: middle;
	}
</style>
