// Browse, the phone's tab for everything the sidebar holds on a wider
// screen: the workspace's own pages, saved views, projects and the trash.
// Everyone here is someone new, since what they fold, hide and make would
// show in the shared owner's other tests.
import { expect, request, test, type Browser, type Locator, type Page } from '@playwright/test';
import { SYNC_SCHEMA } from '../src/lib/sync/entities';
import { keyBetween } from '../src/lib/sync/sortkey';
import { axe, settle } from './axe';
import { apiCall, hold, INVITER, newPerson, SIGNED_OUT } from './helpers';

const main = (page: Page) => page.locator('#main');
const tabs = (page: Page) => page.locator('nav.tabs');
const tiles = (page: Page) =>
	main(page).getByRole('navigation', { name: 'Workspace', exact: true }).getByRole('link');
const views = (page: Page) => main(page).getByRole('list', { name: 'Saved views' });
const projects = (page: Page) => main(page).getByRole('list', { name: 'Projects', exact: true });
/** A row by its name, which its type or its count follows. */
const row = (list: Locator, name: string) =>
	list.getByRole('link', { name: new RegExp(`^${name}\\b`) });
const button = (page: Page, name: string) => main(page).getByRole('button', { name, exact: true });
const archivedLink = (page: Page) => main(page).getByRole('link', { name: /^Archived projects/ });

const atPath = (path: string) => (url: URL) => url.pathname === path;

async function openBrowse(page: Page, ws: string) {
	await page.goto(`/browse?ws=${ws}`);
	await expect(page.getByRole('heading', { level: 1, name: 'Browse', exact: true })).toBeVisible();
	await expect(page).toHaveURL(atPath('/browse'));
}

/** Someone new in a workspace with nothing in it, and a way to put things there. */
async function someone(browser: Browser, name: string) {
	const { page, context, workspace } = await newPerson(() => browser.newContext(SIGNED_OUT), name);
	const ws = workspace.id;
	const make = async (entity: string, body: unknown) => {
		const res = await apiCall(page, 'POST', `/workspaces/${ws}/${entity}`, body);
		expect(res.status, `${entity} ${JSON.stringify(res.body)}`).toBe(201);
		return res.body.id as string;
	};
	return { page, context, ws, make };
}

/** The same with two views, two projects in use and one archived. */
async function furnished(browser: Browser, name: string) {
	const own = await someone(browser, name);
	const { page, ws, make } = own;
	const me = (await apiCall(page, 'GET', '/me')).body.id as string;
	const garden = await make('projects', { name: 'Garden', sort_key: 'a0' });
	const house = await make('projects', { name: 'House', sort_key: 'a1' });
	const old = await make('projects', { name: 'Allotment', sort_key: 'a2' });
	const put = await apiCall(page, 'PATCH', `/workspaces/${ws}/projects/${old}`, {
		archived_at: new Date().toISOString()
	});
	expect(put.status).toBeLessThan(300);
	await make('tasks', { project_id: garden, title: 'Order seeds' });
	await make('tasks', { project_id: garden, title: 'Turn the compost' });
	await make('tasks', {
		project_id: garden,
		title: 'Rake the leaves',
		completed_at: new Date().toISOString()
	});
	const view = (name: string, type: string, owner_id: string | null, sort_key: string) =>
		make('saved-views', {
			name,
			type,
			project_id: null,
			owner_id,
			config: { filter: {} },
			sort_key
		});
	const mine = await view('Mine', 'list', me, 'a0');
	const shared = await view('Everyone', 'board', null, 'a1');
	return { ...own, me, garden, house, mine, shared, view };
}

/** Many rows at once, pushed as the app would, since one request each would take too long. */
async function many(
	page: Page,
	ws: string,
	entity: string,
	count: number,
	fields: (n: number) => Record<string, unknown>
) {
	let key: string | null = null;
	const ops = Array.from({ length: count }, (_, i) => {
		key = keyBetween(key, null);
		return {
			opId: crypto.randomUUID(),
			entity,
			id: crypto.randomUUID(),
			hlc: `${String(Date.now()).padStart(13, '0')}-${i.toString(16).padStart(4, '0')}-e2e`,
			fields: { ...fields(i + 1), sort_key: key }
		};
	});
	const pushed = await apiCall(page, 'POST', `/workspaces/${ws}/sync/push`, {
		schema: SYNC_SCHEMA,
		ops
	});
	expect(pushed.status, JSON.stringify(pushed.body)).toBe(200);
	const refused = pushed.body.results.filter((r: { status: string }) => r.status !== 'applied');
	expect(refused).toEqual([]);
}

