import { expect, test } from '@playwright/test';
import { axe } from './axe';
import { apiCall, newPerson, OWNER, serverSignIn, SIGNED_OUT, uniqueEmail } from './helpers';

test.use({ storageState: OWNER });
test.skip(({ isMobile }) => isMobile, 'the phone sees the same pages; phone.e2e.ts measures them');
// The admin's switch stops every bot for a moment: these run one after another.
test.describe.configure({ mode: 'serial' });

test('a bot is made, works through a token reaching two workspaces, is assigned, and is deleted', async ({
	browser,
	request
}, info) => {
	test.slow();
	const origin = info.project.use.baseURL!;
	const { page: bea, context } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Bea');
	const ws: Record<string, string> = {};
	for (const name of ['Bea One', 'Bea Two', 'Bea Three']) {
		const made = await apiCall(bea, 'POST', '/workspaces', { name });
		expect(made.status).toBe(201);
		ws[name] = made.body.id;
	}
	const task = await apiCall(bea, 'POST', `/workspaces/${ws['Bea One']}/tasks`, {
		title: 'Run the release checks',
		sort_key: 'a0'
	});
	expect(task.status).toBe(201);

	await bea.goto('/settings/bots');
	await expect(bea.getByRole('heading', { name: 'Bots', exact: true })).toBeVisible();
	await expect(bea.getByText('You have no bots yet.')).toBeVisible();
	await axe(bea);

	// Making one, in two workspaces, with its first token.
	await bea.getByRole('button', { name: 'New bot' }).click();
	const dialog = bea.getByRole('dialog', { name: 'New bot' });
	await dialog.getByLabel('Name').fill('Larry');
	await dialog.getByRole('checkbox', { name: 'Bea One' }).check();
	await dialog.getByRole('checkbox', { name: 'Bea Two' }).check();
	await expect(dialog.getByRole('combobox', { name: 'Role in Bea One' })).toHaveValue('member');
	await dialog.getByRole('radio', { name: 'Read and write' }).check();
	await axe(bea);
	await dialog.getByRole('button', { name: 'Make bot' }).click();
	const first = bea.getByRole('textbox', { name: "Larry's first token" });
	await expect(first).toBeFocused();
	expect(await first.inputValue()).toMatch(/^mila_/);
	const bots = bea.getByRole('region', { name: 'Your bots' });
	await expect(bots).toContainText('2 workspaces: Bea One, Bea Two');
	await expect(bots).toContainText('1 token');
	await expect(bots.getByText('Bot', { exact: true })).toHaveAttribute(
		'title',
		'A bot, owned by Bea'
	);

	// Its page: another workspace, and a token reaching two of three.
	// The row says it opens, has one link, and opens wherever it is pressed.
	const row = bots.getByRole('listitem').filter({ hasText: 'Larry' });
	await expect(row.getByText('Manage')).toBeVisible();
	await expect(row.getByRole('link')).toHaveCount(1);
	await expect(row.getByRole('link', { name: 'Manage Larry', exact: true })).toBeVisible();
	await row.click({ position: { x: 24, y: 24 } });
	await expect(bea.getByRole('heading', { name: 'Larry', level: 2 })).toBeVisible();
	await bea.getByRole('button', { name: 'Add to a workspace' }).click();
	await bea.getByRole('combobox', { name: 'Workspace to add it to' }).selectOption('Bea Three');
	await bea.getByRole('button', { name: 'Add', exact: true }).click();
	const places = bea.getByRole('region', { name: 'Workspaces' });
	await expect(places.getByRole('button', { name: 'Remove Larry from Bea Three' })).toBeVisible();

	await bea.getByRole('button', { name: 'New token' }).click();
	const make = bea.getByRole('dialog', { name: 'New token for Larry' });
	await make.getByLabel('Name').fill('Reviews');
	await make.getByRole('radio', { name: 'Read and write' }).check();
	await make.getByRole('radio', { name: 'These workspaces only' }).check();
	await make.getByRole('checkbox', { name: 'Bea One' }).check();
	await make.getByRole('checkbox', { name: 'Bea Two' }).check();
	await axe(bea);
	await make.getByRole('button', { name: 'Make a token' }).click();
	const field = bea.getByRole('textbox', { name: "Larry's new token, Reviews" });
	await expect(field).toBeFocused();
	const secret = await field.inputValue();
	await axe(bea);
	const list = bea.getByRole('list', { name: 'API tokens' });
	await expect(list.getByText('2 workspaces')).toHaveAttribute('title', 'Bea One, Bea Two');

	// Through the API it is the bot, reaching just those two.
	const headers = { Authorization: `Bearer ${secret}` };
	const at = (name: string) => `${origin}/api/v1/workspaces/${ws[name]}`;
	const comment = await request.post(`${at('Bea One')}/comments`, {
		headers,
		data: { task_id: task.body.id, body: 'Budgets and the visual check pass.' }
	});
	expect(comment.status()).toBe(201);
	expect((await request.get(`${at('Bea Two')}/tasks`, { headers })).status()).toBe(200);
	expect((await request.get(`${at('Bea Three')}/tasks`, { headers })).status()).toBe(403);
	// And manages no bots or tokens.
	expect((await request.get(`${origin}/api/v1/bots`, { headers })).status()).toBe(403);

	// In the app: its comment carries the badge, and it is assigned from the picker.
	await bea.goto(`/?task=${task.body.id}&ws=${ws['Bea One']}`);
	const thread = bea
		.getByRole('list', { name: 'Comments' })
		.getByRole('listitem')
		.filter({ hasText: 'Budgets and the visual check pass.' });
	await expect(thread).toBeVisible();
	await expect(thread.getByText('Bot', { exact: true })).toBeVisible();
	await bea.getByRole('button', { name: 'Edit assignees' }).click();
	const picker = bea.locator('.menu:popover-open');
	await expect(picker.getByText('Bots', { exact: true })).toBeVisible();
	await expect(picker).toContainText("Bea's");
	await picker.getByRole('checkbox', { name: /Larry/ }).check();
	await bea.keyboard.press('Escape');
	await expect(bea.locator('.people .person', { hasText: 'Larry' })).toContainText('Bot');

	// Changing what the token reaches keeps the token.
	await bea.goto('/settings/bots');
	await bea.getByRole('region', { name: 'Your bots' }).getByRole('link', { name: 'Larry' }).click();
	const changeButton = bea.getByRole('button', { name: 'Change what Reviews reaches' });
	await changeButton.click();
	const change = bea.getByRole('dialog', { name: 'Change what Reviews reaches' });
	// It starts on the choice made, not the first.
	await expect(change.getByRole('radio', { name: 'These workspaces only' })).toBeFocused();
	await change.getByRole('checkbox', { name: 'Bea Two' }).uncheck();
	await change.getByRole('checkbox', { name: 'Bea Three' }).check();
	await axe(bea);
	await change.getByRole('button', { name: 'Save' }).click();
	await expect(change).toHaveCount(0);
	await expect(changeButton).toBeFocused();
	await expect(list.getByText('2 workspaces')).toHaveAttribute('title', 'Bea One, Bea Three');
	expect((await request.get(`${at('Bea Three')}/tasks`, { headers })).status()).toBe(200);
	expect((await request.get(`${at('Bea Two')}/tasks`, { headers })).status()).toBe(403);

	// In Bea's security log.
	await bea.goto('/settings/security');
	await expect(bea.getByText('Made the bot Larry')).toBeVisible();
	await expect(bea.getByText('Changed the workspaces your bot Larry')).toBeVisible();

	// Deleting: the token stops, and the comment keeps its name.
	await bea.goto('/settings/bots');
	await bea.getByRole('region', { name: 'Your bots' }).getByRole('link', { name: 'Larry' }).click();
	await bea.getByRole('button', { name: 'Delete bot' }).click();
	await bea.getByRole('button', { name: 'Confirm deleting Larry' }).click();
	await expect(bea.getByText('You have no bots yet.')).toBeVisible();
	expect((await request.get(`${at('Bea One')}/tasks`, { headers })).status()).toBe(401);
	await bea.goto(`/?task=${task.body.id}&ws=${ws['Bea One']}`);
	await expect(
		bea
			.getByRole('list', { name: 'Comments' })
			.getByRole('listitem')
			.filter({ hasText: 'Budgets and the visual check pass.' })
	).toContainText('Larry');
	await context.close();
});

