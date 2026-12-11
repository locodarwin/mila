import { expect, test } from '@playwright/test';
import { OWNER, SIGNED_OUT, newPerson } from './helpers';

test.use({ storageState: OWNER });

// A Chromium virtual authenticator stands in for a phone or security key.
test('add a passkey, then sign in with it', async ({ browser }) => {
	const { context, page: kim } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Kim');
	const cdp = await context.newCDPSession(kim);
	await cdp.send('WebAuthn.enable');
	await cdp.send('WebAuthn.addVirtualAuthenticator', {
		options: {
			protocol: 'ctap2',
			transport: 'internal',
			hasResidentKey: true,
			hasUserVerification: true,
			isUserVerified: true,
			automaticPresenceSimulation: true
		}
	});

	await kim.goto('/settings/security');
	await kim.getByRole('button', { name: 'Add a passkey' }).click();
	const keys = kim.getByRole('list', { name: 'Passkeys' });
	await expect(keys.getByRole('listitem')).toHaveCount(1);
	await expect(keys).toContainText('Chrome');

	// Sign out on this device, then back in with no email at all.
	const current = kim
		.getByRole('list', { name: 'Signed-in devices' })
		.getByRole('listitem')
		.filter({ hasText: 'This device' });
	await current.getByRole('button', { name: 'Sign out' }).click();
	await expect(kim).toHaveURL(/\/login/);
	await kim.getByRole('button', { name: 'Sign in with a passkey' }).click();
	await expect(kim.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();

	await kim.goto('/settings/security');
	await expect(keys).toContainText('last used');
	await context.close();
});

// A passkey must check it's the person (a PIN, a fingerprint), never only
// that someone holds it. One made before Mila asked for that, on a security
// key with no PIN, is refused, pointing to the email link and a PIN.
test('a passkey on a key with no PIN is refused', async ({ browser }) => {
	const { context, page: lou } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Lou');
	const cdp = await context.newCDPSession(lou);
	await cdp.send('WebAuthn.enable');
	const key = {
		protocol: 'ctap2',
		transport: 'usb',
		hasResidentKey: true,
		automaticPresenceSimulation: true
	} as const;
	const withPin = await cdp.send('WebAuthn.addVirtualAuthenticator', {
		options: { ...key, hasUserVerification: true, isUserVerified: true }
	});
	await lou.goto('/settings/security');
	const adding = lou.waitForResponse((r) => r.url().endsWith('/api/v1/me/passkeys/begin'));
	await lou.getByRole('button', { name: 'Add a passkey' }).click();
	const asked = (await (await adding).json()).options.publicKey.authenticatorSelection;
	expect(asked.userVerification).toBe('required');
	await expect(lou.getByRole('list', { name: 'Passkeys' }).getByRole('listitem')).toHaveCount(1);

	// The same passkey on a key that has no PIN, so it can't check who holds it.
	const { credentials } = await cdp.send('WebAuthn.getCredentials', withPin);
	await cdp.send('WebAuthn.removeVirtualAuthenticator', withPin);
	const noPin = await cdp.send('WebAuthn.addVirtualAuthenticator', {
		options: { ...key, hasUserVerification: false }
	});
	for (const credential of credentials) {
		await cdp.send('WebAuthn.addCredential', { ...noPin, credential });
	}

	await lou
		.getByRole('list', { name: 'Signed-in devices' })
		.getByRole('listitem')
		.filter({ hasText: 'This device' })
		.getByRole('button', { name: 'Sign out' })
		.click();
	await expect(lou).toHaveURL(/\/login/);
	// Mila asks the browser to have the key check the person.
	const begun = lou.waitForResponse((r) => r.url().endsWith('/api/v1/auth/passkey/begin'));
	await lou.getByRole('button', { name: 'Sign in with a passkey' }).click();
	const ceremony = await (await begun).json();
	expect(ceremony.options.publicKey.userVerification).toBe('required');
	await expect(lou.getByText(/email link.*PIN/)).toBeVisible();
	await expect(lou).toHaveURL(/\/login/);
	await context.close();
});