/** The part of the page that scrolls, under the title. */
const scroller = (page: Page) => main(page).locator('.body');

/** Whether anything makes the page scroll sideways, or is cut off at the screen's edge. */
const sideways = (page: Page) =>
	page.evaluate(
		() =>
			document.documentElement.scrollWidth > document.documentElement.clientWidth ||
			[...document.querySelectorAll('#main *')].some(
				(el) => el.getBoundingClientRect().right > innerWidth + 1
			)
	);

test.describe('on a phone', () => {
	test.skip(({ isMobile }) => !isMobile, 'Browse is a phone’s tab');

	test('every tile, view, project and link goes where it says', async ({ browser }) => {
		const { page, context, ws, garden, house, mine, shared } = await furnished(browser, 'Bree');
		await openBrowse(page, ws);
		await expect(page).toHaveTitle('Browse · Mila');
		await expect(tiles(page)).toHaveText(['Wiki', 'Files', 'Time', 'Reports']);

		const links: [Locator, string][] = [
			...['Wiki', 'Files', 'Time', 'Reports'].map((name): [Locator, string] => [
				tiles(page).and(page.getByRole('link', { name, exact: true })),
				`/${name.toLowerCase()}`
			]),
			[row(views(page), 'Mine'), `/views/${mine}`],
			[row(views(page), 'Everyone'), `/views/${shared}`],
			[row(projects(page), 'Garden'), `/projects/${garden}`],
			[row(projects(page), 'House'), `/projects/${house}`],
			[archivedLink(page), '/projects'],
			[main(page).getByRole('link', { name: 'Trash', exact: true }), '/trash']
		];
		for (const [link, path] of links) {
			await link.click();
			await expect(page).toHaveURL(atPath(path));
			// Still the tab the person came from, and the way back.
			const browse = tabs(page).getByRole('link', { name: 'Browse' });
			await expect(browse, path).toHaveAttribute('aria-current', 'page');
			await browse.click();
			await expect(page).toHaveURL(atPath('/browse'));
		}
		await context.close();
	});

	test('Browse is the current tab on every page it leads to, and on no other', async ({
		browser
	}) => {
		const { page, context, ws, garden, mine } = await furnished(browser, 'Tabby');
		await openBrowse(page, ws);
		const current = tabs(page).locator('[aria-current="page"]');
		for (const path of [
			'/browse',
			'/projects',
			`/projects/${garden}`,
			`/views/${mine}`,
			'/wiki',
			'/files',
			'/time',
			'/reports',
			'/trash'
		]) {
			await page.goto(path);
			await expect(current, path).toHaveText(['Browse']);
		}
		for (const [path, name] of [
			['/', 'Inbox'],
			['/today', 'My Day'],
			['/upcoming', 'Upcoming']
		]) {
			await page.goto(path);
			await expect(current, path).toHaveText([name]);
		}
		await page.goto('/settings');
		await expect(page.getByRole('heading', { name: 'Settings' })).toBeVisible();
		await expect(current).toHaveCount(0);
		await context.close();
	});

	test('a row says what kind of view it is, or how much a project has open', async ({
		browser
	}) => {
		const { page, context, ws, view } = await furnished(browser, 'Rowan');
		for (const [i, type] of ['calendar', 'table', 'timeline', 'report'].entries())
			await view(`Another ${type}`, type, null, `a${i + 2}`);
		await openBrowse(page, ws);
		await expect(views(page).getByRole('listitem')).toHaveText([
			/^\s*Mine\s*List\s*$/,
			/^\s*Everyone\s*Board\s*$/,
			/^\s*Another calendar\s*Calendar\s*$/,
			/^\s*Another table\s*Table\s*$/,
			/^\s*Another timeline\s*Timeline\s*$/,
			/^\s*Another report\s*Report\s*$/
		]);
		// One's own and one the workspace shares, as the sidebar marks them.
		await expect(row(views(page), 'Mine').locator('svg.lucide-layers')).toBeVisible();
		await expect(row(views(page), 'Everyone').locator('svg.lucide-users')).toBeVisible();

		// Done tasks aren't counted, and an archived project is behind its link.
		await expect(row(projects(page), 'Garden')).toContainText('2 open');
		await expect(row(projects(page), 'House')).toContainText('0 open');
		await expect(main(page).getByText('Allotment')).toHaveCount(0);
		await expect(archivedLink(page)).toContainText('1');

		// A finger's size, and one line each.
		await settle(page);
		for (const link of [
			row(views(page), 'Mine'),
			row(projects(page), 'Garden'),
			archivedLink(page),
			main(page).getByRole('link', { name: 'Trash', exact: true })
		]) {
			const { height } = (await link.boundingBox())!;
			expect(height).toBeGreaterThanOrEqual(52);
			expect(height).toBeLessThanOrEqual(56);
		}
		await axe(page);
		await context.close();
	});

	test('New view makes one and opens it', async ({ browser }) => {
		const { page, context, ws } = await someone(browser, 'Nia');
		await openBrowse(page, ws);
		await button(page, 'New view').click();
		await expect(page).toHaveURL(/\/views\/[\w-]+$/);
		await expect(page.getByLabel('View name')).toHaveValue('New view');
		await tabs(page).getByRole('link', { name: 'Browse' }).click();
		await expect(row(views(page), 'New view')).toContainText('List');
		await context.close();
	});

	test('New project asks for a name in a sheet, and gives focus back', async ({ browser }) => {
		const { page, context, ws } = await someone(browser, 'Pilar');
		await openBrowse(page, ws);
		const add = button(page, 'New project');
		const sheet = page.getByRole('dialog', { name: 'New project', exact: true });
		await add.click();
		await expect(sheet).toBeVisible();
		// It starts with typing.
		await expect(sheet.getByLabel('Project name')).toBeFocused();
		await axe(page);
		await page.keyboard.press('Escape');
		await expect(sheet).toHaveCount(0);
		await expect(add).toBeFocused();

		await add.click();
		await sheet.getByLabel('Project name').fill('Shed');
		await sheet.getByRole('button', { name: 'Create', exact: true }).click();
		await expect(page).toHaveURL(/\/projects\/[\w-]+$/);
		await expect(page.getByLabel('Project name')).toHaveValue('Shed');
		await expect(sheet).toHaveCount(0);
		await tabs(page).getByRole('link', { name: 'Browse' }).click();
		await expect(row(projects(page), 'Shed')).toContainText('0 open');
		await context.close();
	});

	test('a new project can come from a template', async ({ browser }) => {
		const { page, context, ws, make } = await someone(browser, 'Tomas');
		await make('templates', {
			kind: 'project',
			name: 'Event plan',
			data: {
				v: 1,
				tasks: [{ id: 't1', title: 'Book the hall' }],
				project: {
					id: 'p1',
					name: 'Event plan',
					description: '',
					icon: '',
					color: 'green',
					statuses: [{ id: 's1', name: 'To do', category: 'todo' }]
				}
			}
		});
		await openBrowse(page, ws);
		const sheet = page.getByRole('dialog', { name: 'New project', exact: true });
		const from = page.getByRole('dialog', { name: 'New project from a template' });
		await button(page, 'New project').click();
		await sheet.getByRole('button', { name: 'From a template' }).click();
		await expect(from).toBeVisible();
		await axe(page);
		// Closed without making one, focus is still somewhere on the page.
		await from.getByRole('button', { name: 'Cancel' }).click();
		await expect(from).toBeHidden();
		await expect
			.poll(() => page.evaluate(() => document.activeElement?.tagName ?? 'BODY'))
			.not.toBe('BODY');

		await openBrowse(page, ws);
		await button(page, 'New project').click();
		await sheet.getByRole('button', { name: 'From a template' }).click();
		await from.getByLabel('Project name').fill('Summer fair');
		await from.getByRole('button', { name: 'Make Summer fair' }).click();
		await expect(page).toHaveURL(/\/projects\/[\w-]+$/);
		await expect(page.getByLabel('Project name')).toHaveValue('Summer fair');
		await expect(page.getByRole('list', { name: 'Tasks' })).toContainText('Book the hall');
		await context.close();
	});

	test('a section folds away, and stays so on this device', async ({ browser }) => {
		const { page, context, ws } = await furnished(browser, 'Fola');
		await openBrowse(page, ws);
		for (const name of ['Views', 'Projects'])
			await expect(
				main(page).getByRole('heading', { level: 2, name }).getByRole('button', { name })
			).toHaveAttribute('aria-expanded', 'true');

		await button(page, 'Views').click();
		await expect(button(page, 'Views')).toHaveAttribute('aria-expanded', 'false');
		await expect(views(page)).toBeHidden();
		await expect(row(projects(page), 'Garden')).toBeVisible();
		await page.reload();
		await expect(button(page, 'Views')).toHaveAttribute('aria-expanded', 'false');
		await expect(row(projects(page), 'Garden')).toBeVisible();
		await expect(views(page)).toBeHidden();

		await button(page, 'Views').click();
		await expect(row(views(page), 'Mine')).toBeVisible();
		await button(page, 'Projects').click();
		await expect(projects(page)).toBeHidden();
		await page.reload();
		await expect(button(page, 'Projects')).toHaveAttribute('aria-expanded', 'false');
		await expect(row(views(page), 'Mine')).toBeVisible();
		await expect(projects(page)).toBeHidden();
		await context.close();
	});

	test('a sidebar collapsed on this device holds no section open', async ({ browser }) => {
		const { page, context, ws } = await furnished(browser, 'Cole');
		await page.addInitScript(() => localStorage.setItem('mila.sidebar.collapsed', '1'));
		await openBrowse(page, ws);
		await expect(row(views(page), 'Mine')).toBeVisible();
		for (const [name, list] of [
			['Views', views(page)],
			['Projects', projects(page)]
		] as const) {
			await button(page, name).click();
			await expect(button(page, name)).toHaveAttribute('aria-expanded', 'false');
			await expect(list).toBeHidden();
		}
		await page.reload();
		await expect(button(page, 'Views')).toHaveAttribute('aria-expanded', 'false');
		await expect(views(page)).toBeHidden();
		await context.close();
	});

	test('what a person hid from the sidebar is left out', async ({ browser }) => {
		const { page, context, ws } = await furnished(browser, 'Hedy');
		const hide = async (sidebarHidden: string[]) => {
			const res = await apiCall(page, 'PATCH', '/me/settings/preferences', { sidebarHidden });
			expect(res.status).toBeLessThan(300);
			await openBrowse(page, ws);
		};
		await hide(['wiki', 'reports', 'views']);
		await expect(tiles(page)).toHaveText(['Files', 'Time']);
		await expect(row(projects(page), 'Garden')).toBeVisible();
		await expect(button(page, 'Views')).toHaveCount(0);
		await expect(button(page, 'New view')).toHaveCount(0);
		await expect(views(page)).toHaveCount(0);

		await hide(['wiki', 'files', 'time', 'reports', 'projects']);
		await expect(row(views(page), 'Mine')).toBeVisible();
		await expect(
			main(page).getByRole('navigation', { name: 'Workspace', exact: true })
		).toHaveCount(0);
		await expect(button(page, 'Projects')).toHaveCount(0);
		await expect(button(page, 'New project')).toHaveCount(0);
		await expect(projects(page)).toHaveCount(0);
		// The trash can't be hidden.
		await expect(main(page).getByRole('link', { name: 'Trash', exact: true })).toBeVisible();
		await context.close();
	});

	test('a workspace with nothing in it says so', async ({ browser }) => {
		const { page, context, ws } = await someone(browser, 'Enzo');
		await openBrowse(page, ws);
		await expect(main(page).getByText('No saved views yet')).toBeVisible();
		await expect(main(page).getByText('No projects yet')).toBeVisible();
		await expect(archivedLink(page)).toHaveCount(0);
		await expect(button(page, 'New view')).toBeVisible();
		await expect(button(page, 'New project')).toBeVisible();
		await axe(page);
		await context.close();
	});

	test('a guest gets what is shared with them, and no button they can’t use', async ({
		browser
	}) => {
		const { page, context, workspace } = await newPerson(
			() => browser.newContext(SIGNED_OUT),
			'Gwen',
			'guest'
		);
		// The workspace is the inviter's, who puts in it what the guest sees.
		const baseURL = test.info().project.use.baseURL!;
		const inviter = await request.newContext({
			baseURL,
			storageState: INVITER,
			extraHTTPHeaders: { Origin: baseURL }
		});
		const at = `/api/v1/workspaces/${workspace.id}`;
		const make = async (entity: string, data: unknown) => {
			const res = await inviter.post(`${at}/${entity}`, { data });
			expect(res.status(), await res.text()).toBe(201);
			return (await res.json()).id as string;
		};
		const project = await make('projects', { name: 'Garden' });
		await make('projects', { name: 'Private' });
		await make('saved-views', {
			project_id: project,
			name: 'Garden board',
			type: 'board',
			config: { filter: {} }
		});
		const me = (await apiCall(page, 'GET', '/me')).body.id as string;
		const shared = await inviter.put(`${at}/projects/${project}/guests/${me}`);
		expect(shared.status()).toBeLessThan(300);
		await inviter.dispose();

		await openBrowse(page, workspace.id);
		await expect(tabs(page).getByRole('link')).toHaveText(['My Day', 'Upcoming', 'Browse']);
		await expect(row(projects(page), 'Garden')).toBeVisible();
		await expect(row(views(page), 'Garden board')).toContainText('Board');
		await expect(tiles(page)).toHaveText(['Files', 'Time', 'Reports']);
		await expect(main(page).getByText('Private')).toHaveCount(0);
		await expect(button(page, 'New view')).toHaveCount(0);
		await expect(button(page, 'New project')).toHaveCount(0);

		// Nor does the held menu offer what the server would refuse.
		await hold(row(projects(page), 'Garden'));
		const menu = page.getByRole('menu', { name: 'Garden, project actions' });
		await expect(menu.getByRole('menuitem', { name: 'Open', exact: true })).toBeVisible();
		for (const name of ['Rename', 'Archive', 'Delete'])
			await expect(menu.getByRole('menuitem', { name, exact: true })).toHaveCount(0);
		await page.keyboard.press('Escape');
		await expect(menu).toHaveCount(0);

		// Their start page is Projects, which is under Browse.
		await page.goto('/');
		await expect(page).toHaveURL(atPath('/projects'));
		await expect(tabs(page).locator('[aria-current="page"]')).toHaveText(['Browse']);
		await context.close();
	});

	test('a held view and a held project bring their menus up as sheets', async ({ browser }) => {
		const { page, context, ws, mine } = await furnished(browser, 'Holly');
		await openBrowse(page, ws);
		await hold(row(projects(page), 'House'));
		const project = page.getByRole('menu', { name: 'House, project actions' });
		await expect(project).toBeVisible();
		await expect(page.locator('.cmenu.sheet')).toBeVisible();
		await axe(page);
		// Archived, it leaves the list for the link under it; undone, it is back.
		await project.getByRole('menuitem', { name: 'Archive', exact: true }).click();
		await expect(row(projects(page), 'House')).toHaveCount(0);
		await expect(archivedLink(page)).toContainText('2');
		await page.getByRole('button', { name: 'Undo' }).click();
		await expect(row(projects(page), 'House')).toBeVisible();
		await expect(archivedLink(page)).toContainText('1');

		await hold(row(views(page), 'Mine'));
		const view = page.getByRole('menu', { name: 'Mine, view actions' });
		await expect(view).toBeVisible();
		// The hold opened the menu, not the view under the finger.
		await expect(page).toHaveURL(atPath('/browse'));
		await view.getByRole('menuitem', { name: 'Rename', exact: true }).click();
		await expect(page).toHaveURL(atPath(`/views/${mine}`));
		await expect(page.getByLabel('View name')).toBeFocused();
		await context.close();
	});

	test('names at their longest shorten in place, and nothing scrolls sideways', async ({
		browser
	}) => {
		const { page, context, ws, make } = await someone(browser, 'Lon');
		await make('projects', { name: 'P'.repeat(200) });
		await make('saved-views', { name: 'V'.repeat(80), type: 'timeline', config: { filter: {} } });
		await openBrowse(page, ws);
		const width = page.viewportSize()!.width;
		for (const [link, said] of [
			[row(views(page), 'V'.repeat(80)), 'Timeline'],
			[row(projects(page), 'P'.repeat(200)), '0 open']
		] as const) {
			await expect(link).toBeVisible();
			await settle(page);
			expect((await link.boundingBox())!.height).toBeLessThanOrEqual(56);
			// What follows the name is still on the screen, whole.
			const box = (await link.getByText(said, { exact: true }).boundingBox())!;
			expect(box.x).toBeGreaterThanOrEqual(0);
			expect(box.x + box.width).toBeLessThanOrEqual(width);
		}
		expect(await sideways(page)).toBe(false);
		await context.close();
	});

	test('more views and projects than are drawn at first all come as it is scrolled', async ({
		browser
	}) => {
		const { page, context, ws } = await someone(browser, 'Manny');
		await many(page, ws, 'saved_view', 65, (n) => ({
			name: `View ${n}`,
			type: 'list',
			project_id: null,
			owner_id: null,
			config: { filter: {} }
		}));
		await many(page, ws, 'project', 65, (n) => ({ name: `Project ${n}` }));
		await openBrowse(page, ws);
		await expect(row(views(page), 'View 1')).toBeVisible();
		// Half a screen at a time, as a finger would, until the end stays the end.
		await expect
			.poll(
				() =>
					scroller(page).evaluate((el) => {
						el.scrollBy(0, el.clientHeight / 2);
						return el.scrollTop + el.clientHeight >= el.scrollHeight - 1;
					}),
				{ intervals: [50], timeout: 20_000 }
			)
			.toBe(true);
		await expect(projects(page).getByRole('listitem')).toHaveCount(65);
		await expect(views(page).getByRole('listitem')).toHaveCount(65);
		await expect(row(views(page), 'View 65')).toBeAttached();
		await scroller(page).evaluate((el) => el.scrollTo(0, el.scrollHeight));
		await expect(row(projects(page), 'Project 65')).toBeInViewport();
		await expect(main(page).getByRole('link', { name: 'Trash', exact: true })).toBeInViewport();
		await context.close();
	});

	test('switching workspaces on Browse starts at the top of the other one', async ({ browser }) => {
		const { page, context, ws } = await someone(browser, 'Swann');
		const all = (await apiCall(page, 'GET', '/workspaces')).body as {
			id: string;
			name: string;
			isPersonal: boolean;
		}[];
		const own = all.find((w) => w.isPersonal)!;
		// Both longer than the screen, so either could stay scrolled.
		await many(page, ws, 'project', 30, (n) => ({ name: `Team ${n}` }));
		await many(page, own.id, 'project', 30, (n) => ({ name: `Own ${n}` }));
		// Browse is where the person was last in each.
		await openBrowse(page, own.id);
		await expect(row(projects(page), 'Own 1')).toBeVisible();
		await openBrowse(page, ws);
		await expect(row(projects(page), 'Team 1')).toBeVisible();
		await scroller(page).evaluate((el) => el.scrollTo(0, el.scrollHeight));
		await expect(row(projects(page), 'Team 30')).toBeInViewport();

		await page.getByRole('button', { name: /^Switch workspace/ }).click();
		await page.getByRole('button', { name: own.name, exact: true }).click();
		await expect(row(projects(page), 'Own 1')).toBeAttached();
		await expect(page).toHaveURL(atPath('/browse'));
		await expect(tiles(page).first()).toBeInViewport();
		expect(await scroller(page).evaluate((el) => el.scrollTop)).toBe(0);
		await context.close();
	});

	test('sharing a held view opens the shared one, and Back returns to Browse', async ({
		browser
	}) => {
		const { page, context, ws, mine } = await furnished(browser, 'Shay');
		await openBrowse(page, ws);
		await hold(row(views(page), 'Mine'));
		await page
			.getByRole('menu', { name: 'Mine, view actions' })
			.getByRole('menuitem', { name: 'Share with the workspace' })
			.click();
		await expect(page).toHaveURL(/\/views\/[\w-]+$/);
		await expect(page).not.toHaveURL(atPath(`/views/${mine}`));
		await expect(page.getByLabel('View name')).toHaveValue('Mine');
		await page.goBack();
		await expect(page).toHaveURL(atPath('/browse'));
		await expect(row(views(page), 'Mine')).toHaveCount(1);
		await expect(row(views(page), 'Mine').locator('svg.lucide-users')).toBeVisible();
		await context.close();
	});

	test('the largest type on the narrowest phone cuts no tile’s name off', async ({ browser }) => {
		const { page, context, ws } = await someone(browser, 'Xandra');
		const res = await apiCall(page, 'PATCH', '/me/settings/preferences', { fontSize: 'xxl' });
		expect(res.status).toBeLessThan(300);
		await page.setViewportSize({ width: 320, height: 640 });
		await openBrowse(page, ws);
		await expect(page.locator('html')).toHaveAttribute('data-font-size', 'xxl');
		await page.evaluate(() => document.fonts.ready);
		await settle(page);
		await expect(tiles(page)).toHaveText(['Wiki', 'Files', 'Time', 'Reports']);
		const cut = await tiles(page).evaluateAll((all) =>
			all.flatMap((tile) => {
				const edge = tile.getBoundingClientRect();
				return [tile, ...tile.querySelectorAll('*:not(svg, svg *)')]
					.filter(
						(el) =>
							el.scrollWidth > el.clientWidth + 1 || el.getBoundingClientRect().right > edge.right
					)
					.map((el) => `${tile.textContent?.trim()}: ${el.scrollWidth} in ${el.clientWidth}`);
			})
		);
		expect(cut).toEqual([]);
		expect(await sideways(page)).toBe(false);
		await context.close();
	});
});

