<script lang="ts">
	// A folder in Files: a project's in another color.
	import Folder from '@lucide/svelte/icons/folder';
	import FolderKanban from '@lucide/svelte/icons/folder-kanban';

	let { project = false }: { project?: boolean } = $props();
</script>

<span class="folder" class:project aria-hidden="true">
	{#if project}<FolderKanban size={18} />{:else}<Folder size={18} />{/if}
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
</style>
