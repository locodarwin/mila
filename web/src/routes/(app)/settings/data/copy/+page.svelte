<script lang="ts">
	import CopyBetween from '#lib/components/data/CopyBetween.svelte';
	import { settingsWorkspace } from '#lib/settingsWorkspace.svelte.js';
</script>

<svelte:head><title>Copy between your workspaces · Mila</title></svelte:head>

<CopyBetween start={settingsWorkspace()?.id} />
