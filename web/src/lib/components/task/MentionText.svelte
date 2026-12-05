<script lang="ts">
	import { goto } from '$app/navigation';
	import { appAddress } from '../../links';
	import { commentParts, SECTION_MARK } from '../../mentions';
	import { openTask } from '../../taskLink';
	import { botTitle } from '../../bots';

	interface Props {
		body: string;
		/** A mentioned person's name now; the name stored with the mention otherwise. */
		nameOf?: (userId: string) => string | undefined;
		/** A mentioned bot, with its owner's name; undefined for a person. */
		botOf?: (userId: string) => { owner?: string } | undefined;
		/** A task or page's title now, if this person can open it. */
		titleOf?: (target: { kind: 'page' | 'task'; id: string }) => string | undefined;
	}

	let {
		body,
		nameOf = () => undefined,
		botOf = () => undefined,
		titleOf = () => undefined
	}: Props = $props();
	const parts = $derived(commentParts(body));

	/** A reference's words: the title now, with the section it was made with. */
	function words(label: string, href: string, title: string): string {
		const section = href.includes('#') ? label.split(SECTION_MARK).pop() : undefined;
		return section ? title + SECTION_MARK + section : title;
	}

	/**
	 * An address of this Mila opens in the app, in this tab: a task's own over
	 * the page, anything else by going there. A click that asks for a new tab
	 * or window gets one, as for any link.
	 */
	function follow(e: MouseEvent, to: { path: string; task: string | null }) {
		if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
		e.preventDefault();
		if (to.task) void openTask(to.task);
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- an address of this Mila, from its own origin
		else void goto(to.path);
	}
</script>

<!-- One line of markup: the text keeps its own white space. -->
<!-- eslint-disable svelte/no-navigation-without-resolve -- a reference's address is the app's own, made by pageHref or taskHref; a web address is this Mila's own or someone else's -->
{#each parts as part, i (i)}{#if 'userId' in part}{@const bot = botOf(part.userId)}<span
			class="mention"
			>@{nameOf(part.userId) ?? part.name}{#if bot}&nbsp;<span
					class="bot"
					title={botTitle(bot.owner)}>Bot</span
				>{/if}</span
		>{:else if 'url' in part}{@const own = appAddress(part.url)}{#if own}<a
				href={part.url}
				onclick={(e) => follow(e, own)}>{part.url}</a
			>{:else}<a href={part.url} target="_blank" rel="noopener noreferrer nofollow">{part.url}</a
			>{/if}{:else if 'target' in part}{@const title = titleOf(
			part.target
		)}{#if title === undefined}<span class="unknown"
				>{part.target.kind === 'task' ? 'a task' : 'a page'}</span
			>{:else if part.target.kind === 'task'}{@const id = part.target.id}<a
				href={part.href}
				onclick={(e) => {
					e.preventDefault();
					void openTask(id);
				}}>{words(part.label, part.href, title)}</a
			>{:else}<a href={part.href}>{words(part.label, part.href, title)}</a
			>{/if}{:else}{part.text}{/if}{/each}

<style>
	.bot {
		font-size: 0.75em;
		font-weight: 600;
		color: var(--text-secondary);
		text-transform: uppercase;
		letter-spacing: 0.03em;
	}
	.mention {
		padding: 0 var(--space-1);
		border-radius: var(--radius-sm);
		background: var(--accent-soft);
		color: var(--text-primary);
		font-weight: 550;
		white-space: nowrap;
	}
	a {
		color: var(--accent-text);
		text-decoration: underline;
		overflow-wrap: anywhere;
	}
	.unknown {
		color: var(--text-secondary);
		font-style: italic;
	}
</style>
