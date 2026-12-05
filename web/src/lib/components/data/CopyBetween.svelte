<script lang="ts">
	// Copy between your workspaces (Settings, Import and export): projects,
	// the Inbox and the workspace's wiki, or single tasks and pages chosen
	// from their menus (?from=<ws>&tasks=<id>,<id> or &pages=<id>), from one
	// workspace the person is a member of into another. The server does the
	// copying (POST /copies): a check first, then the copy in the
	// background, followed here until it is done.
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import CopyIcon from '@lucide/svelte/icons/copy';
	import ListChecks from '@lucide/svelte/icons/list-checks';
	import { untrack } from 'svelte';
	import { announce } from '../../announce.svelte';
	import { api, call, messageOf, type Schemas } from '../../api/client';
	import { landingIn } from '../../places.svelte';
	import { canOrganize } from '../../roles';
	import { session } from '../../session.svelte';
	import { engine } from '../../sync/engine.svelte';
	import { toasts } from '../../toasts.svelte';
	import Button from '../Button.svelte';
	import Crumb from './Crumb.svelte';

	type Report = Schemas['CopyReport'];
	type Job = Schemas['Copy'];

	interface Props {
		/** The workspace to start from: the one picked in Settings. */
		start?: string | null;
	}
	let { start = null }: Props = $props();

	// Only workspaces the person is a member of, not a guest, take part.
	const mine = $derived(session.workspaces.filter((w) => canOrganize(w.role)));
	const query = page.url.searchParams;
	const listed = (key: string) => (query.get(key) ?? '').split(',').filter(Boolean);
	const first = untrack(() => {
		const want =
			query.get('from') ?? query.get('workspace') ?? start ?? session.workspace?.id ?? '';
		return mine.some((w) => w.id === want) ? want : (mine[0]?.id ?? '');
	});
	let from = $state(first);
	let to = $state(untrack(() => mine.find((w) => w.id !== first)?.id ?? ''));
	// Single tasks or pages, from their menus; cleared to choose projects instead.
	let tasks = $state(listed('tasks'));
	let pages = $state(listed('pages'));
	const items = $derived(tasks.length + pages.length > 0);

	const src = $derived(engine.replica(from));
	const dst = $derived(engine.replica(to));
	const fromName = $derived(mine.find((w) => w.id === from)?.name ?? 'the workspace');
	const toName = $derived(mine.find((w) => w.id === to)?.name ?? 'the other workspace');

	// What there is to choose, with counts from the copy on this device.
	const active = $derived(src?.projects() ?? []);
	const archived = $derived(src?.archivedProjects() ?? []);
	const taskCount = $derived.by(() => {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- built fresh by each run
		const n = new Map<string, number>();
		for (const t of src?.allTasks() ?? [])
			n.set(t.projectId ?? '', (n.get(t.projectId ?? '') ?? 0) + 1);
		return n;
	});
	const pageCount = $derived.by(() => {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- built fresh by each run
		const n = new Map<string, number>();
		for (const p of src?.allPages() ?? [])
			if (p.parentId) n.set(p.projectId ?? '', (n.get(p.projectId ?? '') ?? 0) + 1);
		return n;
	});
	const counted = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

	// Everything is chosen to begin with.
	let picked = $state<Record<string, boolean>>({});
	let inbox = $state(true);
	let wiki = $state(true);
	let withArchived = $state(true);
	const isPicked = (id: string) => picked[id] ?? true;
	const everything = $derived(inbox && wiki && withArchived && active.every((p) => isPicked(p.id)));
	function setEverything(on: boolean) {
		inbox = wiki = withArchived = on;
		picked = Object.fromEntries(active.map((p) => [p.id, on]));
	}
	const chosenProjects = $derived([
		...active.filter((p) => isPicked(p.id)).map((p) => p.id),
		...(withArchived ? archived.map((p) => p.id) : [])
	]);

	let into = $state('');
	let move = $state(false);

	const request = $derived<Schemas['CopyRequest']>(
		items
			? { from, to, tasks, pages, into, move }
			: everything
				? { from, to, everything: true, move }
				: { from, to, projects: chosenProjects, inbox, wiki, move }
	);
	const nothing = $derived(!items && !everything && !inbox && !wiki && chosenProjects.length === 0);

	// The words for what is chosen, by the button.
	const what = $derived.by(() => {
		if (tasks.length) return counted(tasks.length, 'task', 'tasks') + ' with their subtasks';
		if (pages.length) return counted(pages.length, 'page', 'pages') + ' with their subpages';
		if (everything) return `Everything in ${fromName}`;
		const parts = [
			...(inbox ? ['the Inbox'] : []),
			...(chosenProjects.length ? [counted(chosenProjects.length, 'project', 'projects')] : []),
			...(wiki ? ['the wiki'] : [])
		];
		return parts.length ? `${parts.join(', ')} of ${fromName}` : 'Nothing';
	});
	const titles = $derived(
		[
			...tasks.map((id) => src?.task(id)?.title),
			...pages.map((id) => {
				const p = src?.page(id);
				return p ? p.title || 'Main page' : undefined;
			})
		].map((t) => t ?? 'Not on this device yet')
	);

	let report = $state<Report | null>(null);
	let busy = $state(false);
	let job = $state<Job | null>(null);
	// Any change to what is asked takes the last check's answer away.
	$effect(() => {
		JSON.stringify(request);
		untrack(() => (report = null));
	});
	$effect(() => {
		if (to === from || !mine.some((w) => w.id === to))
			untrack(() => (to = mine.find((w) => w.id !== from)?.id ?? ''));
	});

	async function check() {
		busy = true;
		try {
			// The check answers 200 with what would come; the copy, 202 with itself.
			const r = (await call(api.POST('/copies', { body: { ...request, check: true } }))) as Report;
			report = r;
			announce(`The check: ${counted(r.copied.task ?? 0, 'task', 'tasks')} would come across.`);
		} catch (err) {
			toasts.error(messageOf(err));
		} finally {
			busy = false;
		}
	}

	async function copy() {
		busy = true;
		try {
			job = (await call(api.POST('/copies', { body: request }))) as Job;
			report = null;
			announce('Copying');
		} catch (err) {
			toasts.error(messageOf(err));
		} finally {
			busy = false;
		}
	}

	// A copy on its way is looked at every two seconds until it is done.
	$effect(() => {
		const id = job?.id;
		if (!id || job?.status === 'ready' || job?.status === 'failed') return;
		const timer = setInterval(async () => {
			try {
				const list = await call(api.GET('/me/copies'));
				const now = list.find((c) => c.id === id);
				if (now && now.status !== job?.status) {
					job = now;
					if (now.status === 'ready') announce(`Copied into ${now.toName}`);
					if (now.status === 'failed') announce('The copy failed');
				}
			} catch {
				// tried again in two seconds
			}
		}, 2000);
		return () => clearInterval(timer);
	});

	// Out of Settings, to the workspace's last place or its first.
	function openThere() {
		const ws = job?.toWorkspaceId;
		if (!ws) return;
		const to = landingIn(ws);
		session.select(ws);
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- a place of the workspace, made from resolved paths
		void goto(resolve('/(app)') + to.slice(1));
	}

	const n = (r: Record<string, number> | undefined, ...keys: string[]) =>
		keys.reduce((sum, k) => sum + (r?.[k] ?? 0), 0);

	/** What would come, in words: the counts that aren't nothing. */
	function inWords(r: Report): string {
		const parts = [
			counted(n(r.copied, 'task'), 'task', 'tasks'),
			...[
				[n(r.copied, 'comment', 'page_comment'), 'comment', 'comments'],
				[n(r.copied, 'checklist_item'), 'checklist item', 'checklist items'],
				[n(r.copied, 'attachment', 'page_attachment'), 'file', 'files'],
				[n(r.copied, 'page'), 'wiki page', 'wiki pages'],
				[n(r.copied, 'drawing_shape') ? n(r.copied, 'page_drawing') : 0, 'drawing', 'drawings']
			]
				.filter(([count]) => (count as number) > 0)
				.map(([count, one, many]) => counted(count as number, one as string, many as string))
		];
		return parts.length > 1 ? `${parts.slice(0, -1).join(', ')} and ${parts.at(-1)}` : parts[0]!;
	}
