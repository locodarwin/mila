<script lang="ts">
	// The limits on Files, which whoever runs the Mila sets: what one
	// workspace's files may hold (old versions included), and how large one
	// file may be. None by default. Files there already stay.
	import { api, call, messageOf } from '../../api/client';
	import { sizeWords } from '../../files';
	import { toasts } from '../../toasts.svelte';
	import Button from '../Button.svelte';

	const MB = 1024 * 1024;
	let workspace = $state('');
	let file = $state('');
	let loaded = $state(false);
	let saving = $state(false);

	const toMB = (n: number) => (n > 0 ? String(Math.round((n / MB) * 10) / 10) : '');
	$effect(() => {
		void call(api.GET('/admin/files'))
			.then((l) => {
				workspace = toMB(l.workspace);
				file = toMB(l.file);
				loaded = true;
			})
			.catch((err) => toasts.error(messageOf(err)));
	});

	const bytes = (s: string) => {
		const n = Number(s.trim().replace(',', '.'));
		return s.trim() && Number.isFinite(n) && n > 0 ? Math.round(n * MB) : 0;
	};
	const bad = (s: string) => s.trim() !== '' && !(Number(s.trim().replace(',', '.')) > 0);

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (bad(workspace) || bad(file)) return;
		saving = true;
		try {
			const l = await call(
				api.PUT('/admin/files', { body: { workspace: bytes(workspace), file: bytes(file) } })
			);
			workspace = toMB(l.workspace);
			file = toMB(l.file);
			toasts.show(
				l.workspace || l.file
					? `Files are limited to ${[l.workspace ? `${sizeWords(l.workspace)} a workspace` : '', l.file ? `${sizeWords(l.file)} a file` : ''].filter(Boolean).join(' and ')}`
					: 'Files have no limits'
			);
		} catch (err) {
			toasts.error(messageOf(err));
		} finally {
			saving = false;
		}
	}
</script>

<form class="limits" onsubmit={save}>
	<label>
		<span>Room for each workspace's files, in MB</span>
		<input
			inputmode="decimal"
			bind:value={workspace}
			placeholder="No limit"
			disabled={!loaded}
			aria-invalid={bad(workspace)}
		/>
	</label>
	<label>
		<span>Largest file, in MB</span>
		<input
			inputmode="decimal"
			bind:value={file}
			placeholder="No limit"
			disabled={!loaded}
			aria-invalid={bad(file)}
		/>
	</label>
	<div class="save">
		<Button type="submit" disabled={!loaded || saving || bad(workspace) || bad(file)}
			>Save limits</Button
		>
	</div>
</form>

<style>
	.limits {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-end;
		gap: var(--space-3);
	}
	label {
		display: grid;
		gap: var(--space-1);
	}
	span {
		color: var(--text-secondary);
		font-size: var(--text-sm);
		font-weight: 600;
	}
	input {
		width: 12em;
		min-height: max(var(--tap-min), 32px);
		padding: calc(var(--space-1) - 1px) calc(var(--space-2) - 1px);
		border: var(--border-width) solid var(--border-control);
		border-radius: var(--radius-sm);
		background: var(--surface-0);
		color: var(--text-primary);
	}
	input[aria-invalid='true'] {
		border-color: var(--danger);
	}
</style>
