import { expect, test, type Page } from '@playwright/test';
import { axe } from '../axe';

const KEY = 'a-key-for-the-browser-tests-0123456789';

// One browser state for the file: the key works once, as it does for the app's window.
test.describe.configure({ mode: 'serial' });
let page: Page;

test.beforeAll(async ({ browser }) => {
	const context = await browser.newContext();
	page = await context.newPage();
	await page.goto(`/api/v1/auth/local?key=${KEY}`);
	await expect(page.getByRole('navigation', { name: 'Main' })).toBeVisible();
});

test('the key has signed the window in, and works only once', async ({ browser }) => {
	const context = await browser.newContext();
	const other = await context.newPage();
	const res = await other.goto(`/api/v1/auth/local?key=${KEY}`);
	expect(res?.status()).toBe(403);
	await other.goto('/');
	await expect(other).toHaveURL(/login/);
	await context.close();
});

test('there is no signing out, inviting or sharing', async () => {
	await page.goto('/');
	await expect(page.getByRole('navigation', { name: 'Main' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Sign out' })).toHaveCount(0);
	await page.goto('/settings/workspace');
	await expect(page.getByRole('heading', { name: 'Invite people' })).toHaveCount(0);
});

test('Settings leaves out what needs other people or email', async () => {
	await page.goto('/settings');
	const tabs = page.getByRole('navigation', { name: 'Settings' });
	for (const name of ['Preferences', 'Import and export', 'Security', 'API tokens', 'Bots']) {
		await expect(tabs.getByRole('link', { name, exact: true })).toBeVisible();
	}
	for (const name of ['Calendar feeds', 'Email to task', 'Webhooks', 'Admin']) {
		await expect(tabs.getByRole('link', { name })).toHaveCount(0);
	}
	await expect(page).toHaveURL(/\/settings\/profile$/);
	await expect(page.getByRole('heading', { name: 'Email address' })).toHaveCount(0);
	await expect(page.getByRole('heading', { name: 'Delete your account' })).toHaveCount(0);
	await page.goto('/settings/notifications');
	await expect(page.getByRole('heading', { name: 'What reaches you' })).toBeVisible();
	for (const name of ['Summaries by email', 'Email', 'Push']) {
		await expect(page.getByRole('heading', { name, exact: true })).toHaveCount(0);
	}
	await expect(page.getByRole('columnheader', { name: 'Email' })).toHaveCount(0);
	// Import and export is This Mila's, the one page there in this mode.
	await page.goto('/settings/data');
	await expect(page.getByRole('heading', { name: 'Export a workspace' })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Copy between your workspaces' })).toBeVisible();
});

test('the rest is Mila as usual, and an export works without signing in again', async () => {
	await page.goto('/');
	await page.keyboard.press('q');
	const add = page.getByLabel('New task').first();
	await add.fill('Renew the passport');
	await add.press('Enter');
	await page.goto('/settings/data/export');
	await page.getByRole('button', { name: /^Export / }).click();
	await expect(page.getByText('Export started')).toBeVisible();
	await expect(page.getByText(/sign in again|recent sign-in/i)).toHaveCount(0);
});

/** Calls the API from inside the window, with its cookie and Origin. */
async function api(method: string, path: string, body?: unknown) {
	return page.evaluate(
		async ([method, path, body]) => {
			const res = await fetch('/api/v1' + path, {
				method,
				headers: { 'Content-Type': 'application/json' },
				body: body === undefined ? undefined : JSON.stringify(body)
			});
			return { status: res.status, body: await res.json() };
		},
		[method, path, body] as const
	);
}

test('an agent here works through a token, the MCP endpoint and a bot of its own', async ({
	playwright,
	baseURL
}) => {
	// The address to give an agent, and a token made with no sign-in to ask for.
	await page.goto('/settings/tokens');
	await expect(page.getByRole('heading', { name: 'An agent on this computer' })).toBeVisible();
	await expect(page.getByLabel('For mila mcp, mila api and mila queue')).toHaveValue(
		`MILA_SERVER=${baseURL}`
	);
	await expect(page.getByLabel('For an agent that takes MCP by address')).toHaveValue(
		`${baseURL}/api/v1/mcp`
	);
	await page.getByRole('textbox', { name: 'Name' }).fill('Script');
	await page.getByRole('button', { name: 'Make a token' }).click();
	const mine = page.getByRole('textbox', { name: 'Your new token, Script' });
	await expect(mine).toBeFocused();
	expect(await mine.inputValue()).toMatch(/^mila_/);
	await expect(page.getByText(/sign in again|recent sign-in/i)).toHaveCount(0);

	// A bot joins Personal, as a member: nobody else is here.
	const spaces = await api('GET', '/workspaces');
	const personal = spaces.body.find((w: { isPersonal: boolean }) => w.isPersonal);
	const task = await api('POST', `/workspaces/${personal.id}/tasks`, {
		title: 'Water the beans',
		sort_key: 'a0'
	});
	expect(task.status).toBe(201);
	await page.goto('/settings/bots');
	await page.getByRole('button', { name: 'New bot' }).click();
	const dialog = page.getByRole('dialog', { name: 'New bot' });
	await dialog.getByLabel('Name').fill('Gardener');
	await dialog.getByRole('checkbox', { name: 'Personal' }).check();
	await expect(dialog.getByText('As a member', { exact: true })).toBeVisible();
	await expect(dialog.getByRole('combobox', { name: 'Role in Personal' })).toHaveCount(0);
	await dialog.getByRole('radio', { name: 'Read and write' }).check();
	await dialog.getByRole('button', { name: 'Make bot' }).click();
	const first = page.getByRole('textbox', { name: "Gardener's first token" });
	await expect(first).toBeFocused();
	const secret = await first.inputValue();
	await expect(page.getByRole('region', { name: 'Your bots' })).toContainText(
		'1 workspace: Personal'
	);

	// The agent, outside the browser: Mila's MCP tools with the bot's token.
	const agent = await playwright.request.newContext();
	const mcp = async (id: number, method: string, params?: unknown) => {
		const res = await agent.post(`${baseURL}/api/v1/mcp?workspace=Personal`, {
			headers: {
				Authorization: `Bearer ${secret}`,
				Accept: 'application/json, text/event-stream'
			},
			data: { jsonrpc: '2.0', id, method, ...(params ? { params } : {}) }
		});
		expect(res.status()).toBe(200);
		return (await res.json()).result;
	};
	const tools = await mcp(1, 'tools/list');
	expect(tools.tools.map((t: { name: string }) => t.name)).toContain('find_tasks');
	const said = await mcp(2, 'tools/call', {
		name: 'add_comment',
		arguments: { task: task.body.id, text: 'Watered them this morning.' }
	});
	expect(said.isError).toBeFalsy();
	await agent.dispose();

	// In the app, what it did is under its own name, and it can be assigned.
	await page.goto(`/?task=${task.body.id}&ws=${personal.id}`);
	const comment = page
		.getByRole('list', { name: 'Comments' })
		.getByRole('listitem')
		.filter({ hasText: 'Watered them this morning.' });
	await expect(comment).toContainText('Gardener');
	await expect(comment.getByText('Bot', { exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'Edit assignees' }).click();
	const picker = page.locator('.menu:popover-open');
	await picker.getByRole('checkbox', { name: /Gardener/ }).check();
	await page.keyboard.press('Escape');
	await expect(page.locator('.people .person', { hasText: 'Gardener' })).toContainText('Bot');

	// Recent activity has the token and the bot; there are no passkeys or devices here.
	await page.goto('/settings/security');
	await expect(page.getByRole('heading', { name: 'Recent activity' })).toBeVisible();
	await expect(page.getByText('Made the bot Gardener')).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Passkeys' })).toHaveCount(0);
	await expect(page.getByRole('heading', { name: 'Signed-in devices' })).toHaveCount(0);
});

test('its pages pass the accessibility checks', async () => {
	for (const [path, lands] of [
		['/settings/profile', /\/settings\/profile$/],
		['/settings/notifications', /\/settings\/notifications$/],
		['/settings/data', /\/settings\/data$/],
		['/settings/data/export', /\/settings\/data\/export$/],
		['/settings/security', /\/settings\/security$/],
		['/settings/tokens', /\/settings\/tokens$/],
		['/settings/bots', /\/settings\/bots$/],
		// An address from before Settings was grouped goes on to the workspace's page.
		['/settings/workspace', /\/settings\/w\/[^/]+\/general$/]
	] as const) {
		await page.goto(path);
		await expect(page).toHaveURL(lands);
		await axe(page);
	}
});
