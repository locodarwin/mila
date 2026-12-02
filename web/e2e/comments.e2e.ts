import { expect, test, type Browser, type Page } from '@playwright/test';
import { apiCall, linkFromEmail, newMember, OWNER, SIGNED_OUT } from './helpers';
import { axe } from './axe';

// Comments: who can be named and mentioned, and what a comment can link to.
test.use({ storageState: OWNER });

const panel = (page: Page) => page.getByRole('complementary', { name: 'Task details' });
const box = (page: Page) => panel(page).getByLabel('New comment');
const send = (page: Page) => panel(page).getByRole('button', { name: 'Comment', exact: true });
const list = (page: Page, name: string) => panel(page).getByRole('listbox', { name });

/**
 * A shared workspace with a member, a guest given the Garden project, and a
 * guest given only another project, all opening the same task or a task of theirs.
 */
async function team(page: Page, browser: Browser) {
	const open = () => browser.newContext(SIGNED_OUT);
	const { page: gus, workspace } = await newMember(page, open, 'Gus', 'guest');
	const ws = workspace.id;
	const join = async (name: string, role: string) => {
		const email = `${name.toLowerCase()}-${Date.now()}-${Math.floor(Math.random() * 1e6)}@example.com`;
		const inv = await apiCall(page, 'POST', `/workspaces/${ws}/invites`, { email, role });
		expect(inv.status).toBe(201);
		const context = await open();
		const own = await context.newPage();
		await own.goto(await linkFromEmail(email));
		await own.getByLabel('Your name').fill(name);
		await own.getByRole('button', { name: /^Join/ }).click();
		// A guest has no inbox, and arrives at Projects.
		const arrives = role === 'guest' ? 'Projects' : 'Inbox';
		await expect(own.getByRole('heading', { level: 1, name: arrives, exact: true })).toBeVisible();
		return own;
	};
	const mo = await join('Mo', 'member');
	const lou = await join('Lou', 'guest');
	const idOf = async (p: Page) => (await apiCall(p, 'GET', '/me')).body.id as string;
	const make = async (entity: string, body: unknown) =>
		(await apiCall(page, 'POST', `/workspaces/${ws}/${entity}`, body)).body.id as string;
	const project = await make('projects', { name: 'Garden' });
	const other = await make('projects', { name: 'Elsewhere' });
	const status = await make('statuses', { project_id: project, name: 'To do', category: 'todo' });
	const task = await make('tasks', { project_id: project, status_id: status, title: 'Beds' });
	const second = await make('tasks', {
		project_id: project,
		status_id: status,
		title: 'Paint the shed'
	});
	const hidden = await make('tasks', { project_id: other, title: 'Secret plans' });
	const shared = async (p: string, who: Page) =>
		expect(
			(await apiCall(page, 'PUT', `/workspaces/${ws}/projects/${p}/guests/${await idOf(who)}`))
				.status
		).toBeLessThan(300);
	await shared(project, gus);
	await shared(other, lou);
	return {
		ws,
		project,
		task,
		second,
		hidden,
		gus,
		mo,
		lou,
		url: `/projects/${project}?ws=${ws}&task=${task}`
	};
}

