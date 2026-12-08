<script lang="ts">
	// Settings, Admin, Editing: which in-browser editor for Word and Excel
	// files this Mila offers (MILA_EDITOR: none, WordCraft and GridCraft, or
	// Collabora Online), the setting that chose it and the lines that change
	// it, since settings stay in the server's environment. With WordCraft,
	// the versions installed against the ones pinned, Install or Update (a
	// job on the server, followed here until it ends) and Check; with
	// Collabora, Test. With none, a word on which to choose. The style
	// guide passes a sample, and nothing is asked of the server.
	import CircleAlert from '@lucide/svelte/icons/circle-alert';
	import CircleCheck from '@lucide/svelte/icons/circle-check';
	import CircleQuestionMark from '@lucide/svelte/icons/circle-question-mark';
	import { onDestroy, untrack } from 'svelte';
	import { announce } from '../../announce.svelte';
	import { api, call, messageOf, type Schemas } from '../../api/client';
	import { copyText } from '../../clipboard';
	import { editorLines, EDITOR_NAMES, secureOrigin, SELF_HOSTING } from '../../editing';
	import { relative } from '../../time';
	import Button from '../Button.svelte';

	type Status = Schemas['EditingStatus'];
	type Check = Schemas['EditorCheck'];

	interface Props {
		/** A status and a check's findings to show, for the style guide. */
		sample?: { status: Status; check?: Check };
	}

	let { sample }: Props = $props();

	let status = $state<Status | null>(untrack(() => sample?.status ?? null));
	let failure = $state('');
	let check = $state<Check | null>(untrack(() => sample?.check ?? null));
	let checkFailure = $state('');
	let checking = $state(false);
	let starting = $state(false);
	let copied = $state('');

	async function load() {
		if (sample) return;
		try {
			status = await call(api.GET('/admin/editing'));
			failure = '';
		} catch (err) {
			failure = messageOf(err);
		}
	}
	$effect(() => {
		void load();
	});

	const install = $derived(status?.wordcraft?.install);
	const running = $derived(install?.state === 'running');
	// Followed every second while an install runs, and said once it ends.
	let poll: ReturnType<typeof setInterval> | undefined;
	$effect(() => {
		if (!running || sample) return;
		poll = setInterval(async () => {
			await load();
			const now = status?.wordcraft?.install;
			if (now && now.state !== 'running') announce(now.message);
		}, 1000);
		return () => clearInterval(poll);
	});
	onDestroy(() => clearInterval(poll));

	const apps = $derived(status?.wordcraft?.apps ?? []);
	const missing = $derived(apps.some((a) => !a.installed));
	const behind = $derived(apps.some((a) => a.installed && a.installed !== a.pinned));
	const installWord = $derived(missing ? 'Install' : behind ? 'Update' : 'Install again');

	async function startInstall() {
		if (starting || running || sample) return;
		starting = true;
		check = null;
		try {
			await call(api.POST('/admin/editing/install'));
			await load();
		} catch (err) {
			failure = messageOf(err);
		} finally {
			starting = false;
		}
	}

	async function runCheck() {
		if (checking || sample) return;
		checking = true;
		check = null;
		checkFailure = '';
		try {
			check = await call(api.POST('/admin/editing/check'));
			announce(
				check.ok
					? 'Everything checked is as it should be.'
					: `${check.findings.filter((f) => f.state !== 'ok').length} things to look at.`
			);
			await load();
		} catch (err) {
			checkFailure = messageOf(err);
		} finally {
			checking = false;
		}
	}

	const lines = $derived(status ? editorLines(status) : []);

	async function copy(id: string, text: string) {
		copied = (await copyText(text)) ? id : '';
		announce(copied ? 'Copied' : 'Copying did not work here. Select the lines and copy them.');
	}

	function appState(a: Schemas['EditorApp']): string {
		if (!a.installed) return 'Not installed';
		if (a.installed !== a.pinned) return `${a.installed}, update to ${a.pinned}`;
		return `${a.installed}, up to date`;
	}

	const SOURCES: Record<string, string> = {
		MILA_EDITOR: 'Chosen by MILA_EDITOR.',
		MILA_OFFICE_ORIGIN: 'Worked out from MILA_OFFICE_ORIGIN, since MILA_EDITOR is not set.',
		MILA_COLLABORA_URL: 'Worked out from MILA_COLLABORA_URL, since MILA_EDITOR is not set.'
	};
