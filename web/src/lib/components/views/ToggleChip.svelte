<script lang="ts">
	// A choice that is on or off: the filter's chips, a field condition's
	// choices and the Display panel's Show. A soft pill at rest, the accent
	// when on, with a check (or a dash for "some of it") as well as the
	// color, so color alone never says which are on.
	import Check from '@lucide/svelte/icons/check';
	import Minus from '@lucide/svelte/icons/minus';
	import type { Snippet } from 'svelte';

	interface Props {
		pressed: boolean | 'mixed';
		title?: string;
		onclick: () => void;
		children: Snippet;
	}

	let { pressed, title, onclick, children }: Props = $props();
</script>

<button type="button" class="chip" aria-pressed={pressed} {title} {onclick}
	>{#if pressed === 'mixed'}<Minus size={12} />{:else if pressed}<Check
			size={12}
		/>{/if}{@render children()}</button
>

<style>
	.chip {
		display: inline-flex;
		align-items: center;
		gap: 3px;
		min-height: max(var(--tap-min), calc(26px * var(--control-scale)));
		padding: 0 calc(var(--space-2) + 2px);
		border: var(--border-width) solid transparent;
		border-radius: var(--radius-full);
		background: var(--surface-3);
		color: var(--text-primary);
		font-size: var(--text-sm);
		line-height: 1.2;
		cursor: pointer;
		transition:
			background-color var(--dur-micro) var(--ease),
			border-color var(--dur-micro) var(--ease);
	}
	.chip:hover {
		border-color: var(--border-strong);
	}
	.chip[aria-pressed='true'],
	.chip[aria-pressed='mixed'] {
		border-color: var(--accent);
		background: var(--accent-soft);
		color: var(--text-primary);
	}
	.chip[aria-pressed='true']:hover,
	.chip[aria-pressed='mixed']:hover {
		border-color: var(--accent-hover);
	}
	.chip :global(svg) {
		flex: none;
	}
</style>