test('a guest sees who commented, and can mention who can reach the task', async ({
	page,
	browser
}) => {
	const { url, gus, mo } = await team(page, browser);
	const ownerName = (await apiCall(page, 'GET', '/me')).body.name as string;

	await mo.goto(url);
	await box(mo).fill('Looks good to me');
	await send(mo).click();

	await gus.goto(url);
	const comments = panel(gus).getByRole('list', { name: 'Comments' });
	await expect(comments.getByText('Looks good to me')).toBeVisible();
	await expect(comments.getByText('Mo', { exact: true })).toBeVisible();
	await expect(comments.getByText('Someone')).toHaveCount(0);

	// The guest's list holds the members, and not a guest of another project.
	await box(gus).click();
	await box(gus).pressSequentially('@');
	const people = list(gus, 'People to mention');
	await expect(people.getByRole('option', { name: 'Mo' })).toBeVisible();
	await expect(people.getByRole('option', { name: ownerName })).toBeVisible();
	await expect(people.getByRole('option', { name: 'Lou' })).toHaveCount(0);
	await expect(people.getByRole('option', { name: 'Gus' })).toHaveCount(0);
	await axe(gus);

	// A name nobody with access has says so, rather than looking like it worked.
	await box(gus).pressSequentially('Lou');
	await expect(
		panel(gus).locator('p', { hasText: 'Nobody with access to this has that name.' })
	).toBeVisible();

	// A guest's own mention reaches the member.
	await box(gus).fill('');
	await box(gus).pressSequentially('@Mo');
	await people.getByRole('option', { name: 'Mo' }).click();
	await box(gus).pressSequentially('what do you think?');
	await send(gus).click();
	await expect(mo.getByRole('button', { name: /^Notifications, \d+ unread/ })).toBeVisible();
});

test('a member can mention a guest the project is shared with, who is told', async ({
	page,
	browser
}) => {
	const { url, gus, mo } = await team(page, browser);
	await mo.goto(url);
	await box(mo).click();
	await box(mo).pressSequentially('@');
	const people = list(mo, 'People to mention');
	await expect(people.getByRole('option', { name: 'Gus' })).toBeVisible();
	await expect(people.getByRole('option', { name: 'Lou' })).toHaveCount(0);

	await box(mo).pressSequentially('Gu');
	await people.getByRole('option', { name: 'Gus' }).click();
	await box(mo).pressSequentially('can you check this?');
	await send(mo).click();

	const bell = gus.getByRole('button', { name: 'Notifications, 1 unread' });
	await expect(bell).toBeVisible();
	await bell.click();
	await expect(gus.getByRole('dialog', { name: 'Notifications' })).toContainText(
		'Mo mentioned you in Beds'
	);
});

test('a guest gets no addresses', async ({ page, browser }) => {
	const { ws, gus } = await team(page, browser);
	const people = await apiCall(gus, 'GET', `/workspaces/${ws}/people`);
	expect(people.status).toBe(200);
	expect(JSON.stringify(people.body)).not.toContain('@');
	expect((await apiCall(gus, 'GET', `/workspaces/${ws}/members`)).status).toBe(403);
});

test('a pasted address becomes a link, and punctuation stays out of it', async ({
	page,
	browser
}) => {
	const { ws, url, task, mo } = await team(page, browser);
	await mo.goto(url);
	await box(mo).fill('See https://example.com/a?b=1, or (http://example.org/x).');
	await send(mo).click();
	const comments = panel(mo).getByRole('list', { name: 'Comments' });
	const first = comments.getByRole('link', { name: 'https://example.com/a?b=1' });
	await expect(first).toHaveAttribute('href', 'https://example.com/a?b=1');
	await expect(first).toHaveAttribute('target', '_blank');
	await expect(first).toHaveAttribute('rel', /noopener/);
	await expect(comments.getByRole('link', { name: 'http://example.org/x' })).toHaveAttribute(
		'href',
		'http://example.org/x'
	);
	// A path that the browser would take to another site goes there, in a new tab.
	const away = await apiCall(mo, 'POST', `/workspaces/${ws}/comments`, {
		task_id: task,
		body: 'Not ours: [away](/\\evil.example/x)'
	});
	expect(away.status).toBeLessThan(300);
	const off = comments.getByRole('link', { name: 'away' });
	await expect(off).toHaveAttribute('href', 'http://evil.example/x');
	await expect(off).toHaveAttribute('target', '_blank');
	// Anything but a web address stays as words.
	await box(mo).fill('Not a link: javascript:alert(1) or ftp://example.com');
	await send(mo).click();
	await expect(comments.getByText('javascript:alert(1)')).toBeVisible();
	await expect(comments.getByRole('link', { name: /javascript|ftp/ })).toHaveCount(0);
});

