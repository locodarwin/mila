import { expect, test, type Locator, type Page } from '@playwright/test';
import { axe, settle } from './axe';
import { appCode } from './fixtures/totp';
import { SIGNED_OUT, emailTo, linkFromEmail, newPerson } from './helpers';
import { addApp, emailLink, recordWebAuthn, webauthnCalls } from './fixtures/secondstep';

// The second step after an email link: an authenticator app's code, a
// recovery code, or a passkey. Whether this Mila requires one is in
// secondstep.last.ts, which runs after everything else: it changes how
// everyone signs in.

/** Signs out this device from Settings, Security's list of devices. */
async function signOutHere(page: Page) {
	await page.goto('/settings/security');
	await page
		.getByRole('list', { name: 'Signed-in devices' })
		.getByRole('listitem')
		.filter({ hasText: 'This device' })
		.getByRole('button', { name: 'Sign out' })
		.click();
	await expect(page).toHaveURL(/\/login/);
}

test('an authenticator app as the second step, and a recovery code', async ({ browser }) => {
	const { page, context, email } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Tove');
	const { secret, codes } = await addApp(page, 'Phone');
	const section = page.getByRole('region', { name: 'Second step' });
	await expect(section.locator('.pill').first()).toHaveText('On');
	await expect(section.getByRole('listitem').filter({ hasText: 'Phone' })).toBeVisible();
	await expect(section.getByText('10 of 10 left')).toBeVisible();
	await expect(page.getByRole('list', { name: 'Recent activity' })).toContainText(
		'Added the authenticator app Phone'
	);

	// Another browser: the link asks for the code, then signs in.
	const laptop = await browser.newContext(SIGNED_OUT);
	const step = await emailLink(laptop, email);
	await expect(step.getByRole('heading', { name: 'One more step' })).toBeVisible();
	await expect(step.getByText(`Signing in as ${email}`)).toBeVisible();
	await axe(step);
	await step.getByLabel('Code', { exact: true }).fill('000000');
	await step.getByRole('button', { name: 'Continue' }).click();
	await expect(step.getByText("That code didn't work")).toBeVisible();
	await step.getByLabel('Code', { exact: true }).fill(appCode(secret, 1));
	await step.getByRole('button', { name: 'Continue' }).click();
	await expect(step.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();

	// A third: a recovery code instead, which then is used up.
	const phone = await browser.newContext(SIGNED_OUT);
	const other = await emailLink(phone, email);
	await other.getByRole('button', { name: 'Use a recovery code' }).click();
	await other.getByLabel('Recovery code').fill(codes[0].toUpperCase());
	await other.getByRole('button', { name: 'Continue' }).click();
	await expect(other.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();
	await emailTo(email, /recovery code signed in/);

	await page.reload();
	await expect(section.getByText('9 of 10 left')).toBeVisible();
	const log = page.getByRole('list', { name: 'Recent activity' });
	await expect(log).toContainText('Signed in with an email link and the authenticator app Phone');
	await expect(log).toContainText('Signed in with an email link and a recovery code');

	// Removing it, twice to confirm, turns the second step off.
	const app = section.getByRole('listitem').filter({ hasText: 'Phone' });
	await app.getByRole('button', { name: 'Remove' }).click();
	await app.getByRole('button', { name: 'Confirm remove' }).click();
	await expect(section.locator('.pill').first()).toHaveText('Off');
	await expect(section.getByText('Come with your first second step')).toBeVisible();
	const again = await emailLink(await browser.newContext(SIGNED_OUT), email);
	await expect(again.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();
	for (const c of [context, laptop, phone, again.context()]) await c.close();
});

test('the second step ends after five tries, and with too much time', async ({ browser }) => {
	const { page, context, email } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Five');
	await addApp(page, 'Phone');
	const step = await emailLink(await browser.newContext(SIGNED_OUT), email);
	const tryCode = async () => {
		await step.getByLabel('Code', { exact: true }).fill('999999');
		await Promise.all([
			step.waitForResponse((r) => r.url().endsWith('/auth/second-step/code')),
			step.getByRole('button', { name: 'Continue' }).click()
		]);
	};
	for (let i = 0; i < 5; i++) await tryCode();
	await expect(step.getByText("That code didn't work")).toBeVisible();
	await tryCode();
	await expect(step.getByRole('heading', { name: 'Sign in again' })).toBeVisible();
	await expect(step.getByText('Open a new sign-in link')).toBeVisible();
	// Its page on its own, the cookie gone or not, says the same.
	await step.goto('/auth/step');
	await expect(step.getByRole('heading', { name: 'Sign in again' })).toBeVisible();
	await context.close();
	await step.context().close();
});

// The way a person goes: set up the app, sign out, ask for a link on the
// same device, open it, and get no session until the code.
test('signed out, the email link asks for the code before signing in', async ({ browser }) => {
	const { page, context, email } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Otto');
	const { secret } = await addApp(page, 'Phone');
	await signOutHere(page);
	await page.getByLabel('Email').fill(email);
	await page.getByRole('button', { name: 'Email me a sign-in link' }).click();
	await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();
	await page.goto(await linkFromEmail(email));
	await expect(page.getByRole('heading', { name: 'One more step' })).toBeVisible();
	await expect(page.getByText('Enter the 6-digit code from your authenticator app.')).toBeVisible();
	// The link alone signed nobody in.
	expect((await page.request.get('/api/v1/me')).status()).toBe(401);
	await page.getByLabel('Code', { exact: true }).fill(appCode(secret, 1));
	await page.getByRole('button', { name: 'Continue' }).click();
	await expect(page.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();
	expect((await page.request.get('/api/v1/me')).status()).toBe(200);
	await context.close();
});

// Signing in with the address and a code from the app, no email: a wrong
// code and an address with no account get the same answer, the right one
// signs in, and the email link's page offers the code too.
test('signing in with an authenticator app code alone', async ({ browser }) => {
	const { page, context, email } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Ines');
	const { secret } = await addApp(page, 'Phone');
	await signOutHere(page);
	const refused = "That code didn't work. Check the app, or use the email link.";

	await page.getByLabel('Email').fill(email);
	await page.getByRole('button', { name: 'Use my authenticator app' }).click();
	const code = page.getByLabel('Code from your authenticator app');
	await expect(code).toBeFocused();
	await expect(code).toHaveAttribute('autocomplete', 'one-time-code');
	await expect(code).toHaveAttribute('inputmode', 'numeric');
	await axe(page);
	const wrong = [-1, 0, 1].some((s) => appCode(secret, s) === '000000') ? '000001' : '000000';
	await code.fill(wrong);
	await page.getByRole('button', { name: 'Continue' }).click();
	await expect(page.locator('p.error')).toHaveText(refused);
	// An address with no account: the same words.
	await page.getByLabel('Email').fill(`nobody-${Date.now()}@example.com`);
	await code.fill(appCode(secret, 1));
	await page.getByRole('button', { name: 'Continue' }).click();
	await expect(page.locator('p.error')).toHaveText(refused);
	await page.getByLabel('Email').fill(email);
	await page.getByRole('button', { name: 'Continue' }).click();
	await expect(page.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();
	await page.goto('/settings/security');
	const activity = page.getByRole('list', { name: 'Recent activity' });
	await expect(activity).toContainText('Signed in with the authenticator app Phone');
	// The wrong code before it is in the log too.
	await expect(activity).toContainText(
		'1 wrong authenticator app code was tried for your address before this sign-in'
	);
	// One code alone can't change how the account signs in: signing in
	// again offers the email link and passkeys, not the code.
	await page.getByRole('button', { name: 'Add an authenticator app' }).click();
	await expect(
		page.getByText("a code from your authenticator app alone isn't enough").first()
	).toBeVisible();
	await page.getByRole('button', { name: 'Sign in again' }).click();
	await expect(page.getByRole('heading', { name: 'Sign in again' })).toBeVisible();
	await expect(page.getByLabel('Email')).toHaveValue(email);
	await expect(page.getByRole('button', { name: 'Use my authenticator app' })).toHaveCount(0);

	// Back to the link from the code, and to the code from the sent link.
	const laptop = await browser.newContext(SIGNED_OUT);
	const other = await laptop.newPage();
	await other.goto('/login');
	await other.getByLabel('Email').fill(email);
	await other.getByRole('button', { name: 'Use my authenticator app' }).click();
	await other.getByRole('button', { name: 'Email me a sign-in link instead' }).click();
	await other.getByRole('button', { name: 'Email me a sign-in link', exact: true }).click();
	await expect(other.getByRole('heading', { name: 'Check your email' })).toBeVisible();
	await other.getByRole('button', { name: 'Use its code instead' }).click();
	await expect(other.getByLabel('Code from your authenticator app')).toBeFocused();
	await expect(other.getByLabel('Email')).toHaveValue(email);
	await context.close();
	await laptop.close();
});

// A Chromium virtual authenticator stands in for a phone or security key.
test('a passkey works as the second step', async ({ browser }) => {
	const { page, context, email } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Pia');
	await recordWebAuthn(context);
	const cdp = await context.newCDPSession(page);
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
	// The app first: once there is a passkey, changing how the account signs
	// in needs a sign-in with one.
	await addApp(page, 'Phone');
	await page.getByRole('button', { name: 'Add a passkey' }).click();
	await expect(page.getByRole('list', { name: 'Passkeys' }).getByRole('listitem')).toHaveCount(1);

	// Signed out here, the email link then asks, and the passkey answers.
	await signOutHere(page);
	await page.getByLabel('Email').fill(email);
	await page.getByRole('button', { name: 'Email me a sign-in link' }).click();
	await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();
	await page.goto(await linkFromEmail(email));
	await expect(page.getByRole('heading', { name: 'One more step' })).toBeVisible();
	await page.getByRole('button', { name: 'Use a passkey instead' }).click();
	await expect(page.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();
	// The passkey's request lists the passkey alone, with no hint of a key.
	const asked = (await webauthnCalls(page)).filter((c) => c.kind === 'get');
	expect(asked).toEqual([{ kind: 'get', userVerification: 'preferred', allowed: 1 }]);
	await page.goto('/settings/security');
	await expect(page.getByRole('list', { name: 'Recent activity' })).toContainText(
		'Signed in with an email link and the passkey'
	);
	await context.close();
});

// A security key, as a YubiKey with no PIN and no room for passkeys: kept
// as a credential the key doesn't store, so it is only ever the second step.
// The browser is told it is a key (cross-platform, the security-key hint),
// so it asks for one rather than offering to save a passkey.
test('a security key as the second step', async ({ browser }) => {
	const { page, context, email } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Yuki');
	await recordWebAuthn(context);
	const cdp = await context.newCDPSession(page);
	await cdp.send('WebAuthn.enable');
	const { authenticatorId } = await cdp.send('WebAuthn.addVirtualAuthenticator', {
		options: {
			protocol: 'ctap2',
			transport: 'usb',
			hasResidentKey: false,
			hasUserVerification: false,
			automaticPresenceSimulation: true
		}
	});
	await page.goto('/settings/security');
	await page.getByRole('button', { name: 'Add a security key' }).click();
	const dialog = page.getByRole('dialog', { name: 'Add a security key' });
	await dialog.getByLabel('Name it (optional)').fill('YubiKey');
	await dialog.getByRole('button', { name: 'Add' }).click();
	const saved = page.getByRole('dialog', { name: 'Save your recovery codes' });
	await saved.getByText("I've saved them").click();
	await saved.getByRole('button', { name: 'Done' }).click();
	expect(await webauthnCalls(page)).toEqual([
		{
			kind: 'create',
			hints: ['security-key'],
			attachment: 'cross-platform',
			residentKey: 'discouraged',
			userVerification: 'discouraged'
		}
	]);
	const section = page.getByRole('region', { name: 'Second step' });
	await expect(section.getByRole('listitem').filter({ hasText: 'YubiKey' })).toBeVisible();
	await expect(page.getByRole('list', { name: 'Recent activity' })).toContainText(
		'Added the security key YubiKey'
	);
	// The key keeps nothing of it: it can't be found without Mila naming it.
	const { credentials } = await cdp.send('WebAuthn.getCredentials', { authenticatorId });
	expect(credentials.map((c) => c.isResidentCredential)).toEqual([false]);

	// Signed out, the email link asks for the key.
	await signOutHere(page);
	await page.getByLabel('Email').fill(email);
	await page.getByRole('button', { name: 'Email me a sign-in link' }).click();
	await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();
	await page.goto(await linkFromEmail(email));
	await expect(page.getByRole('heading', { name: 'Touch your security key' })).toBeVisible();
	await axe(page);
	// The link alone signed nobody in.
	expect((await page.request.get('/api/v1/me')).status()).toBe(401);
	await page.getByRole('button', { name: 'Use my security key' }).click();
	await expect(page.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();
	const asked = (await webauthnCalls(page)).filter((c) => c.kind === 'get');
	expect(asked).toEqual([
		{ kind: 'get', hints: ['security-key'], userVerification: 'discouraged', allowed: 1 }
	]);
	await page.goto('/settings/security');
	await expect(page.getByRole('list', { name: 'Recent activity' })).toContainText(
		'Signed in with an email link and the security key YubiKey'
	);
	await context.close();
});

type Box = { x: number; y: number; width: number; height: number };

test("adding an authenticator app: the dialog's fields sit apart, inside it", async ({
	browser
}, info) => {
	const { page, context } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Wren');
	await page.goto('/settings/security');
	const box = async (l: Locator) => (await l.boundingBox())!;
	const inside = (inner: Box, outer: Box) => {
		expect(inner.x).toBeGreaterThanOrEqual(outer.x - 0.5);
		expect(inner.x + inner.width).toBeLessThanOrEqual(outer.x + outer.width + 0.5);
	};
	const bottom = (b: Box) => b.y + b.height;
	for (const colorScheme of ['light', 'dark'] as const) {
		await page.emulateMedia({ colorScheme });
		await page.getByRole('button', { name: 'Add an authenticator app' }).click();
		const dialog = page.getByRole('dialog', { name: 'Add an authenticator app' });
		await expect(
			dialog.getByRole('img', { name: 'QR code for your authenticator app' })
		).toBeVisible();
		// On a phone the dialog slides up as a sheet: measure it once it has.
		await settle(page);
		const frame = await box(dialog.locator('form'));
		const link = await box(
			dialog.getByRole('link', { name: 'Open in an authenticator app on this device' })
		);
		const code = await box(dialog.locator('label').filter({ hasText: 'Code from the app' }));
		const name = await box(dialog.locator('label').filter({ hasText: 'Name it (optional)' }));
		const cancel = await box(dialog.getByRole('button', { name: 'Cancel' }));
		const turnOn = await box(dialog.getByRole('button', { name: 'Turn it on' }));
		for (const b of [link, code, name, cancel, turnOn]) inside(b, frame);
		// Each input fits its own label's column.
		inside(await box(dialog.getByLabel('Code from the app')), code);
		inside(await box(dialog.getByLabel('Name it (optional)')), name);
		if (info.project.name === 'phone') {
			// One above the other in a narrow dialog.
			expect(name.y - bottom(code)).toBeGreaterThanOrEqual(8);
		} else {
			// Side by side, with a gap between.
			expect(name.y).toBe(code.y);
			expect(name.x - (code.x + code.width)).toBeGreaterThanOrEqual(12);
		}
		// Room between the link and the fields, and the fields and the buttons.
		expect(code.y - bottom(link)).toBeGreaterThanOrEqual(12);
		expect(cancel.y - Math.max(bottom(code), bottom(name))).toBeGreaterThanOrEqual(20);
		await axe(page);
		await dialog.getByRole('button', { name: 'Cancel' }).click();
		await expect(dialog).toBeHidden();
	}
	await context.close();
});
