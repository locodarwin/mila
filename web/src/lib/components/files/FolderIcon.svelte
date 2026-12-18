<script lang="ts">
	// A folder in Files: a project's in another color. As a tile, a square
	// the height of a phone's list row leads with.
	import Folder from '@lucide/svelte/icons/folder';
	import FolderKanban from '@lucide/svelte/icons/folder-kanban';

	let { project = false, tile = false }: { project?: boolean; tile?: boolean } = $props();
</script>

<span class="folder" class:project class:tile aria-hidden="true">
	{#if project}<FolderKanban size={tile ? 22 : 18} />{:else}<Folder size={tile ? 22 : 18} />{/if}
</span>

<style>
	.folder {
		display: inline-flex;
		flex: none;
		justify-content: center;
		min-width: calc(38px * var(--ui-scale));
		color: var(--palette-teal);
	}
	.project {
		color: var(--palette-amber);
	}
	.tile {
		align-items: center;
		width: 40px;
		height: 40px;
		min-width: 0;
		border-radius: var(--radius-md);
		background: var(--palette-teal-soft);
	}
	.tile.project {
		background: var(--palette-amber-soft);
	}
</style>
