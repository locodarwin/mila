<script lang="ts">
	import CopyBetween from '#lib/components/data/CopyBetween.svelte';
	import { session } from '#lib/session.svelte.js';
</script>

<svelte:head><title>Copy between your workspaces · Mila</title></svelte:head>

<CopyBetween start={session.workspace?.id} />
