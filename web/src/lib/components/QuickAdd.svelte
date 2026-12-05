<script lang="ts">
	import { page } from '$app/state';
	import { weekStart } from '../dates';
	import { parseQuickAdd, quickAddProject, withoutTokens } from '../quickadd';
	import { TOKEN_LABELS } from '../quickaddTokens';
	import { session } from '../session.svelte';
	import { canOrganize } from '../roles';
	import { quickAdd } from '../sync/data';
	import { engine } from '../sync/engine.svelte';
	import { toasts } from '../toasts.svelte';
	import { ui } from '../ui.svelte';
	import Announcer from './Announcer.svelte';
	import Button from './Button.svelte';
	import HelpLink from './help/HelpLink.svelte';
	import Kbd from './Kbd.svelte';
	import ProjectSelect from './ProjectSelect.svelte';
	import Token from './help/Token.svelte';

	let dialog = $state<HTMLDialogElement>();
	let projectSelect = $state<HTMLSelectElement>();
	let text = $state('');
	// The project chosen in the list ('' for the Inbox), or null while
	// nobody has chosen one since the dialog opened.
	let picked = $state<string | null>(null);
	// The style guide gives it a sample workspace; the app, the one in view.
	let { ws: sample }: { ws?: string } = $props();
	const ws = $derived(sample ?? session.workspace?.id ?? '');
	const replica = $derived(engine.replica(ws));

	// Where the task goes when the text names no project and none is chosen:
	// the project on screen (a project, or a saved view of one), else the
	// inbox. Added from My Day, it lands in My Day too.
	const here = $derived.by(() => {
		const path = page.url.pathname;
		const project = path.match(/^\/projects\/([^/]+)/)?.[1];
		if (project) return project;
		const view = path.match(/^\/views\/([^/]+)/)?.[1];
		const of = view ? replica?.view(view)?.projectId : null;
		return of && replica?.project(of) ? of : null;
	});
	const inMyDay = $derived(page.url.pathname === '/today');

	// Read twice: where the task goes decides who it can be given to.
	const parsed = $derived.by(() => {
		const read = (members: { userId: string; name: string }[]) =>
			parseQuickAdd(text, {
				today: new Date(),
				weekStart: weekStart(),
				projects: replica?.projects() ?? [],
				labels: replica?.labels() ?? [],
				members: members.map((m) => ({ id: m.userId, name: m.name }))
			});
		const where = quickAddProject(read(session.members(ws)).projectId, picked, here);
		return read(session.reachable(ws, where));
	});
	const where = $derived(quickAddProject(parsed.projectId, picked, here));
	// A guest has no inbox: the task needs a project.
	const guest = $derived(!!session.workspace && !canOrganize(session.workspace.role));
	const needsProject = $derived(guest && !where);

	/** A project chosen in the list takes the place of one typed, so the two never disagree. */
	function choose(id: string) {
		if (parsed.projectId) text = withoutTokens(text, parsed.tokens, 'project');
		picked = id;
	}

	$effect(() => {
		if (ui.overlay === 'quickadd' && dialog && !dialog.open) {
			text = '';
			picked = null;
			dialog.showModal();
			// autofocus is not enough when a key opened it: the key's target keeps focus.
			dialog.querySelector('input')?.focus();
		} else if (ui.overlay !== 'quickadd' && dialog?.open) {
			dialog.close();
			// With nothing to go back to (focus was on the page), focus stays in the
			// closed field until the next frame, and a key pressed then is lost to it.
			if (dialog.contains(document.activeElement)) (document.activeElement as HTMLElement).blur();
		}
	});

	// Enter adds the task wherever focus is in the form: the text does it by
	// itself, and so do the project list (closed) and Syntax here. Cancel and
	// the help link keep Enter as theirs, and an open list keeps it for picking.
	// Where the browser can't say whether a list is open, the keys and the
	// pointer that open one stand in.
	let listOpen = false;
	function isOpen(select: HTMLSelectElement) {
		try {
			return select.matches(':open');
		} catch {
			return listOpen;
		}
	}
	function enterAdds(e: KeyboardEvent) {
		const t = e.target as HTMLElement;
		if (t instanceof HTMLSelectElement && e.key !== 'Enter') {
			if (e.key === ' ' || e.key === 'F4' || (e.altKey && /^Arrow(Up|Down)$/.test(e.key)))
				listOpen = true;
			else if (e.key === 'Escape' || e.key === 'Tab') listOpen = false;
			return;
		}
		if (e.key !== 'Enter' || e.isComposing || e.defaultPrevented) return;
		if (e.shiftKey || e.altKey || e.ctrlKey || e.metaKey) return;
		if (t instanceof HTMLSelectElement) {
			if (isOpen(t)) {
				listOpen = false;
				return;
			}
		} else if (t.tagName !== 'SUMMARY') return;
		e.preventDefault();
		(e.currentTarget as HTMLFormElement).requestSubmit();
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!parsed.title || !ws) return;
		if (needsProject) {
			toasts.error('Name a project with #, or open one first.');
			projectSelect?.focus();
			return;
		}
		const p = parsed;
		const to = where;
		ui.close();
		try {
			await quickAdd(
				ws,
				{ ...p, projectId: to ?? undefined },
				{ projectId: to, myDayFor: inMyDay ? session.user?.id : undefined }
			);
			toasts.show(
				`Added "${p.title}"${to ? ` to ${replica?.project(to)?.name ?? 'the project'}` : ' to the inbox'}`
			);
		} catch (err) {
			toasts.error(err instanceof Error ? err.message : 'Could not add the task.');
		}
	}
