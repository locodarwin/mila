import { expect, test, type Page } from '@playwright/test';
import { axe } from './axe';
import { apiCall, newPerson, OWNER, SIGNED_OUT } from './helpers';

// Copies belong to a person, one at a time, so each test signs up someone
// new: a member of a team of their own, and of their Personal workspace.
test.use({ storageState: OWNER });

async function personalOf(page: Page): Promise<string> {
	const all = (await apiCall(page, 'GET', '/workspaces')).body as {
		id: string;
		isPersonal: boolean;
	}[];
	return all.find((w) => w.isPersonal)!.id;
}

async function rowsOf(page: Page, ws: string, entity: string) {
	return (await apiCall(page, 'GET', `/workspaces/${ws}/${entity}?limit=500`)).body.items as {
		id: string;
		title?: string;
		name?: string;
		project_id?: string | null;
		parent_id?: string | null;
	}[];
}

test('a project copies into another workspace, its tasks and wiki with it', async ({
	browser,
	isMobile
}) => {
	test.setTimeout(60_000);
	const { page: own, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Cora');
	const ws = workspace.id;
	const make = async (entity: string, body: unknown) =>
		(await apiCall(own, 'POST', `/workspaces/${ws}/${entity}`, body)).body.id as string;
	const garden = await make('projects', { name: 'Garden' });
	const beans = await make('tasks', { project_id: garden, title: 'Plant beans' });
	await make('tasks', { project_id: garden, parent_id: beans, title: 'Soak the seeds' });
	await make('comments', { task_id: beans, body: 'After the frost.' });
	const personal = await personalOf(own);

	await own.goto(`/settings/data/copy?from=${ws}`);
	await expect(own.getByRole('heading', { name: 'Copy between your workspaces' })).toBeVisible();
	await expect(own.getByRole('combobox', { name: 'Workspace to copy from' })).toHaveValue(ws);
	await expect(own.getByRole('combobox', { name: 'Workspace to copy into' })).toHaveValue(personal);
	await expect(own.getByRole('checkbox', { name: 'Everything' })).toBeChecked();
	// Only Garden: the Inbox and the wiki stay.
	await own.getByRole('checkbox', { name: /^Inbox/ }).uncheck();
	await own.getByRole('checkbox', { name: /^Workspace wiki/ }).uncheck();
	await expect(own.getByRole('checkbox', { name: 'Everything' })).not.toBeChecked();
	await axe(own);
	if (process.env.LOOK)
		await own.screenshot({ path: `${process.env.LOOK}/copy.png`, fullPage: true });

	await own.getByRole('button', { name: 'Check the copy' }).click();
	const check = own.getByRole('region', { name: 'The check' });
	await expect(check).toContainText('2 tasks and 1 comment');
	if (process.env.LOOK) await check.screenshot({ path: `${process.env.LOOK}/copy-check.png` });
	await expect(check).toContainText('Makes Garden in Personal');
	await own.getByRole('button', { name: 'Copy 2 tasks' }).click();
	await expect(own.getByRole('heading', { name: 'Copied into Personal' })).toBeVisible({
		timeout: 15_000
	});

	const tasks = await rowsOf(own, personal, 'tasks');
	const there = tasks.find((t) => t.title === 'Plant beans');
	expect(there).toBeTruthy();
	expect(there!.id).not.toBe(beans);
	expect(tasks.find((t) => t.title === 'Soak the seeds')?.parent_id).toBe(there!.id);
	// The originals stay.
	expect((await rowsOf(own, ws, 'tasks')).some((t) => t.id === beans)).toBe(true);

	await own.getByRole('button', { name: 'Open Personal' }).click();
	await expect(own.getByRole('button', { name: /^Switch workspace/ })).toContainText('Personal');
	// The sidebar, which a phone keeps out of sight, lists it there.
	if (!isMobile) await expect(own.getByRole('link', { name: 'Garden' })).toBeVisible();
});

test("a task's menu copies it, and Move sends the original to the trash", async ({
	browser,
	isMobile
}) => {
	test.skip(isMobile, 'a held finger opens the menu on a phone; contextmenus.e2e.ts covers it');
	test.setTimeout(60_000);
	const { page: own, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), 'Milo');
	const ws = workspace.id;
	const task = (
		await apiCall(own, 'POST', `/workspaces/${ws}/tasks`, {
			project_id: null,
			title: 'Renew passport'
		})
	).body.id as string;
	const personal = await personalOf(own);

	await own.goto(`/?ws=${ws}`);
	await own.getByRole('button', { name: 'Renew passport', exact: true }).click({ button: 'right' });
	await own.getByRole('menuitem', { name: 'Copy or move to workspace…' }).click();
	await expect(own).toHaveURL(/\/settings\/data\/copy\?from=.+&tasks=/);
	await expect(own.getByText('Tasks chosen')).toBeVisible();
	await expect(own.getByRole('listitem').filter({ hasText: 'Renew passport' })).toBeVisible();
	await own.getByLabel('Put them in').selectOption('inbox');
	await own.getByRole('radio', { name: /^Move them/ }).check();
	await own.getByRole('button', { name: 'Check the copy' }).click();
	await expect(own.getByRole('region', { name: 'The check' })).toContainText(
		"1 original goes to Milo's team's trash after"
	);
	await own.getByRole('button', { name: 'Copy and move 1 task' }).click();
	await expect(own.getByRole('heading', { name: 'Copied into Personal' })).toBeVisible({
		timeout: 15_000
	});
	const copied = (await rowsOf(own, personal, 'tasks')).find((t) => t.title === 'Renew passport');
	expect(copied?.project_id ?? null).toBeNull();
	await expect
		.poll(async () => (await rowsOf(own, ws, 'tasks')).some((t) => t.id === task))
		.toBe(false);
});