test('an address of this Mila opens in the app, in the same tab', async ({ page }) => {
	await page.goto('/');
	const ws = (await apiCall(page, 'POST', '/workspaces', { name: `Links ${Date.now()}` })).body
		.id as string;
	const make = async (entity: string, body: unknown) =>
		(await apiCall(page, 'POST', `/workspaces/${ws}/${entity}`, body)).body.id as string;
	const project = await make('projects', { name: 'Orchard' });
	const status = await make('statuses', { project_id: project, name: 'To do', category: 'todo' });
	const task = await make('tasks', { project_id: project, status_id: status, title: 'Prune' });
	const other = await make('tasks', { project_id: project, status_id: status, title: 'Graft' });
	// Opening the project's wiki makes its main page.
	await page.goto(`/projects/${project}?ws=${ws}&tab=wiki`);
	let main = '';
	await expect
		.poll(async () => {
			const pages = await apiCall(page, 'GET', `/workspaces/${ws}/pages?project_id=${project}`);
			main = pages.body?.items?.[0]?.id ?? '';
			return main;
		})
		.not.toBe('');

	// Pasted as it was copied from the address bar.
	const origin = new URL(page.url()).origin;
	const wikiAddress = `${origin}/projects/${project}?tab=wiki&page=${main}`;
	await page.goto(`/projects/${project}?ws=${ws}&task=${task}`);
	await box(page).fill(`The plan: ${wikiAddress}`);
	await send(page).click();
	await box(page).fill(`Then ${origin}/?task=${other}.`);
	await send(page).click();

	const comments = panel(page).getByRole('list', { name: 'Comments' });
	const toTask = comments.getByRole('link', { name: `${origin}/?task=${other}` });
	await expect(toTask).not.toHaveAttribute('target');
	// A task's own address opens it over the page.
	await toTask.click();
	await expect(panel(page).getByLabel('Task title')).toHaveValue('Graft');
	await expect(page).toHaveURL(new RegExp(`/projects/${project}\\?.*task=${other}`));
	expect(page.context().pages()).toHaveLength(1);

	await page.goto(`/projects/${project}?ws=${ws}&task=${task}`);
	const toWiki = comments.getByRole('link', { name: wikiAddress });
	await expect(toWiki).toHaveAttribute('href', wikiAddress);
	await expect(toWiki).not.toHaveAttribute('target');
	await toWiki.click();
	await expect(page).toHaveURL(wikiAddress);
	await expect(page.getByRole('tab', { name: 'Wiki' })).toHaveAttribute('aria-selected', 'true');
	expect(page.context().pages()).toHaveLength(1);
});

