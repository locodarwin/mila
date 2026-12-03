import { expect, request, test, type Browser, type Page } from '@playwright/test';
import { execFile } from 'node:child_process';
import { createHash, randomBytes } from 'node:crypto';
import { createServer } from 'node:http';
import type { AddressInfo } from 'node:net';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { axe } from './axe';
import { standInProvider, type StandIn } from './fixtures/oidc';
import { DATA, serverSignIn, INVITER, linkFromEmail, OWNER, SIGNED_OUT } from './helpers';

// Signing in with the organization is the whole instance's: one admin sets it
// up and every sign-in page shows its button. So these run one after another,
// on a desktop only, with a domain of their own that no other test's
// addresses use, and end by turning it off from the server's command line.
test.describe.configure({ mode: 'serial' });
test.use({ storageState: OWNER });
test.skip(({ isMobile }) => isMobile, 'set up once, from a desktop');

const run = promisify(execFile);
const DOMAIN = `acme-${Date.now()}-${Math.floor(Math.random() * 1e6)}.test`;
const BUTTON = 'Sign in with Acme';
let provider: StandIn;

test.beforeAll(async () => {
	provider = await standInProvider();
});

test.afterAll(async () => {
	await provider.close();
});

/** The page's own error (the toasts have an alert region of their own). */
const said = (page: Page) => page.locator('p[role="alert"]');

/** A fresh browser, at the sign-in page. */
async function signInPage(browser: Browser, path = '/login'): Promise<Page> {
	const context = await browser.newContext(SIGNED_OUT);
	const page = await context.newPage();
	await page.goto(path);
	return page;
}

/**
 * Someone at the organization joins by an invitation, in a browser of their
 * own: the account is made, and they are sent to the button rather than
 * signed in. Returns that browser's page, at the sign-in page.
 */
async function joinAtOrganization(browser: Browser, name: string, email: string): Promise<Page> {
	const baseURL = test.info().project.use.baseURL!;
	const api = await request.newContext({
		baseURL,
		storageState: INVITER,
		extraHTTPHeaders: { Origin: baseURL }
	});
	const ws = await api.post('/api/v1/workspaces', { data: { name: `${name}'s team` } });
	expect(ws.status()).toBe(201);
	const { id } = (await ws.json()) as { id: string };
	const inv = await api.post(`/api/v1/workspaces/${id}/invites`, {
		data: { email, role: 'member' }
	});
	expect(inv.status()).toBe(201);
	await api.dispose();
	const page = await (await browser.newContext(SIGNED_OUT)).newPage();
	await page.goto(await linkFromEmail(email));
	await page.getByLabel('Your name').fill(name);
	await page.getByRole('button', { name: /^Join/ }).click();
	await expect(page.getByRole('heading', { name: "You're in" })).toBeVisible();
	await expect(page.getByText(`choose ${BUTTON} on the sign-in page`)).toBeVisible();
	await page.getByRole('link', { name: BUTTON }).click();
	await expect(page.getByRole('button', { name: BUTTON })).toBeVisible();
	return page;
}

