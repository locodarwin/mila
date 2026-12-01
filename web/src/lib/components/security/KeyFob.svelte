<script lang="ts">
	// A security key, drawn as the icons beside it are: a key with its ring.
	let { size = 16 }: { size?: number } = $props();
</script>

<svg
	width={size}
	height={size}
	viewBox="0 0 24 24"
	fill="none"
	stroke="currentColor"
	stroke-width={size > 32 ? 1.4 : 2}
	stroke-linecap="round"
	stroke-linejoin="round"
	aria-hidden="true"
>
	<rect x="7" y="2" width="10" height="13" rx="2" />
	<rect x="9" y="15" width="6" height="6" rx="1" />
	<circle cx="12" cy="8.5" r="2.2" />
</svg>
