<script lang="ts">
	// A QR code the server worked out, a row of 0s and 1s at a time, drawn
	// here with four modules of quiet room around it. Dark on light in either
	// scheme: some phones' scanners read no other way round.
	let { rows, label }: { rows: string[]; label: string } = $props();
	const size = $derived(rows.length + 8);
	const path = $derived(
		rows
			.flatMap((row, y) => [...row].map((c, x) => (c === '1' ? `M${x + 4} ${y + 4}h1v1h-1z` : '')))
			.join('')
	);
</script>

<svg
	class="qr"
	viewBox="0 0 {size} {size}"
	role="img"
	aria-label={label}
	shape-rendering="crispEdges"
>
	<rect class="light" width={size} height={size} />
	<path class="dark" d={path} />
</svg>

<style>
	.qr {
		flex: none;
		width: 184px;
		height: 184px;
		border-radius: var(--radius-md);
	}
	.light {
		fill: var(--surface-0);
	}
	.dark {
		fill: var(--text-primary);
	}
	:global([data-scheme='dark']) .light {
		fill: var(--text-primary);
	}
	:global([data-scheme='dark']) .dark {
		fill: var(--surface-0);
	}
</style>