</script>

{#snippet findings(c: Check)}
	<ul class="findings" aria-label="What the check found">
		{#each c.findings as f, i (i)}
			<li class={f.state}>
				{#if f.state === 'ok'}
					<CircleCheck size={16} aria-label="Fine" />
				{:else if f.state === 'problem'}
					<CircleAlert size={16} aria-label="A problem" />
				{:else}
					<CircleQuestionMark size={16} aria-label="Can't tell" />
				{/if}
				<span>{f.what}</span>
			</li>
		{/each}
	</ul>
{/snippet}

<section aria-labelledby="editing-heading">
	<h2 id="editing-heading">Editing Word and Excel files</h2>
	{#if failure && !status}
		<p class="problem" role="alert">{failure}</p>
	{:else if !status}
		<p class="hint">Loading…</p>
	{:else}
		<p class="now">
			This Mila's editor: <strong>{EDITOR_NAMES[status.editor]}</strong>
		</p>
		<p class="hint">
			{status.from ? SOURCES[status.from] : 'None of the editor settings is set.'}
			{#if status.ignored.length}
				Ignored, since MILA_EDITOR names the editor: {status.ignored.join(', ')}.
			{/if}
		</p>
	{/if}
</section>

{#if status?.editor === 'wordcraft' && status.wordcraft}
	{@const wc = status.wordcraft}
	<section aria-labelledby="wordcraft-heading">
		<h2 id="wordcraft-heading">WordCraft and GridCraft</h2>
		<p class="hint">
			Their address: <span class="address">{wc.origin}</span>{wc.listen
				? `, a port of their own that Mila listens on (${wc.listen})`
				: ''}.
		</p>
		{#if !secureOrigin(wc.origin)}
			<p class="warning" role="note">
				<CircleAlert size={16} aria-hidden="true" />
				<span
					>The editors are on plain HTTP. Browsers allow WebGPU and the clipboard only on HTTPS
					pages (or this computer's own address), so the editors draw more slowly and copying and
					pasting with other apps may not work. Serve Mila and the editors over HTTPS to fix it.</span
				>
			</p>
		{/if}
		<table class="apps">
			<thead>
				<tr><th scope="col">Editor</th><th scope="col">Installed</th></tr>
			</thead>
			<tbody>
				{#each apps as a (a.app)}
					<tr>
						<th scope="row">{a.name}</th>
						<td class:bad={!a.installed || a.installed !== a.pinned}>{appState(a)}</td>
					</tr>
				{/each}
			</tbody>
		</table>
		<div class="actions">
			<Button
				variant={missing || behind ? 'primary' : 'secondary'}
				aria-disabled={running || starting}
				aria-busy={running || starting}
				title="Download the versions this Mila pins from GitHub, check them and put them in place; Files offers them as soon as it's done"
				onclick={startInstall}>{installWord}</Button
			>
			<Button
				aria-disabled={checking}
				aria-busy={checking}
				title="Ask for the editors' address from the server, and see what is installed"
				onclick={runCheck}>Check</Button
			>
		</div>
		{#if install && install.state !== 'idle'}
			<p
				class:problem={install.state === 'failed'}
				class:found={install.state !== 'failed'}
				role={install.state === 'failed' ? 'alert' : 'status'}
			>
				{install.state === 'running' ? `${install.message}…` : install.message}
			</p>
		{/if}
		{#if check}{@render findings(check)}{/if}
		{#if checkFailure}<p class="problem" role="alert">{checkFailure}</p>{/if}
	</section>
{:else if status?.editor === 'collabora' && status.collabora}
	{@const c = status.collabora}
	<section aria-labelledby="collabora-heading">
		<h2 id="collabora-heading">Collabora Online</h2>
		<p class="hint">Its address: <span class="address">{c.url}</span>.</p>
		<p class="hint">
			{c.last_call
				? `Collabora last called Mila back ${relative(c.last_call)}.`
				: "Collabora hasn't called Mila back since Mila started."}
		</p>
		<div class="actions">
			<Button
				aria-disabled={checking}
				aria-busy={checking}
				title="Fetch Collabora's discovery from the server and say its version, its proof key and whether it has called Mila back"
				onclick={runCheck}>Test</Button
			>
		</div>
		{#if check}{@render findings(check)}{/if}
		{#if checkFailure}<p class="problem" role="alert">{checkFailure}</p>{/if}
	</section>
{:else if status?.editor === 'none'}
	<section aria-labelledby="choose-heading">
		<h2 id="choose-heading">Which to choose</h2>
		<ul class="choices">
			<li>
				<strong>WordCraft and GridCraft:</strong> light, and served by Mila itself. One person edits a
				file at a time, since Edit checks it out. They are young, so a file may not look or save quite
				as it does in Word or Excel.
			</li>
			<li>
				<strong>Collabora Online:</strong> several people edit a file at once. Mature, and heavier: it
				needs a server of its own beside Mila.
			</li>
			<li>
				<strong>Neither:</strong> people check a file out, change it in Word or Excel on their computer,
				and check it in with the new version.
			</li>
		</ul>
		<p class="hint">
			<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- the guide, on GitHub -->
			<a href={SELF_HOSTING} target="_blank" rel="noopener noreferrer"
				>Editing Word and Excel files in the self-hosting guide</a
			> has the steps for each.
		</p>
	</section>
{/if}

{#if status && lines.length}
	<section aria-labelledby="change-heading">
		<h2 id="change-heading">To change it</h2>
		<p class="hint">
			Settings stay in the server's environment, like Mila's others. Set the lines for the editor
			you want, then restart Mila. With Mila's compose files, the editor's name in .env sets them
			instead, and the install script asks which editor you want; the self-hosting guide has the
			steps.
		</p>
		<dl class="lines">
			{#each lines as l (l.id)}
				<dt>{l.label}</dt>
				<dd>
					<pre id="editing-lines-{l.id}">{l.text}</pre>
					<Button
						size="sm"
						title="Copy these lines"
						aria-label={`Copy the lines for ${l.label}`}
						onclick={() => copy(l.id, l.text)}>{copied === l.id ? 'Copied' : 'Copy'}</Button
					>
				</dd>
			{/each}
		</dl>
	</section>
{/if}

<style>
	.now {
		margin: 0;
	}
	.address {
		font-family: var(--font-mono);
		overflow-wrap: anywhere;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
	}
	.apps {
		width: auto;
		border-collapse: collapse;
		font-size: var(--text-sm);
	}
	.apps th,
	.apps td {
		padding: var(--space-1) var(--space-4) var(--space-1) 0;
		text-align: left;
	}
	.apps thead th {
		color: var(--text-secondary);
		font-size: var(--text-xs);
		font-weight: 600;
	}
	.apps tbody th {
		font-weight: 600;
	}
	.bad,
	.problem {
		color: var(--danger);
	}
	.problem,
	.found {
		margin: 0;
		font-size: var(--text-sm);
		overflow-wrap: anywhere;
	}
	.found {
		color: var(--text-secondary);
	}
	.warning {
		display: flex;
		gap: var(--space-2);
		align-items: flex-start;
		margin: 0;
		padding: var(--space-2) var(--space-3);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		background: var(--accent-soft);
		font-size: var(--text-sm);
	}
	.warning :global(svg) {
		flex: none;
		margin-top: 2px;
		color: var(--danger);
	}
	.findings {
		display: grid;
		gap: var(--space-1);
		margin: 0;
		padding: 0;
		list-style: none;
		font-size: var(--text-sm);
	}
	.findings li {
		display: flex;
		gap: var(--space-2);
		align-items: flex-start;
		overflow-wrap: anywhere;
	}
	.findings :global(svg) {
		flex: none;
		margin-top: 2px;
	}
	.findings .ok :global(svg) {
		color: var(--accent-text);
	}
	.findings .problem {
		color: var(--text-primary);
	}
	.findings .problem :global(svg) {
		color: var(--danger);
	}
	.findings .unknown :global(svg) {
		color: var(--text-secondary);
	}
	.choices {
		display: grid;
		gap: var(--space-2);
		margin: 0;
		padding-left: var(--space-5);
		font-size: var(--text-sm);
	}
	.lines {
		display: grid;
		gap: var(--space-2);
		margin: 0;
	}
	.lines dt {
		font-size: var(--text-sm);
		font-weight: 600;
	}
	.lines dd {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
		align-items: flex-start;
		margin: 0;
	}
	.lines pre {
		flex: 1 1 18rem;
		min-width: 0;
		margin: 0;
		padding: var(--space-2) var(--space-3);
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-md);
		background: var(--input-bg);
		font-family: var(--font-mono);
		font-size: var(--text-xs);
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
</style>
