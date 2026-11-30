<script lang="ts">
	// Import and export moved to This Mila: an address from before goes on to
	// its page there, starting from this workspace.
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';

	$effect(() => {
		const to = `${resolve('/(app)/settings/data/apps')}?from=csv&workspace=${page.params.ws ?? ''}`;
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- resolved, with its query
		void goto(to, { replaceState: true });
	});
</script>