test('/task refers to a task, follows its title, and opens it', async ({ page, browser }) => {
	const { ws, url, task, second, mo } = await team(page, browser);
	await mo.goto(url);
	await box(mo).click();
	await box(mo).pressSequentially('/');
	// At the start of a line, the blocks a comment may hold come after the two commands.
	const commands = list(mo, 'Commands');
	await expect(commands.getByRole('option')).toHaveText([
		'/task: Refer to a task',
		'/wiki: Refer to a wiki page',
		'Heading',
		'Bulleted list',
		'Numbered list',
		'Checklist',
		'Code block',
		'Quote'
	]);
	await box(mo).press('Enter');
	await expect(box(mo)).toHaveText(/^\/task\s$/);
	await box(mo).pressSequentially('Paint');
	await list(mo, 'Tasks')
		.getByRole('option', { name: /Paint the shed/ })
		.click();
	await expect(box(mo).getByRole('link', { name: 'Paint the shed' })).toBeVisible();
	await box(mo).pressSequentially('comes first');
	await send(mo).click();

	const comments = panel(mo).getByRole('list', { name: 'Comments' });
	const link = comments.getByRole('link', { name: 'Paint the shed' });
	await expect(link).toBeVisible();

	// Stored as a plain link, and the box shows it the same way when edited.
	await comments.getByRole('button', { name: 'Edit' }).click();
	const edit = panel(mo).getByLabel('Edit comment');
	await expect(edit).toHaveText('Paint the shed comes first');
	await expect(edit.getByRole('link', { name: 'Paint the shed' })).toBeVisible();
	await panel(mo).getByRole('button', { name: 'Cancel' }).click();
	await expect
		.poll(async () =>
			(await apiCall(mo, 'GET', `/workspaces/${ws}/comments?task_id=${task}`)).body.items.map(
				(c: { body: string }) => c.body
			)
		)
		// Stored without the title, which only those who can open it see.
		.toContain(`[task](/?task=${second}) comes first`);

	// A renamed task shows its new title.
	const renamed = await apiCall(page, 'PATCH', `/workspaces/${ws}/tasks/${second}`, {
		title: 'Paint the barn'
	});
	expect(renamed.status).toBeLessThan(300);
	await expect(comments.getByRole('link', { name: 'Paint the barn' })).toBeVisible();

	await comments.getByRole('link', { name: 'Paint the barn' }).click();
	await expect(panel(mo).getByLabel('Task title')).toHaveValue('Paint the barn');
	await expect(mo).toHaveURL(new RegExp(`task=${second}`));
});

test('a reference someone cannot open does not show its name', async ({ page, browser }) => {
	const { ws, url, task, hidden, gus, mo } = await team(page, browser);
	const made = await apiCall(mo, 'POST', `/workspaces/${ws}/comments`, {
		task_id: task,
		body: `Waiting on [Secret plans](/?task=${hidden})`
	});
	expect(made.status).toBeLessThan(300);
	await gus.goto(url);
	const comments = panel(gus).getByRole('list', { name: 'Comments' });
	await expect(comments.getByText('Waiting on')).toBeVisible();
	await expect(comments).toContainText('a task');
	await expect(comments).not.toContainText('Secret plans');
});