test('a wide window’s sidebar has no Browse, and its address still works from the keyboard', async ({
	browser,
	isMobile
}) => {
	test.skip(isMobile, 'a phone has no sidebar');
	const { page, context, ws, garden } = await furnished(browser, 'Wyn');
	await openBrowse(page, ws);
	await expect(tabs(page)).toBeHidden();
	const sidebar = page.getByRole('navigation', { name: 'Main' });
	await expect(sidebar.getByRole('link', { name: 'Inbox', exact: true })).toBeVisible();
	await expect(sidebar.getByRole('link', { name: 'Browse' })).toHaveCount(0);

	await expect(tiles(page)).toHaveText(['Wiki', 'Files', 'Time', 'Reports']);
	await expect(row(views(page), 'Everyone')).toContainText('Board');
	await expect(archivedLink(page)).toContainText('1');
	await expect(main(page).getByRole('link', { name: 'Trash', exact: true })).toBeVisible();
	expect(await sideways(page)).toBe(false);
	await axe(page);

	// A collapsed sidebar shows its own lists always; these still fold.
	await sidebar.getByRole('button', { name: 'Collapse sidebar' }).click();
	const fold = button(page, 'Views');
	await fold.focus();
	await page.keyboard.press('Enter');
	await expect(fold).toHaveAttribute('aria-expanded', 'false');
	await expect(views(page)).toBeHidden();
	await expect(fold).toBeFocused();
	await page.keyboard.press('Enter');
	await expect(row(views(page), 'Everyone')).toBeVisible();

	// A row's menu, and focus back on the row after it.
	const link = row(projects(page), 'Garden');
	await link.focus();
	await page.keyboard.press('Shift+F10');
	const menu = page.getByRole('menu', { name: 'Garden, project actions' });
	await expect(menu.getByRole('menuitem', { name: 'Open', exact: true })).toBeFocused();
	await page.keyboard.press('Escape');
	await expect(menu).toHaveCount(0);
	await expect(link).toBeFocused();

	// New project, and focus back on its button after Escape.
	const add = button(page, 'New project');
	const sheet = page.getByRole('dialog', { name: 'New project', exact: true });
	await add.focus();
	await page.keyboard.press('Enter');
	await expect(sheet.getByLabel('Project name')).toBeFocused();
	await page.keyboard.press('Escape');
	await expect(sheet).toHaveCount(0);
	await expect(add).toBeFocused();

	await link.focus();
	await page.keyboard.press('Enter');
	await expect(page).toHaveURL(atPath(`/projects/${garden}`));
	await context.close();
});
