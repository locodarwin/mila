<script lang="ts">
	// The way back to Import and export from one of its pages.
	import { resolve } from '$app/paths';

	let { here }: { here: string } = $props();
</script>

<nav class="crumbs" aria-label="Breadcrumb">
	<a href={resolve('/(app)/settings/data')}>Import and export</a>
	<span aria-hidden="true">›</span>
	<span aria-current="page">{here}</span>
</nav>

<style>
	.crumbs {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	a {
		color: var(--accent-text);
		font-weight: 550;
	}
	a:hover {
		text-decoration: underline;
	}
</style>
