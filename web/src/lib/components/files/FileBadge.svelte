<script lang="ts">
	// A file's badge: a few letters of its extension, colored by its kind.
	// As a tile, a square the height of a phone's list row leads with.
	import { badgeOf } from '../../files';

	let { name, mime = '', tile = false }: { name: string; mime?: string; tile?: boolean } = $props();
	const badge = $derived(badgeOf(name, mime));
</script>

<span
	class="badge"
	class:plain={!badge.color}
	class:tile
	style:--chip-soft={badge.color ? `var(--palette-${badge.color}-soft)` : undefined}
	style:--chip={badge.color ? `var(--palette-${badge.color})` : undefined}
	aria-hidden="true">{badge.text}</span
>

<style>
	.badge {
		display: inline-flex;
		flex: none;
		align-items: center;
		justify-content: center;
		min-width: calc(38px * var(--ui-scale));
		height: calc(20px * var(--ui-scale));
		padding: 0 5px;
		border-left: 3px solid var(--chip);
		border-radius: var(--radius-sm);
		background: var(--chip-soft);
		color: var(--text-primary);
		font-size: calc(10.5px * var(--ui-scale));
		font-weight: 700;
		letter-spacing: 0.03em;
	}
	.plain {
		border-left-color: var(--border-strong);
		background: var(--surface-2);
	}
	.tile {
		width: 40px;
		height: 40px;
		min-width: 0;
		padding: 0 2px;
		border-left: none;
		border-bottom: 3px solid var(--chip);
		border-radius: var(--radius-md);
		font-size: 10.5px;
		overflow: hidden;
	}
	.tile.plain {
		border-bottom-color: var(--border-strong);
	}
</style>
