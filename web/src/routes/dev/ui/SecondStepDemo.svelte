<script lang="ts">
	// The style guide's sections for the second step after an email link:
	// Settings, Security's part, the QR code and recovery codes, the log's
	// entries, and Settings, Admin, Sign-in's two parts, from made-up data.
	import type { Schemas } from '#lib/api/client.js';
	import Button from '#lib/components/Button.svelte';
	import SecurityLog from '#lib/components/SecurityLog.svelte';
	import SecondStepAdmin from '#lib/components/admin/SecondStepAdmin.svelte';
	import QrCode from '#lib/components/security/QrCode.svelte';
	import RecoveryCodes from '#lib/components/security/RecoveryCodes.svelte';
	import SecondStep from '#lib/components/security/SecondStep.svelte';

	const hoursAgo = (h: number) => new Date(Date.now() - h * 3600_000).toISOString();
	const inDays = (d: number) => new Date(Date.now() + d * 864e5).toISOString();

	const status: Schemas['SecondStepStatus'] = {
		steps: [
			{ id: 'a1', kind: 'app', name: 'Phone', createdAt: hoursAgo(400), lastUsedAt: hoursAgo(3) },
			{ id: 'a2', kind: 'app', name: 'Old tablet', createdAt: hoursAgo(900) },
			{
				id: 'k1',
				kind: 'key',
				name: 'YubiKey on my keyring',
				createdAt: hoursAgo(200),
				lastUsedAt: hoursAgo(30)
			}
		],
		passkeys: 1,
		recoveryLeft: 8,
		required: true,
		pastDue: false
	};
	const none: Schemas['SecondStepStatus'] = {
		steps: [],
		passkeys: 0,
		recoveryLeft: 0,
		required: true,
		dueAt: inDays(9),
		pastDue: false
	};
	const admin: Schemas['AdminSecondStep'] = {
		rule: { who: 'everyone', days: 14 },
		people: [
			{
				id: 'p1',
				name: 'Ana',
				email: 'ana@example.com',
				isInstanceAdmin: true,
				kinds: ['app', 'passkey'],
				recoveryLeft: 9,
				required: true,
				pastDue: false
			},
			{
				id: 'p2',
				name: 'Ben',
				email: 'ben@example.com',
				isInstanceAdmin: false,
				kinds: ['passkey'],
				recoveryLeft: 0,
				required: true,
				pastDue: false
			},
			{
				id: 'p3',
				name: 'Cleo',
				email: 'cleo@example.com',
				isInstanceAdmin: false,
				kinds: [],
				recoveryLeft: 0,
				required: true,
				dueAt: inDays(5),
				pastDue: false
			},
			{
				id: 'p4',
				name: 'Dev',
				email: 'dev@example.com',
				isInstanceAdmin: false,
				kinds: [],
				recoveryLeft: 0,
				required: true,
				dueAt: inDays(-2),
				pastDue: true
			},
			{
				id: 'p5',
				name: 'Eve',
				email: 'eve@acme.example',
				isInstanceAdmin: false,
				kinds: [],
				recoveryLeft: 0,
				required: false,
				pastDue: false,
				organization: true,
				organizationLinked: true
			}
		]
	};
	const events: Schemas['SecurityEvent'][] = [
		['sign_in', 'second_step', 'app\nPhone', 1],
		['sign_in', 'second_step', 'key\nYubiKey on my keyring', 30],
		['security_key_added', '', 'YubiKey on my keyring', 200],
		['recovery_code_used', '', '8', 20],
		['sign_in', 'second_step', 'recovery', 20],
		['authenticator_added', '', 'Phone', 400],
		['second_step_reset', 'admin', 'Dana', 410],
		['reset_second_step_of', 'admin', 'Ben (ben@example.com)', 420],
		['second_step_rule', 'admin', 'everyone, 14 days', 430],
		['org_sign_in_refused', 'organization', 'Sign in with Acme', 440],
		['org_unlinked', 'admin', 'Dana', 450],
		['org_linked', 'organization', 'Sign in with Acme', 460]
	].map(([kind, method, detail, h], i) => ({
		id: `ss${i}`,
		kind: kind as Schemas['SecurityEventKind'],
		method: method as string,
		newDevice: false,
		detail: detail as string,
		ip: '203.0.113.5',
		userAgent: 'Mozilla/5.0 (X11; Linux x86_64) Chrome/130.0 Safari/537.36',
		createdAt: hoursAgo(h as number)
	}));

	// A made-up QR code's rows: its three corner squares and a pattern
	// between, enough to see how one is drawn.
	const qr = Array.from({ length: 25 }, (_, y) =>
		Array.from({ length: 25 }, (_, x) => {
			const corner = (cx: number, cy: number) => {
				const dx = x - cx;
				const dy = y - cy;
				if (dx < 0 || dy < 0 || dx > 6 || dy > 6) return null;
				const ring = Math.max(Math.abs(dx - 3), Math.abs(dy - 3));
				return ring !== 2;
			};
			const c = corner(0, 0) ?? corner(18, 0) ?? corner(0, 18);
			if (c !== null) return c ? '1' : '0';
			return (x * 7 + y * 13 + x * y) % 3 === 0 ? '1' : '0';
		}).join('')
	);
	const codes = Array.from({ length: 10 }, (_, i) =>
		['k7pq', 'm2xr', 'h9tw', 'c4vn', 'b6zs'][i % 5].concat(`-${i}a3f-x${i}m2`)
	);
	let showCodes = $state(false);