test('an admin turns bots off and on, and turns an account into a bot', async ({ browser }) => {
	test.slow();
	// Turning an account into a bot needs a sign-in from the last ten minutes, and
	// the run's saved session may be older than that by now.
	const admin = await browser.newContext(SIGNED_OUT);
	const page = await serverSignIn(admin, 'owner@example.com');
	// Names of their own, as the admin's lists hold everyone on the server.
	const tag = Date.now().toString(36);
	const owner = `Otto ${tag}`;
	const name = `Ann ${tag}`;
	const otto = await newPerson(
		() => browser.newContext(SIGNED_OUT),
		owner,
		'member',
		uniqueEmail('otto')
	);
	const ann = await newPerson(
		() => browser.newContext(SIGNED_OUT),
		name,
		'member',
		uniqueEmail('ann')
	);

	await page.goto('/settings/admin/bots');
	await expect(page.getByRole('heading', { name: 'Bots on this Mila' })).toBeVisible();
	await axe(page);

	// Off for a moment: nobody may make one.
	const allowed = page.getByRole('checkbox', { name: 'People may make bots' });
	await expect(allowed).toBeChecked();
	await page.getByText('People may make bots', { exact: true }).click();
	await expect(allowed).not.toBeChecked();
	await expect
		.poll(async () => (await apiCall(otto.page, 'GET', '/bots')).body.canMake)
		.toBe(false);
	await page.getByText('People may make bots', { exact: true }).click();
	await expect(allowed).toBeChecked();
	await expect.poll(async () => (await apiCall(otto.page, 'GET', '/bots')).body.canMake).toBe(true);

	// Ann's account becomes Otto's bot.
	await page.getByRole('button', { name: 'Turn an account into a bot' }).click();
	const dialog = page.getByRole('dialog', { name: 'Turn an account into a bot' });
	await dialog.getByLabel('Account').selectOption({ label: `${name} (${ann.email})` });
	await dialog.getByLabel('Owner').selectOption({ label: owner });
	await expect(dialog.getByRole('button', { name: 'Turn into a bot' })).toBeDisabled();
	// A person's own tokens end unless the admin keeps them, on purpose.
	await expect(
		dialog.getByRole('checkbox', { name: /Keep its API tokens working/ })
	).not.toBeChecked();
	await dialog.getByLabel(`Type ${name} to confirm`).fill(name);
	await axe(page);
	// Otto runs none of Ann's shared workspaces: refused, saying which.
	await dialog.getByRole('button', { name: 'Turn into a bot' }).click();
	await expect(page.getByText(`${owner} can't own ${name}`).first()).toBeVisible();
	await expect(dialog).toBeVisible();
	// Ann leaves her team; then it goes through.
	const annId = (await apiCall(ann.page, 'GET', '/me')).body.id;
	const left = await apiCall(
		ann.page,
		'DELETE',
		`/workspaces/${ann.workspace.id}/members/${annId}`
	);
	expect(left.status).toBe(204);
	await dialog.getByRole('button', { name: 'Turn into a bot' }).click();
	await expect(dialog).toHaveCount(0);
	const every = page.getByRole('list', { name: 'Every bot' });
	await expect(every.locator('li', { hasText: name })).toContainText(`Owned by ${owner}`);

	// Signed out, and Otto's now.
	await ann.page.reload();
	await expect(ann.page).toHaveURL(/\/login/);
	await otto.page.goto('/settings/bots');
	const listed = otto.page.getByRole('region', { name: 'Your bots' });
	await expect(listed.getByRole('link', { name })).toBeVisible();
	await listed.getByRole('link', { name }).click();
	await expect(otto.page.getByText(/turned into a bot/)).toBeVisible();
	await axe(otto.page);

	// The admin deletes it.
	await page.reload();
	await page.getByRole('button', { name: `Delete ${name}` }).click();
	await page.getByRole('button', { name: `Confirm deleting ${name}` }).click();
	await expect(page.getByRole('list', { name: 'Every bot' }).getByText(name)).toHaveCount(0);
	await admin.close();
	await otto.context.close();
	await ann.context.close();
});
