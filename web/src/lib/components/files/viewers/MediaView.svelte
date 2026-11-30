<script lang="ts">
	// Audio and video, in the browser's own player, where it can play them.
	let {
		src,
		name,
		video,
		onfail
	}: { src: string; name: string; video: boolean; onfail?: () => void } = $props();
</script>

<div class="media">
	{#if video}
		<!-- a file's own captions, when it has them, come with it -->
		<!-- svelte-ignore a11y_media_has_caption -->
		<video {src} controls preload="metadata" aria-label={name} onerror={() => onfail?.()}></video>
	{:else}
		<audio {src} controls preload="metadata" aria-label={name} onerror={() => onfail?.()}></audio>
	{/if}
</div>

<style>
	.media {
		display: grid;
		flex: 1;
		place-items: center;
		height: 100%;
		min-height: 0;
		padding: var(--space-4);
		background: var(--surface-1);
	}
	video {
		max-width: 100%;
		max-height: 100%;
	}
	audio {
		width: min(560px, 100%);
	}
</style>