test('/wiki refers to a page or a section of one, and goes there', async ({ page, browser }) => {
	const { ws, project, url, mo } = await team(page, browser);
	const filler = Array.from({ length: 60 }, (_, i) => `Line ${i}`).join('\n\n');
	// Opening the project's wiki makes its main page, which a page hangs from.
	await mo.goto(`/projects/${project}?ws=${ws}&tab=wiki`);
	let main = '';
	await expect
		.poll(async () => {
			const pages = await apiCall(mo, 'GET', `/workspaces/${ws}/pages?project_id=${project}`);
			main = pages.body?.items?.[0]?.id ?? pages.body?.[0]?.id ?? '';
			return main;
		})
		.not.toBe('');
	const made = await apiCall(mo, 'POST', `/workspaces/${ws}/pages`, {
		project_id: project,
		parent_id: main,
		title: 'Planting guide',
		body: `# Soil\n\n${filler}\n\n## When to water\n\nMornings.`
	});
	expect(made.status, JSON.stringify(made.body)).toBeLessThan(300);

	await mo.goto(url);
	await box(mo).click();
	await box(mo).pressSequentially('/wiki Plant');
	await list(mo, 'Wiki pages')
		.getByRole('option', { name: /Planting guide/ })
		.click();
	const sections = list(mo, 'Sections');
	await expect(sections.getByRole('option')).toHaveText([
		'The whole page',
		'Soil',
		'When to water'
	]);
	await sections.getByRole('option', { name: 'When to water' }).click();
	await expect(box(mo).getByRole('link')).toHaveText('Planting guide › When to water');
	await send(mo).click();

	const link = panel(mo)
		.getByRole('list', { name: 'Comments' })
		.getByRole('link', { name: 'Planting guide › When to water' });
	await expect(link).toHaveAttribute('href', /#when-to-water$/);
	await link.click();
	await expect(mo).toHaveURL(/#when-to-water$/);
	await expect(mo.getByRole('heading', { name: 'When to water' })).toBeInViewport();
});

test('the assignee list offers who can reach the task', async ({ page, browser }) => {
	const { url, mo } = await team(page, browser);
	await mo.goto(url);
	await panel(mo).getByRole('button', { name: 'Edit assignees' }).click();
	const menu = mo.locator('.menu:popover-open');
	await expect(menu.getByRole('checkbox', { name: 'Gus' })).toBeVisible();
	await expect(menu.getByRole('checkbox', { name: 'Mo' })).toBeVisible();
	await expect(menu.getByRole('checkbox', { name: 'Lou' })).toHaveCount(0);
});

test('an admin can delete what someone else wrote, and take that back', async ({
	page,
	browser
}) => {
	const { url, mo, gus } = await team(page, browser);
	await gus.goto(url);
	await box(gus).fill('Delete me if you must');
	await send(gus).click();
	const comment = (p: Page) =>
		panel(p).getByRole('list', { name: 'Comments' }).getByRole('listitem');

	// A member has no such button on a guest's comment.
	await mo.goto(url);
	await expect(comment(mo)).toContainText('Delete me if you must');
	await expect(comment(mo).getByRole('button', { name: 'Delete' })).toHaveCount(0);

	await page.goto(url);
	await comment(page).getByRole('button', { name: 'Delete' }).click();
	await expect(comment(page)).toHaveCount(0);
	await page.getByRole('button', { name: 'Undo' }).click();
	await expect(comment(page)).toContainText('Delete me if you must');
});

test('a shared inbox says that it is shared', async ({ page, browser }) => {
	const { ws, mo } = await team(page, browser);
	await mo.goto(`/?ws=${ws}`);
	await expect(mo.getByRole('heading', { name: 'The inbox is clear' })).toBeVisible();
	await expect(mo.getByText('Everyone in this workspace shares it.')).toBeVisible();
});

/** A task of the owner's own, in a workspace of its own, open in the panel. */
async function ownTask(page: Page) {
	await page.goto('/');
	const ws = (await apiCall(page, 'POST', '/workspaces', { name: `Markdown ${Date.now()}` })).body
		.id as string;
	const make = async (entity: string, body: unknown) =>
		(await apiCall(page, 'POST', `/workspaces/${ws}/${entity}`, body)).body.id as string;
	const project = await make('projects', { name: 'Kitchen' });
	const status = await make('statuses', { project_id: project, name: 'To do', category: 'todo' });
	const task = await make('tasks', { project_id: project, status_id: status, title: 'Tiles' });
	await page.goto(`/projects/${project}?ws=${ws}&task=${task}`);
	const bodies = async () =>
		(await apiCall(page, 'GET', `/workspaces/${ws}/comments?task_id=${task}`)).body.items.map(
			(c: { body: string }) => c.body
		) as string[];
	return { ws, task, bodies };
}

test('a comment takes Markdown, typed or from the formatting bar, and shows it', async ({
	page
}) => {
	const { bodies } = await ownTask(page);
	await box(page).click();
	// Typed as Markdown, each turns into what it makes.
	await page.keyboard.type('## Plan');
	await page.keyboard.press('Enter');
	await page.keyboard.type('Buy soil now');
	await page.keyboard.press('Enter');
	await page.keyboard.type('1. first');
	await page.keyboard.press('Enter');
	await page.keyboard.type('second');
	await page.keyboard.press('Enter');
	await page.keyboard.press('Enter');
	await page.keyboard.type('[ ] water');
	await page.keyboard.press('Enter');
	await page.keyboard.press('Enter');
	await page.keyboard.type('> *quiet words*');
	await page.keyboard.press('Enter');
	await page.keyboard.press('Enter');
	await page.keyboard.type('``` let a = 1');
	// From the bar over a word: bold, and the typing goes on where it was.
	await box(page)
		.getByText('Buy soil now')
		.dblclick({ position: { x: 40, y: 8 } });
	const bar = panel(page).getByRole('toolbar', { name: 'Formatting' });
	await expect(bar).toBeVisible();
	await expect(bar.getByRole('button', { name: 'Font' })).toHaveCount(0);
	for (const name of ['Bulleted list', 'Numbered list', 'Checklist', 'Quote', 'Code block'])
		await expect(bar.getByRole('button', { name })).toBeVisible();
	await bar.getByRole('button', { name: 'Bold' }).click();
	await expect(bar.getByRole('button', { name: 'Bold' })).toHaveAttribute('aria-pressed', 'true');
	await page.keyboard.press('End');
	await page.keyboard.type(', please');
	await send(page).click();

	const comment = panel(page).getByRole('list', { name: 'Comments' }).locator(':scope > li');
	await expect(comment.getByRole('heading', { level: 2, name: 'Plan' })).toBeVisible();
	await expect(comment.locator('.comment-text strong')).toHaveText('soil');
	await expect(comment.locator('.comment-text > p')).toHaveText('Buy soil now, please');
	await expect(comment.locator('ol > li')).toHaveText(['first', 'second']);
	await expect(comment.getByRole('checkbox', { name: 'water' })).not.toBeChecked();
	await expect(comment.locator('blockquote em')).toHaveText('quiet words');
	await expect(comment.locator('pre code')).toHaveText('let a = 1');
	await expect(box(page)).toHaveText('');
	// From the top: scrolled, the sticky header half covers a control, which
	// axe reads as a target too small to hit.
	await panel(page)
		.locator('.detail')
		.evaluate((el) => el.scrollTo(0, 0));
	await axe(page);

	await expect
		.poll(async () => (await bodies())[0] ?? '')
		.toBe(
			'## Plan\n\nBuy **soil** now, please\n\n1. first\n2. second\n\n- [ ] water\n\n> *quiet words*\n\n```\nlet a = 1\n```'
		);

	// Its author ticks a box: an edit of the comment, there after a reload.
	await comment.getByRole('checkbox', { name: 'water' }).check();
	await expect.poll(async () => (await bodies())[0] ?? '').toContain('- [x] water');
	await expect(comment).toContainText('edited');
	await page.reload();
	await expect(comment.getByRole('checkbox', { name: 'water' })).toBeChecked();
});

test('only who may change a comment ticks its boxes, and old comments show as they were', async ({
	page,
	browser
}) => {
	const { ws, url, task, mo } = await team(page, browser);
	for (const body of [
		'- [ ] water\n- [x] weed',
		'Line one\nLine two\n<b>not bold</b> and *this*'
	]) {
		const made = await apiCall(mo, 'POST', `/workspaces/${ws}/comments`, { task_id: task, body });
		expect(made.status).toBeLessThan(300);
	}
	await page.goto(url);
	const comments = panel(page).getByRole('list', { name: 'Comments' });
	// Someone else (an owner, even) sees the boxes, but cannot tick them.
	await expect(comments.getByRole('checkbox', { name: 'water' })).toBeDisabled();
	await expect(comments.getByRole('checkbox', { name: 'weed' })).toBeChecked();
	// A line break is a line break, and HTML is only the words typed.
	const old = comments.locator(':scope > li').nth(1);
	await expect(old.locator('p br')).toHaveCount(2);
	await expect(old).toContainText('<b>not bold</b> and this');
	await expect(old.locator('b')).toHaveCount(0);
	await expect(old.locator('em')).toHaveText('this');

	await mo.goto(url);
	const own = panel(mo).getByRole('list', { name: 'Comments' });
	await expect(own.getByRole('checkbox', { name: 'water' })).toBeEnabled();
	await own.getByRole('checkbox', { name: 'water' }).check();
	await expect(comments.getByRole('checkbox', { name: 'water' })).toBeChecked();

	// An old comment saved with nothing changed is not written again, nor marked edited.
	const plain = own.locator(':scope > li').nth(1);
	await plain.getByRole('button', { name: 'Edit' }).click();
	await expect(panel(mo).getByLabel('Edit comment')).toContainText('not bold');
	await plain.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(plain).toContainText('<b>not bold</b> and this');
	await expect(plain.locator('.meta')).not.toContainText('edited');
	const bodies = await apiCall(mo, 'GET', `/workspaces/${ws}/comments?task_id=${task}`);
	expect(bodies.body.items.map((c: { body: string }) => c.body)).toContain(
		'Line one\nLine two\n<b>not bold</b> and *this*'
	);
});

test('the / menu at the bottom of the panel shows every item, in the window', async ({
	page,
	isMobile
}) => {
	test.skip(isMobile, 'a short desktop window');
	await page.setViewportSize({ width: 1280, height: 600 });
	await ownTask(page);
	// The box at the very bottom of the window, as under a long task.
	await box(page).evaluate((el) => el.scrollIntoView({ block: 'end' }));
	await box(page).click();
	await page.keyboard.type('/');
	const menu = list(page, 'Commands');
	const options = menu.getByRole('option');
	await expect(options).toHaveCount(8);
	// Every item shows at once, inside the window, over the caret.
	for (const option of await options.all()) await expect(option).toBeInViewport({ ratio: 1 });
	const [m, b] = [(await menu.boundingBox())!, (await box(page).boundingBox())!];
	expect(m.y + m.height).toBeLessThanOrEqual(b.y + b.height);
	// Each is reached by the arrows, and shows when it is the one chosen.
	const names = await options.allTextContents();
	for (const name of [...names.slice(1), names[0]]) {
		await page.keyboard.press('ArrowDown');
		const chosen = menu.getByRole('option', { selected: true });
		await expect(chosen).toHaveText(name);
		await expect(chosen).toBeInViewport({ ratio: 1 });
	}
	await page.keyboard.press('Escape');
	await expect(menu).toBeHidden();
});

test("a comment's checklist boxes sit beside their text's first line", async ({ page }) => {
	await ownTask(page);
	await box(page).click();
	await page.keyboard.type('Before the list');
	await page.keyboard.press('Enter');
	await page.keyboard.type('[ ] water the plants');
	await page.keyboard.press('Enter');
	await page.keyboard.type('weed');
	/** For each box: how far its middle is from its first line's, and that line's height. */
	const offsets = (root: string) =>
		page.evaluate((sel) => {
			const items = document.querySelectorAll(`${sel} ul[data-type="taskList"] > li`);
			return [...items].map((li) => {
				const input = li.querySelector('input')!.getBoundingClientRect();
				const words = document.createRange();
				words.selectNodeContents(li.querySelector(':scope > div')!);
				const line = words.getClientRects()[0];
				const p = li.querySelector('p')!;
				const lineHeight = parseFloat(getComputedStyle(p).lineHeight);
				// The line box, around the words' own box.
				const top = line.top + line.height / 2 - lineHeight / 2;
				return {
					off: Math.abs(input.top + input.height / 2 - (top + lineHeight / 2)),
					inLine:
						input.top + input.height / 2 > top && input.top + input.height / 2 < top + lineHeight,
					beside: input.right < line.left
				};
			});
		}, root);
	const check = async (root: string) => {
		const found = await offsets(root);
		expect(found).toHaveLength(2);
		for (const f of found) {
			expect(f.inLine).toBe(true);
			expect(f.off).toBeLessThan(2);
			expect(f.beside).toBe(true);
		}
	};
	await check('[aria-label="New comment"]');
	await send(page).click();
	const comments = panel(page).getByRole('list', { name: 'Comments' });
	await expect(comments.getByRole('checkbox', { name: 'weed' })).toBeVisible();
	await check('[aria-label="Comments"]');
});