test('an admin sets it up, trying it before saving', async ({ browser }) => {
	// Trying and saving need a sign-in from the last 10 minutes.
	const page = await serverSignIn(await browser.newContext(SIGNED_OUT), 'owner@example.com');
	await page.goto('/settings/admin');
	await page
		.getByRole('navigation', { name: 'Admin' })
		.getByRole('link', { name: 'Sign-in' })
		.click();
	await expect(page).toHaveURL(/\/settings\/admin\/sign-in$/);
	await expect(page.getByRole('heading', { name: 'Sign in with your organization' })).toBeVisible();
	// The tab holds the second step's two parts first, then this one.
	await expect(page.getByRole('heading', { level: 2 })).toContainText([
		'Require a second step',
		"People's second steps",
		'Sign in with your organization'
	]);
	// Its own Save, apart from the second step's above it.
	const org = page.getByRole('region', { name: 'Sign in with your organization' });
	await expect(page.getByLabel('Sign-in address')).toHaveValue(/\/auth\/oidc\/callback$/);

	await page.getByLabel('Provider').selectOption('okta');
	await page.getByLabel('Button says').fill(BUTTON);
	await page.getByLabel('Issuer').fill(provider.issuer);
	await page.getByLabel('Client ID').fill(provider.clientId);
	await page.getByLabel('Client secret').fill(provider.clientSecret);
	await page.getByLabel('Email addresses at').fill(DOMAIN);
	await axe(page);

	// Saving first is refused: a try comes first.
	await org.getByRole('button', { name: 'Save' }).click();
	await expect(said(page)).toContainText('Try signing in with these settings first');

	// A try with a wrong secret says why, in its tab.
	await page.getByLabel('Client secret').fill('wrong');
	let [tab] = await Promise.all([
		page.context().waitForEvent('page'),
		page.getByRole('button', { name: 'Try signing in' }).click()
	]);
	await expect(tab.getByRole('heading', { name: "Signing in didn't work" })).toBeVisible();
	await expect(said(tab)).toContainText('invalid_client');
	await tab.close();

	// The try runs the whole sign-in in a new tab, and says whom it found:
	// here someone outside the domain, whom the button won't sign in.
	await page.getByLabel('Client secret').fill(provider.clientSecret);
	provider.as({ email: 'owner@example.com', name: 'Shawn at Acme' });
	[tab] = await Promise.all([
		page.context().waitForEvent('page'),
		page.getByRole('button', { name: 'Try signing in' }).click()
	]);
	await expect(tab.getByRole('heading', { name: 'The try worked' })).toBeVisible();
	await expect(tab.getByText("That address isn't at the domains entered")).toBeVisible();
	await expect(tab).toHaveURL(/\/auth\/oidc\/callback$/); // the code left the address bar
	await axe(tab);
	await tab.close();
	// Nothing was saved by it.
	await expect(page.getByText('On', { exact: true })).toHaveCount(0);

	await org.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Signing in with Okta is on')).toBeVisible();
	await expect(page.getByText('On', { exact: true })).toBeVisible();
	// The secret is saved, and never shown.
	await page.reload();
	await expect(page.getByLabel('Client secret')).toHaveValue('');
	await expect(page.getByLabel('Client secret')).toHaveAttribute('placeholder', /Saved/);
	await expect(page.getByLabel('Email addresses at')).toHaveValue(DOMAIN);
	// Another client ID needs the secret typed again.
	await page.getByLabel('Client ID').fill('another-client');
	await expect(page.getByLabel('Client secret')).not.toHaveAttribute('placeholder', /Saved/);
	await expect(
		page.getByText('Type it again if you change the issuer or client ID.')
	).toBeVisible();
	await page.context().close();
});

