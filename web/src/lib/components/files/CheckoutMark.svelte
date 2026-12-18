<script lang="ts">
	// A file's check-out beside its name in lists (Files, and Used in on tasks
	// and pages): a lock and who has it, You for oneself, and since when in
	// its hover text. Nothing while nobody has it. Compact, it sits in a
	// phone row's line of details.
	import Lock from '@lucide/svelte/icons/lock';
	import { checkedOutSince, heldBy } from '../../files';
	import { session } from '../../session.svelte';

	interface Props {
		ws: string;
		file: { checkedOutBy: string | null; checkedOutAt: string | null };
		compact?: boolean;
	}

	let { ws, file, compact = false }: Props = $props();
	const held = $derived(heldBy(file, session.user?.id));
	const who = $derived(
		held === 'me' ? 'You' : file.checkedOutBy ? session.nameOf(ws, file.checkedOutBy) : ''
	);
	const says = $derived.by(() => {
		const since = checkedOutSince(file.checkedOutAt);
		const what = held === 'me' ? 'You have this checked out' : `Checked out by ${who}`;
		return since ? `${what} since ${since}` : what;
	});
</script>

{#if held}
	<span class="mark" class:mine={held === 'me'} class:compact title={says}
		><Lock size={12} aria-hidden="true" /><span class="who" aria-hidden="true">{who}</span><span
			class="visually-hidden">{says}</span
		></span
	>
{/if}

<style>
	.mark {
		position: relative;
		display: inline-flex;
		flex: none;
		align-items: center;
		gap: var(--space-1);
		max-width: 14em;
		padding: 1px var(--space-2);
		border-radius: 999px;
		background: var(--palette-amber-soft);
		color: var(--text-primary);
		font-size: var(--text-xs);
		font-weight: 600;
		line-height: 1.5;
		white-space: nowrap;
	}
	.mine {
		background: var(--accent-soft);
		color: var(--accent-text);
	}
	.compact {
		padding: 0 6px;
		font-size: 12px;
		line-height: 18px;
	}
	.who {
		overflow: hidden;
		text-overflow: ellipsis;
	}
</style>
