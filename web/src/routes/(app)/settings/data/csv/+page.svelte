<script lang="ts">
	// Import a CSV file is a source of From a spreadsheet or another app now.
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';

	$effect(() => {
		const to = `${resolve('/(app)/settings/data/apps')}?from=csv${page.url.search.replace(/^\?/, '&')}`;
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- resolved, with its query
		void goto(to, { replaceState: true });
	});
</script>