test('someone at the organization joins, and signs in with its button', async ({ browser }) => {
	const email = `dana@${DOMAIN}`;
	const page = await joinAtOrganization(browser, 'Dana', email);
	const button = page.getByRole('button', { name: BUTTON });
	await axe(page);
	provider.as({ email: email.toUpperCase(), name: 'Dana D' });
	await button.click();
	await expect(page.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();

	// The security log names the way in.
	await page.goto('/settings/security');
	await expect(
		page.getByRole('list', { name: 'Recent activity' }).getByText('Signed in with Acme').first()
	).toBeVisible();
	await page.context().close();
});

test('another account at the provider with the address is refused until an admin unlinks', async ({
	browser
}) => {
	// Uma's first sign-in links her account to her account at the provider.
	const email = `uma@${DOMAIN}`;
	const page = await joinAtOrganization(browser, 'Uma', email);
	provider.as({ email });
	await page.getByRole('button', { name: BUTTON }).click();
	await expect(page.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();
	await page.context().close();

	// Another account there, given her address, is turned away.
	provider.as({ email, sub: 'uma-made-anew' });
	const refused = await signInPage(browser);
	await refused.getByRole('button', { name: BUTTON }).click();
	await expect(refused.getByRole('heading', { name: "Signing in didn't work" })).toBeVisible();
	await expect(said(refused)).toContainText(
		`The Mila account for ${email} signs in with another account at your organization`
	);
	await axe(refused);

	// An admin, signed in lately, unlinks her account.
	const admin = await serverSignIn(await browser.newContext(SIGNED_OUT), 'owner@example.com');
	await admin.goto('/settings/admin/sign-in');
	const row = admin
		.getByRole('list', { name: "People's second steps" })
		.getByRole('listitem')
		.filter({ hasText: email });
	await expect(row).toContainText('linked to their account at the organization');
	await row.getByRole('button', { name: 'Unlink: Uma' }).click();
	await row.getByRole('button', { name: 'Confirm unlink: Uma' }).click();
	await expect(
		admin.getByText('Unlinked Uma from their account at the organization')
	).toBeVisible();
	await expect(row.getByRole('button', { name: 'Unlink: Uma' })).toHaveCount(0);
	await admin.context().close();

	// The next sign-in links it again, to the account that signed in.
	await refused.getByRole('link', { name: 'Back to sign in' }).click();
	await refused.getByRole('button', { name: BUTTON }).click();
	await expect(refused.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();
	await refused.goto('/settings/security');
	const log = refused.getByRole('list', { name: 'Recent activity' });
	await expect(log.getByText('Unlinked from your account at your organization by')).toBeVisible();
	await expect(log.getByText('A sign-in with your organization was refused')).toBeVisible();
	await expect(log.getByText('Linked to your account at your organization')).toHaveCount(2);
	await refused.context().close();
});

test('the email link at the organization says to use its button; others keep it', async ({
	browser
}) => {
	const page = await signInPage(browser);
	await page.getByLabel('Email').fill(`dana@${DOMAIN}`);
	await page.getByRole('button', { name: 'Email me a sign-in link' }).click();
	await expect(said(page)).toContainText(`Addresses at ${DOMAIN} sign in with their organization`);
	await expect(said(page)).toContainText(`Use the ${BUTTON} button`);

	await page.getByLabel('Email').fill(`guest-${Date.now()}@elsewhere.test`);
	await page.getByRole('button', { name: 'Email me a sign-in link' }).click();
	await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();
	await page.context().close();
});

test('an address outside the domain is sent to the email link', async ({ browser }) => {
	const page = await signInPage(browser);
	provider.as({ email: 'owner@example.com' });
	await page.getByRole('button', { name: BUTTON }).click();
	await expect(page.getByRole('heading', { name: "Signing in didn't work" })).toBeVisible();
	await expect(said(page)).toContainText(
		`This button is for addresses at ${DOMAIN}. Sign in with the email link instead.`
	);
	await page.context().close();
});

test('a passkey at the organization is refused, pointing to its button', async ({ browser }) => {
	const email = `pia@${DOMAIN}`;
	const page = await joinAtOrganization(browser, 'Pia', email);
	const cdp = await page.context().newCDPSession(page);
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
	provider.as({ email });
	await page.getByRole('button', { name: BUTTON }).click();
	await expect(page.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();
	await page.goto('/settings/security');
	await page.getByRole('button', { name: 'Add a passkey' }).click();
	await expect(page.getByRole('list', { name: 'Passkeys' }).getByRole('listitem')).toHaveCount(1);
	const current = page
		.getByRole('list', { name: 'Signed-in devices' })
		.getByRole('listitem')
		.filter({ hasText: 'This device' });
	await current.getByRole('button', { name: 'Sign out' }).click();
	await expect(page).toHaveURL(/\/login/);
	await page.getByRole('button', { name: 'Sign in with a passkey' }).click();
	await expect(said(page)).toContainText(`Addresses at ${DOMAIN} sign in with their organization`);
	await expect(said(page)).toContainText('not with a passkey');
	await page.context().close();
});

test('someone not on this Mila, or unverified, is turned away', async ({ browser }) => {
	const page = await signInPage(browser);
	provider.as({ email: `stranger@${DOMAIN}` });
	await page.getByRole('button', { name: BUTTON }).click();
	await expect(page.getByRole('heading', { name: "Signing in didn't work" })).toBeVisible();
	await expect(said(page)).toContainText('Ask someone here to invite you');
	await axe(page);

	provider.as({ email: 'owner@example.com', verified: false });
	await page.getByRole('link', { name: 'Back to sign in' }).click();
	await page.getByRole('button', { name: BUTTON }).click();
	await expect(said(page)).toContainText("hasn't verified the address owner@example.com");
	await page.context().close();
});

test('an ID token from the wrong issuer, for another app, or expired, is refused', async ({
	browser
}) => {
	provider.as({ email: 'owner@example.com' });
	const page = await signInPage(browser);
	for (const spoil of [
		{ issuer: 'https://evil.example' },
		{ audience: 'another-app' },
		{ expired: true }
	]) {
		provider.spoil(spoil);
		await page.goto('/login');
		await page.getByRole('button', { name: BUTTON }).click();
		await expect(said(page)).toContainText("didn't work with this Mila");
		await expect(page).toHaveURL(/\/auth\/oidc\/callback$/);
	}
	provider.spoil({});
	await page.context().close();
});

test('a state Mila never gave, or one used already, does nothing', async ({ browser }) => {
	const page = await signInPage(browser, '/auth/oidc/callback?code=made-up&state=made-up');
	await expect(said(page)).toContainText('expired or was already used');

	// A real one, opened a second time.
	provider.as({ email: `dana@${DOMAIN}` });
	await page.goto('/login');
	let returned = '';
	page.on('request', (r) => {
		if (r.url().includes('/auth/oidc/callback?')) returned = r.url();
	});
	await page.getByRole('button', { name: BUTTON }).click();
	await expect(page.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();
	await page.goto(returned);
	await expect(said(page)).toContainText('expired or was already used');
	await page.context().close();
});

test('the desktop app signs in through it', async ({ browser }) => {
	const email = `wren@${DOMAIN}`;
	await (await joinAtOrganization(browser, 'Wren', email)).context().close();
	// The app listens on a port of this computer for its code.
	let got: URL | null = null;
	const server = createServer((req, res) => {
		got = new URL(req.url ?? '/', 'http://127.0.0.1');
		res.end('You can close this tab');
	});
	await new Promise<void>((done) => server.listen(0, '127.0.0.1', done));
	const verifier = randomBytes(32).toString('base64url');
	const challenge = createHash('sha256').update(verifier).digest('base64url');
	const port = (server.address() as AddressInfo).port;
	const address = `/desktop?port=${port}&state=${randomBytes(16).toString('base64url')}&challenge=${challenge}`;

	provider.as({ email });
	const page = await signInPage(browser, address);
	await expect(page).toHaveURL(/\/login\?next=/);
	await page.getByRole('button', { name: BUTTON }).click();
	await expect(page.getByRole('heading', { name: 'Sign in to the Mila app?' })).toBeVisible();
	await page.getByRole('button', { name: 'Sign in to the app' }).click();
	await expect(page).toHaveURL(/127\.0\.0\.1/);
	expect((got as URL | null)?.searchParams.get('code')).toBeTruthy();
	server.close();
	await page.context().close();
});

test('turned off from the server, the button goes and the email link is back', async ({
	browser
}) => {
	// As whoever runs the server would: mila oidc off, with its settings.
	const { stdout } = await run(join(import.meta.dirname, '../../bin/mila'), [
		'oidc',
		'off',
		'--data-dir',
		join(DATA, 'data')
	]);
	expect(stdout).toContain('is off');

	const page = await signInPage(browser);
	await expect(page.getByRole('button', { name: 'Email me a sign-in link' })).toBeVisible();
	await expect(page.getByRole('button', { name: BUTTON })).toHaveCount(0);
	await page.getByLabel('Email').fill(`dana@${DOMAIN}`);
	await page.getByRole('button', { name: 'Email me a sign-in link' }).click();
	await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible();
	await page.context().close();
});