</script>

<!-- Escape frees the overlay at once (cancel). The close event comes later,
     at the next frame, and by then a key may have opened the dialog again:
     a close event on an open dialog is a stale one and changes nothing. -->
<dialog
	bind:this={dialog}
	class="quickadd"
	aria-label="Add a task"
	onclose={(e) => !e.currentTarget.open && ui.overlay === 'quickadd' && ui.close()}
	oncancel={() => ui.overlay === 'quickadd' && ui.close()}
>
	<!-- The keys and pointer are heard for the controls inside it (enterAdds). -->
	<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
	<form
		onsubmit={submit}
		onkeydown={enterAdds}
		onpointerdown={(e) => {
			if (e.target instanceof HTMLSelectElement) listOpen = !listOpen;
		}}
		onchange={() => (listOpen = false)}
		onfocusout={() => (listOpen = false)}
	>
		<!-- svelte-ignore a11y_autofocus -->
		<input
			aria-label="Quick add"
			placeholder="Call Dana tomorrow 3pm #project !high @person +label"
			bind:value={text}
			autofocus
			autocomplete="off"
		/>
		<ul class="chips" aria-live="polite">
			{#each parsed.tokens as t (t.start)}
				<li class={t.kind}><span>{TOKEN_LABELS[t.kind]}</span> {text.slice(t.start, t.end)}</li>
			{/each}
		</ul>
		<div class="where">
			<ProjectSelect
				{ws}
				value={where ?? ''}
				inbox={!guest}
				title="Choose the project the task goes in"
				onchange={choose}
				bind:select={projectSelect}
			/>
		</div>
		<!-- The rules beside the field: following a link closes quick add,
		     and it opens empty again. -->
		<details class="syntax">
			<summary title="Show what you can type to set a date, labels and more">Syntax</summary>
			<ul>
				<li><Token kind="project" text="#work" /> a project, by the start of its name</li>
				<li><Token kind="priority" text="!high" /> or <code>!1</code> to <code>!4</code></li>
				<li><Token kind="person" text="@dana" /> and <Token kind="label" text="+phone" /></li>
				<li>
					<Token kind="date" text="fri" />
					<Token kind="time" text="3pm" /> or <code>tomorrow</code>,
					<code>nov 14</code>, <code>in 3 days</code>
				</li>
				<li>
					<Token kind="repeat" text="every mon" /> or <code>daily</code>, <code>every 2 weeks</code>
				</li>
				<li>
					<Token kind="reminder" text="remind 1h before" /> or <code>remind tomorrow 9am</code>
				</li>
			</ul>
			<HelpLink topic="quick-add" onclick={() => ui.close()}>More about quick add</HelpLink>
		</details>
		<div class="foot">
			<p class="hint">
				{#if needsProject}
					Name a project with #, or open one first.
				{:else}
					<Kbd command="quickadd.add" /> to add{where
						? ` to ${replica?.project(where)?.name ?? 'the project'}`
						: ' to the inbox'}{inMyDay ? ' and My Day' : ''}
				{/if}
				<span class="esc">· <Kbd command="panel.close" /> to cancel</span>
			</p>
			<!-- A touch screen has no Escape key. -->
			<span class="cancel"
				><Button variant="ghost" size="sm" onclick={() => ui.close()}>Cancel</Button></span
			>
		</div>
	</form>
	<!-- The page's live regions are inert behind a modal dialog. -->
	{#if ui.overlay === 'quickadd'}<Announcer inDialog />{/if}
</dialog>

<style>
	.quickadd {
		width: min(560px, calc(100vw - 32px));
		margin: 15vh auto auto;
		padding: 0;
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--dialog-bg);
		color: var(--text-primary);
		box-shadow: var(--shadow-lg);
	}
	.quickadd::backdrop {
		/* With the value as written, for browsers whose ::backdrop does not inherit custom properties. */
		background: var(--scrim, oklch(0 0 0 / 0.25));
	}
	form {
		display: grid;
		gap: var(--space-2);
		padding: var(--space-3);
	}
	input {
		height: 44px;
		padding: 0 calc(var(--space-3) - 1px);
		border: var(--border-width) solid var(--input-border);
		border-radius: var(--input-radius);
		background: var(--input-bg);
		color: var(--input-text);
		font-size: var(--text-lg);
	}
	input::placeholder {
		color: var(--input-placeholder);
	}
	/* A border and a ring inside it, two pixels of accent in all. */
	input:focus-visible {
		border-color: var(--accent);
		box-shadow: inset 0 0 0 1px var(--accent);
	}
	.where {
		display: flex;
		min-width: 0;
	}
	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1);
		min-height: 24px;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.chips li {
		padding: 2px var(--space-2);
		border-radius: var(--radius-full);
		background: var(--accent-soft);
		font-size: var(--text-xs);
		font-weight: 600;
	}
	.chips span {
		color: var(--text-secondary);
		font-weight: 500;
	}
	.syntax {
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
	.syntax summary {
		width: fit-content;
		cursor: pointer;
	}
	.syntax ul {
		display: grid;
		gap: var(--space-1);
		margin: var(--space-2) 0;
		padding: 0;
		list-style: none;
	}
	.syntax li {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: var(--space-1);
	}
	.syntax code {
		font-family: var(--font-mono);
		color: var(--text-primary);
	}
	.foot {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
	}
	.hint {
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
	.cancel {
		display: none;
	}
	@media (pointer: coarse) {
		.esc {
			display: none;
		}
		.cancel {
			display: block;
		}
	}
</style>
