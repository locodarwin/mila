import { expect, test, type Page } from '@playwright/test';
import { apiCall, newPerson, OWNER, SIGNED_OUT } from './helpers';

// Switching workspaces goes somewhere in the new one: the last place there,
// else its first project, else its Inbox. A link to another workspace's
// project, view or task switches to that workspace.
test.use({ storageState: OWNER });

const switcher = (page: Page) => page.getByRole('button', { name: /^Switch workspace/ });

async function switchTo(page: Page, name: string) {
	await switcher(page).click();
	await page.getByRole('button', { name, exact: true }).click();
	await expect(switcher(page)).toContainText(name);
}

/** Someone in a team's workspace and their own, with projects made through the API. */
async function twoWorkspaces(browser: import('@playwright/test').Browser, name: string) {
	const { page, workspace: team } = await newPerson(() => browser.newContext(SIGNED_OUT), name);
	const all = (await apiCall(page, 'GET', '/workspaces')).body as {
		id: string;
		name: string;
		isPersonal: boolean;
	}[];
	const own = all.find((w) => w.isPersonal)!;
	const make = async (ws: string, entity: string, body: unknown) => {
		const made = await apiCall(page, 'POST', `/workspaces/${ws}/${entity}`, body);
		expect(made.status, JSON.stringify(made.body)).toBe(201);
		return made.body.id as string;
	};
	return { page, team, own, make };
}

test('switching goes to the last place in a workspace, else its first project, else its Inbox', async ({
	browser
}) => {
	const { page, team, own, make } = await twoWorkspaces(browser, 'Wren');
	await make(team.id, 'projects', { name: 'Alpha' });
	const beta = await make(team.id, 'projects', { name: 'Beta' });
	const gamma = await make(own.id, 'projects', { name: 'Gamma' });
	await make(own.id, 'projects', { name: 'Delta' });

	// The team's second project, then a workspace never visited: its first project.
	await page.goto(`/projects/${beta}`);
	await expect(page.getByLabel('Project name')).toHaveValue('Beta');
	await switchTo(page, own.name);
	await expect(page).toHaveURL(new RegExp(`/projects/${gamma}$`));
	await expect(page.getByLabel('Project name')).toHaveValue('Gamma');
	await expect(page.getByText("This project isn't here")).toHaveCount(0);

	// Back and forth, each time to where it was left.
	await page.getByRole('link', { name: 'Upcoming' }).first().click();
	await expect(page).toHaveURL(/\/upcoming$/);
	await switchTo(page, team.name);
	await expect(page).toHaveURL(new RegExp(`/projects/${beta}$`));
	await expect(page.getByLabel('Project name')).toHaveValue('Beta');
	await switchTo(page, own.name);
	await expect(page).toHaveURL(/\/upcoming$/);

	// A new workspace has nothing in it yet: its Inbox.
	await page.goto(`/projects/${gamma}`);
	await expect(page.getByLabel('Project name')).toHaveValue('Gamma');
	await switcher(page).click();
	await page.getByRole('button', { name: 'New workspace' }).click();
	await page.getByLabel('New workspace name').fill('Fresh start');
	await page.getByLabel('New workspace name').press('Enter');
	await expect(switcher(page)).toContainText('Fresh start');
	await expect(page.getByRole('heading', { level: 1, name: 'Inbox', exact: true })).toBeVisible();
	await expect(page).toHaveURL(/\/$/);
});

test("an address of another workspace's project or task switches to it", async ({ browser }) => {
	const { page, team, own, make } = await twoWorkspaces(browser, 'Ivo');
	const alpha = await make(team.id, 'projects', { name: 'Orchard' });
	const task = await make(team.id, 'tasks', { project_id: alpha, title: 'Graft the pears' });
	const view = await make(team.id, 'saved-views', {
		name: 'Pears',
		type: 'list',
		config: { filter: {} }
	});
	await make(own.id, 'projects', { name: 'Garden' });

	await switchTo(page, own.name);
	await page.goto(`/projects/${alpha}`);
	await expect(switcher(page)).toContainText(team.name);
	await expect(
		page.getByRole('status').filter({ hasText: `Switched to ${team.name}` })
	).toBeVisible();
	await expect(page.getByLabel('Project name')).toHaveValue('Orchard');
	await expect(page.getByText("This project isn't here")).toHaveCount(0);

	// A view, the same.
	await switchTo(page, own.name);
	await page.goto(`/views/${view}`);
	await expect(switcher(page)).toContainText(team.name);
	await expect(page.getByText("This view isn't here")).toHaveCount(0);

	// A task opens over its own project's page, never the other workspace's.
	await switchTo(page, own.name);
	await page.goto(`/upcoming?task=${task}`);
	await expect(switcher(page)).toContainText(team.name);
	await expect(page).toHaveURL(new RegExp(`/projects/${alpha}\\?task=${task}$`));
	const detail = page.getByRole('complementary', { name: 'Task details' });
	await expect(detail.getByLabel('Task title')).toHaveValue('Graft the pears');

	// What is in none of them still says so.
	await page.goto(`/projects/0193a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b`);
	await expect(page.getByText("This project isn't here")).toBeVisible();
	await expect(switcher(page)).toContainText(team.name);
});