</script>

<Crumb here="Copy between your workspaces" />

<section>
	<h2>Copy between your workspaces</h2>
	<p class="hint">
		Copy projects, the Inbox, the wiki, or single tasks and pages, from one workspace you're in to
		another, on this Mila. Nothing goes through a file, and nothing is lost that a JSON export would
		keep.
	</p>
	{#if mine.length < 2}
		<p class="hint">
			Copying needs two workspaces you're a member of, not a guest. Make another from the workspace
			menu at the top of the sidebar.
		</p>
	{/if}
</section>

{#if mine.length >= 2}
	<section class="half card" aria-labelledby="copy-from">
		<h3 id="copy-from" class="lbl">From</h3>
		<label class="field">
			<span>Workspace<span class="visually-hidden"> to copy from</span></span>
			<select bind:value={from} disabled={items || busy}>
				{#each mine as w (w.id)}<option value={w.id}>{w.name}</option>{/each}
			</select>
		</label>
		{#if items}
			<div class="chosen">
				<p>
					<strong>{tasks.length ? 'Tasks' : 'Pages'} chosen</strong>, each with everything under it:
				</p>
				<ul>
					{#each titles.slice(0, 6) as t, i (i)}<li>{t}</li>{/each}
				</ul>
				{#if titles.length > 6}<p class="hint">And {titles.length - 6} more.</p>{/if}
				<button
					type="button"
					class="link"
					title="Choose whole projects, the Inbox or the wiki instead"
					onclick={() => {
						tasks = [];
						pages = [];
					}}>Choose projects instead</button
				>
			</div>
		{:else}
			<fieldset>
				<legend>What to copy</legend>
				<label class="check">
					<input
						type="checkbox"
						checked={everything}
						onchange={(e) => setEverything(e.currentTarget.checked)}
					/>Everything
				</label>
				<div class="under">
					<label class="check">
						<input type="checkbox" bind:checked={inbox} />Inbox
						<span class="sub">{counted(taskCount.get('') ?? 0, 'task', 'tasks')}</span>
					</label>
					{#each active as p (p.id)}
						<label class="check">
							<input
								type="checkbox"
								checked={isPicked(p.id)}
								onchange={(e) => (picked = { ...picked, [p.id]: e.currentTarget.checked })}
							/>{p.name}
							<span class="sub"
								>{counted(taskCount.get(p.id) ?? 0, 'task', 'tasks')}{pageCount.get(p.id)
									? `, ${counted(pageCount.get(p.id) ?? 0, 'wiki page', 'wiki pages')}`
									: ''}</span
							>
						</label>
					{/each}
					{#if archived.length}
						<label class="check">
							<input type="checkbox" bind:checked={withArchived} />Archived projects
							<span class="sub">{archived.length}</span>
						</label>
					{/if}
					<label class="check">
						<input type="checkbox" bind:checked={wiki} />Workspace wiki
						<span class="sub">{counted(pageCount.get('') ?? 0, 'page', 'pages')}</span>
					</label>
				</div>
			</fieldset>
		{/if}
	</section>

	<section class="half card" aria-labelledby="copy-to">
		<h3 id="copy-to" class="lbl">To</h3>
		<label class="field">
			<span>Workspace<span class="visually-hidden"> to copy into</span></span>
			<select bind:value={to} disabled={busy}>
				{#each mine.filter((w) => w.id !== from) as w (w.id)}<option value={w.id}>{w.name}</option
					>{/each}
			</select>
		</label>
		{#if items}
			<label class="field">
				<span>Put them in</span>
				<select bind:value={into} disabled={busy}>
					<option value="">Where they are now</option>
					{#if tasks.length}
						<option value="inbox">The Inbox</option>
						{#each dst?.projects() ?? [] as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
					{:else}
						<option value="wiki">The workspace wiki</option>
						{#each dst?.projects() ?? [] as p (p.id)}<option value={p.id}
								>The wiki of {p.name}</option
							>{/each}
					{/if}
				</select>
			</label>
			<p class="hint">
				Where they are now means a project of the same name, joined or made, the Inbox, or the
				workspace wiki.
			</p>
		{:else}
			<p class="hint">
				Each project comes as a project of its name, or joins one you have of that name; the Inbox
				joins its Inbox. Statuses, labels and fields are matched by name and made where missing.
			</p>
		{/if}
		<fieldset>
			<legend>Afterwards</legend>
			<label class="choice">
				<input type="radio" name="after" value={false} bind:group={move} />
				<span><strong>Keep the originals</strong> <span class="sub">A copy; both stay.</span></span>
			</label>
			<label class="choice">
				<input type="radio" name="after" value={true} bind:group={move} />
				<span
					><strong>Move them</strong>
					<span class="sub"
						>The originals go to {fromName}'s trash once the copy is complete, for 30 days.</span
					></span
				>
			</label>
		</fieldset>
	</section>

	<section class="card both">
		<div>
			<h3 class="lbl">Comes across</h3>
			<p>
				Tasks with their subtasks, checklists, comments, attachments, dependencies, repeats,
				reminders, dates and time logged; wiki pages with their comments and drawings; who wrote
				what, where they're in both workspaces.
			</p>
		</div>
		<div>
			<h3 class="lbl">Doesn't</h3>
			<p>
				Each task's history (it starts afresh), and its ID: links from elsewhere keep pointing at
				the originals. Assignments and time of people not in {toName}. Automations and saved views.
			</p>
		</div>
	</section>

	<section>
		<div class="go">
			<p>
				<strong>{what}</strong>
				<ArrowRight size={14} aria-hidden="true" />
				<strong>{toName}</strong>, {move ? 'originals moved to the trash' : 'originals kept'}
			</p>
			<Button
				variant={report ? 'secondary' : 'primary'}
				onclick={check}
				disabled={busy || nothing || !to}
				title="Count what would come and what wouldn't, before anything changes"
				><ListChecks size={16} />Check the copy</Button
			>
		</div>
		<p class="hint">
			Needs a connection, and to be a member (not a guest) of both. The check counts what would come
			and what wouldn't, before anything changes.
		</p>
	</section>

	{#if report}
		{@const tasksIn = report.copied.task ?? 0}
		<section aria-labelledby="copy-check">
			<h2 id="copy-check">The check</h2>
			<ul class="list">
				<li>{inWords(report)}</li>
				{#if report.joined.length}
					<li>Joins {report.joined.join(', ')} in {toName}</li>
				{/if}
				{#if report.made.length}
					<li>Makes {report.made.join(', ')} in {toName}</li>
				{/if}
				{#if n(report.copied, 'status', 'label', 'custom_field')}
					<li>
						Makes {counted(n(report.copied, 'status'), 'status', 'statuses')},
						{counted(n(report.copied, 'label'), 'label', 'labels')} and
						{counted(n(report.copied, 'custom_field'), 'field', 'fields')} that {toName} lacks
					</li>
				{/if}
				{#if report.credited}
					<li>
						{counted(report.credited, 'thing', 'things')} written by people not in {toName} become yours
					</li>
				{/if}
				{#if n(report.left, 'task_assignee')}
					<li>
						{counted(n(report.left, 'task_assignee'), 'assignment', 'assignments')} to people not in
						{toName} stay behind
					</li>
				{/if}
				{#if n(report.left, 'time_entry', 'project_time_entry')}
					<li>
						{counted(
							n(report.left, 'time_entry', 'project_time_entry'),
							'time entry',
							'time entries'
						)}
						of people not in {toName} stay behind
					</li>
				{/if}
				{#if n(report.left, 'task_dependency')}
					<li>
						{counted(n(report.left, 'task_dependency'), 'dependency', 'dependencies')} on tasks that don't
						come stay behind
					</li>
				{/if}
				{#if report.views || report.automations}
					<li>
						{counted(report.views, 'saved view', 'saved views')} and
						{counted(report.automations, 'automation', 'automations')} stay behind
					</li>
				{/if}
				{#if move}
					<li>
						{counted(report.moved, 'original goes', 'originals go')} to {fromName}'s trash after
					</li>
				{/if}
				{#if move && report.locked}
					<li>
						{counted(report.locked, 'original stays', 'originals stay')} in {fromName}, held by a
						locked page
					</li>
				{/if}
			</ul>
			<div class="go">
				<Button variant="primary" onclick={copy} disabled={busy}
					><CopyIcon size={16} />{move ? 'Copy and move' : 'Copy'}
					{counted(tasksIn, 'task', 'tasks')}{n(report.copied, 'page')
						? ` and ${counted(n(report.copied, 'page'), 'page', 'pages')}`
						: ''}</Button
				>
			</div>
		</section>
	{/if}

	{#if job}
		<section aria-labelledby="copy-job" role="status">
			<h2 id="copy-job">
				{job.status === 'ready'
					? `Copied into ${job.toName}`
					: job.status === 'failed'
						? 'The copy failed'
						: `Copying into ${job.toName}`}
			</h2>
			{#if job.status === 'ready' && job.report}
				<p class="hint">
					{counted(job.report.copied.task ?? 0, 'task', 'tasks')} and {counted(
						job.report.copied.page ?? 0,
						'page',
						'pages'
					)} came across{job.report.moved
						? `; ${counted(job.report.moved, 'original is', 'originals are')} in ${job.fromName}'s trash`
						: ''}{job.report.locked
						? `; ${counted(job.report.locked, 'original stays', 'originals stay')} in ${job.fromName}, held by a locked page`
						: ''}.
				</p>
				<div>
					<Button onclick={openThere} title="Switch to {job.toName}">Open {job.toName}</Button>
				</div>
			{:else if job.status === 'failed'}
				<p class="hint">{job.error ?? 'Try again, or tell your admin.'}</p>
			{:else}
				<p class="hint">
					It runs on the server; you can leave this page. A notification says when it's done.
				</p>
			{/if}
		</section>
	{/if}
{/if}

<style>
	.link {
		color: var(--accent-text);
		font-weight: 550;
	}
	.link {
		justify-self: start;
		padding: 0;
		border: none;
		background: none;
		font-size: var(--text-sm);
		cursor: pointer;
	}
	.link:hover {
		text-decoration: underline;
	}
	.card {
		padding: calc(var(--space-4) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--surface-1);
	}
	.lbl {
		font-size: var(--text-xs);
		font-weight: 700;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		color: var(--text-secondary);
	}
	.both {
		grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
		font-size: var(--text-sm);
	}
	.both > div {
		display: grid;
		gap: var(--space-1);
		align-content: start;
	}
	.field {
		display: grid;
		gap: var(--space-1);
		font-size: var(--text-sm);
	}
	.field > span {
		font-size: var(--text-xs);
		font-weight: 600;
		color: var(--text-secondary);
	}
	.field select {
		max-width: 24rem;
		height: max(var(--tap-min), calc(34px * var(--control-scale)));
		padding: 0 calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--input-border);
		border-radius: var(--input-radius);
		background: var(--input-bg);
		color: var(--input-text);
	}
	fieldset {
		display: grid;
		gap: var(--space-2);
		margin: 0;
		padding: 0;
		border: none;
	}
	legend {
		margin-bottom: var(--space-1);
		font-size: var(--text-xs);
		font-weight: 600;
		color: var(--text-secondary);
	}
	.under {
		display: grid;
		gap: var(--space-2);
		padding-left: var(--space-5);
	}
	.check,
	.choice {
		display: flex;
		align-items: flex-start;
		gap: var(--space-2);
		font-size: var(--text-sm);
		cursor: pointer;
	}
	.check .sub {
		display: inline;
		margin-left: auto;
		padding-left: var(--space-2);
	}
	.check input,
	.choice input {
		flex: none;
		width: max(var(--tap-min), 16px);
		height: max(var(--tap-min), 16px);
		margin: 2px 0 0;
	}
	.chosen {
		display: grid;
		gap: var(--space-2);
		font-size: var(--text-sm);
	}
	.chosen ul,
	.list {
		margin: 0;
		padding-left: var(--space-5);
		font-size: var(--text-sm);
	}
	.go {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-3);
		padding: calc(var(--space-3) - 1px) calc(var(--space-4) - 1px);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		font-size: var(--text-sm);
	}
	.go :global(svg) {
		flex: none;
		vertical-align: -2px;
	}
</style>
