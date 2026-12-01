import { expect, test } from '@playwright/test';
import { axe } from './axe';
import { addApp, emailLink } from './fixtures/secondstep';
import { OWNER, SIGNED_OUT, emailTo, serverSignIn, newPerson } from './helpers';

// Requiring a second step changes how everyone signs in, so this runs after
// the other tests (the last project in playwright.config.ts), and turns it
// off again at the end.

test.use({ storageState: OWNER });

test('an admin requires a second step, reminds someone, and resets theirs', async ({ browser }) => {
	const { context, email } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Ida');
	// Changing the rule and Reset need a sign-in from the last 10 minutes.
	const page = await serverSignIn(await browser.newContext(SIGNED_OUT), 'owner@example.com');

	await page.goto('/settings/admin');
	await page
		.getByRole('navigation', { name: 'Admin' })
		.getByRole('link', { name: 'Sign-in' })
		.click();
	await expect(page).toHaveURL(/\/settings\/admin\/sign-in$/);
	const rule = page.getByRole('region', { name: 'Require a second step' });
	await expect(rule.getByLabel('Not required')).toBeChecked();
	await axe(page);
	await rule.getByText('Required for everyone').click();
	await rule.getByLabel('Days to set one up').fill('14');
	await rule.getByRole('button', { name: 'Save' }).click();
	await expect(
		page.getByText('A second step is required for everyone, with 14 days to set one up')
	).toBeVisible();
	await emailTo(email, /^Set up a second step/);

	// Her next email link reminds her; Later goes on in.
	const next = await emailLink(await browser.newContext(SIGNED_OUT), email);
	await expect(next.getByRole('heading', { name: 'Set up a second step' })).toBeVisible();
	await expect(next.getByText('14 days left to set one up.')).toBeVisible();
	await axe(next);
	await next.getByRole('button', { name: 'Later' }).click();
	await expect(next.getByRole('heading', { name: 'Inbox', exact: true })).toBeVisible();

	// The admin sees she has none yet, and reminds her.
	const people = page.getByRole('list', { name: "People's second steps" });
	await page.reload();
	const row = people.getByRole('listitem').filter({ hasText: email });
	await expect(row).toContainText('None yet · 14 days left');
	await row.getByRole('button', { name: 'Remind: Ida' }).click();
	await expect(page.getByText('Reminded Ida')).toBeVisible();

	// Set one up now opens the setup in Settings, Security.
	const third = await emailLink(await browser.newContext(SIGNED_OUT), email);
	await third.getByRole('button', { name: 'Set one up now' }).click();
	await expect(third.getByRole('dialog', { name: 'Add an authenticator app' })).toBeVisible();
	await third.getByRole('button', { name: 'Cancel' }).click();
	const section = third.getByRole('region', { name: 'Second step' });
	await expect(section.getByText('Required by this Mila')).toBeVisible();
	await expect(section.getByText(/14 days left to set one up/)).toBeVisible();
	await addApp(third, 'Phone');

	// Her only one stays while it's required.
	const app = section.getByRole('listitem').filter({ hasText: 'Phone' });
	await app.getByRole('button', { name: 'Remove' }).click();
	await app.getByRole('button', { name: 'Confirm remove' }).click();
	await expect(third.getByText('this is your only one')).toBeVisible();

	// A lost phone: the admin resets it, which both logs record.
	await page.reload();
	await expect(row).toContainText('Authenticator app');
	await row.getByRole('button', { name: 'Reset: Ida' }).click();
	await row.getByRole('button', { name: 'Confirm reset: Ida' }).click();
	await expect(page.getByText("Reset Ida's second step")).toBeVisible();
	await emailTo(email, /second step for Mila was reset/);
	await third.reload();
	await expect(third.getByRole('list', { name: 'Recent activity' })).toContainText(
		/Second step reset by .+, an admin/
	);
	await page.goto('/settings/security');
	await expect(page.getByRole('list', { name: 'Recent activity' })).toContainText(
		'Reset the second step of Ida'
	);

	// Off again, for whatever runs after.
	await page.goto('/settings/admin/sign-in');
	await rule.getByText('Not required').click();
	await rule.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('A second step is not required')).toBeVisible();
	for (const c of [context, next.context(), third.context(), page.context()]) await c.close();
});
