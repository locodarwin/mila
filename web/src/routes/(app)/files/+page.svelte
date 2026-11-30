<script lang="ts">
	// Workspace Files: the workspace's own folders and files, and Projects,
	// a folder per project, which is that project's Files tab too. Where it
	// is and the file open are in the address: ?folder=<id> and ?file=<id>.
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Files from '#lib/components/files/Files.svelte';
	import { session } from '#lib/session.svelte.js';

	const ws = $derived(session.workspace?.id ?? '');

	function go(to: { folder?: string | null; file?: string | null }) {
		const u = new URL(page.url.href);
		for (const [key, value] of Object.entries(to)) {
			if (value) u.searchParams.set(key, value);
			else u.searchParams.delete(key);
		}
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- same page, new query
		return goto(u, { reset: false });
	}
</script>

<svelte:head><title>Workspace Files · Mila</title></svelte:head>

{#if ws}
	<div class="frame" data-screen>
		<Files
			{ws}
			projectId={null}
			folder={page.url.searchParams.get('folder')}
			file={page.url.searchParams.get('file')}
			{go}
		/>
	</div>
{/if}

<style>
	/* One screen tall, less what the layout puts over it. */
	.frame {
		height: calc(100% - var(--above, 0px));
		min-height: 0;
		overflow-y: auto;
	}
</style>