</script>

<section>
	<h2>Second step, Settings</h2>
	<p class="note">
		Settings, Security: authenticator apps, security keys and recovery codes, with the second step
		required by this Mila; and below, someone who has none yet, with the days left.
	</p>
	<div class="settings-like">
		<SecondStep sample={status} />
		<SecondStep sample={none} />
	</div>
</section>

<section>
	<h2>Second step, setting up</h2>
	<p class="note">
		The QR code an authenticator app scans, dark on light in either scheme, and the recovery codes,
		shown once.
	</p>
	<div class="wrap">
		<QrCode rows={qr} label="A sample QR code" />
		<Button onclick={() => (showCodes = true)}>Show the recovery codes</Button>
	</div>
	{#if showCodes}
		<RecoveryCodes {codes} email="you@example.com" ondone={() => (showCodes = false)} />
	{/if}
	<SecurityLog {events} />
</section>

<section>
	<h2>Second step, Admin</h2>
	<p class="note">
		Settings, Admin, Sign-in: who must use a second step, and everyone's, with Remind and Reset.
	</p>
	<div class="settings-like">
		<SecondStepAdmin sample={admin} />
	</div>
</section>

<style>
	.note {
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	.wrap {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-4);
		align-items: center;
	}
	/* What Settings' layout gives its pages. */
	.settings-like {
		display: grid;
		gap: var(--space-5);
		max-width: 760px;
	}
	.settings-like :global(section) {
		display: grid;
		gap: var(--space-3);
	}
	.settings-like :global(h2) {
		font-size: var(--text-lg);
	}
	.settings-like :global(.hint) {
		max-width: 72ch;
		font-size: var(--text-sm);
		color: var(--text-secondary);
	}
	.settings-like :global(.rows) {
		margin: 0;
		padding: 0;
		list-style: none;
		border: var(--border-width) solid var(--border);
		border-radius: var(--radius-lg);
	}
	.settings-like :global(.rows > li) {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3);
		min-height: var(--row-height);
		padding: var(--pad-y) var(--space-4);
	}
	.settings-like :global(.rows > li + li) {
		border-top: var(--border-width) solid var(--border);
	}
	.settings-like :global(.grow) {
		flex: 1;
		min-width: 160px;
	}
	.settings-like :global(.sub) {
		display: block;
		font-size: var(--text-xs);
		color: var(--text-secondary);
	}
	.settings-like :global(.badge) {
		padding: 1px var(--space-2);
		border-radius: var(--radius-full);
		background: var(--accent-soft);
		font-size: var(--text-xs);
		font-weight: 600;
	}
</style>
