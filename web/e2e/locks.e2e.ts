import { expect, test, type Page } from '@playwright/test';
import { axe } from './axe';
import { apiCall, OWNER } from './helpers';

test.use({ storageState: OWNER });
test.skip(({ isMobile }) => isMobile, 'phone.e2e.ts measures a locked page on a phone');

/** A workspace of its own, so its wiki is this test's alone, open on a new page. */
async function seed(page: Page, title: string, words: string) {
	await page.setViewportSize({ width: 1600, height: 900 });
	await page.goto('/');
	const ws: string = (await apiCall(page, 'POST', '/workspaces', { name: `Locks ${Date.now()}` }))
		.body.id;
	await page.goto(`/wiki?ws=${ws}`);
	await page
		.getByRole('button', { name: /^New page under/ })
		.first()
		.click();
	await page.getByLabel('Page title').fill(title);
	await page.getByLabel('Page title').press('Enter');
	await body(page).click();
	await page.keyboard.type(words);
	await expect(body(page)).toContainText(words);
	const id = new URL(page.url()).searchParams.get('page')!;
	// On the server before another device opens it.
	await expect
		.poll(async () => (await apiCall(page, 'GET', `/workspaces/${ws}/pages/${id}`)).body.body)
		.toBe(words);
	return { ws, id };
}

const body = (page: Page) => page.getByLabel('Page', { exact: true });
const tree = (page: Page) => page.getByRole('tree', { name: 'Pages' }).first();
const lockButton = (page: Page) => page.getByRole('button', { name: 'Lock this page' });
const lockedLine = (page: Page) => page.getByText(/^Locked by .+, /);

test('a page locks from its toolbar and its menu, and nothing changes it until unlocked', async ({
	page
}) => {
	const { ws, id } = await seed(page, 'Opening hours', 'Monday to Friday, 8 to 4.');

	// The toolbar's button, right after Markdown, says what it does.
	await expect(lockButton(page)).toHaveAttribute('aria-pressed', 'false');
	await expect(lockButton(page)).toHaveAttribute('title', 'Lock this page');
	await lockButton(page).click();
	await expect(lockButton(page)).toHaveAttribute('aria-pressed', 'true');
	await expect(lockButton(page)).toHaveAttribute('title', 'Unlock this page');
	await expect(lockedLine(page)).toBeVisible();

	// The page reads as it is, and nothing on it can be changed.
	await expect(body(page)).toHaveAttribute('aria-readonly', 'true');
	await expect(body(page)).toContainText('Monday to Friday');
	await expect(page.getByLabel('Page title')).toHaveJSProperty('readOnly', true);
	await page.getByRole('button', { name: 'Markdown' }).click();
	await expect(page.getByLabel('Page as Markdown')).toHaveJSProperty('readOnly', true);
	await page.getByRole('button', { name: 'Markdown' }).click();
	await page.getByRole('button', { name: /^Comments on this page/ }).click();
	await expect(
		page.getByText('This page is locked, so it takes no comments until it is unlocked.')
	).toBeVisible();
	await expect(page.getByRole('button', { name: 'Comment on the page' })).toHaveCount(0);
	await page.getByRole('button', { name: 'More for this page' }).click();
	await expect(page.getByRole('button', { name: 'Delete' })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Font and size' })).toHaveCount(0);
	await expect(page.getByText('This page is locked. Unlock it to delete it.')).toBeVisible();
	await page.keyboard.press('Escape');
	await axe(page);

	// The tree marks it, and moving it with the keys says why it stays.
	const locked = tree(page).getByRole('treeitem', { name: 'Opening hours, locked' });
	await locked.focus();
	await page.keyboard.press('Alt+ArrowRight');
	await expect(page.getByText('This page is locked. Unlock it to move it.')).toBeVisible();

	// The server refuses it too, in the same words.
	const rename = await apiCall(page, 'PATCH', `/workspaces/${ws}/pages/${id}`, { title: 'Hours' });
	expect(rename.status).toBe(409);
	expect(rename.body.message).toBe('This page is locked. Unlock it to change it.');
	expect((await apiCall(page, 'DELETE', `/workspaces/${ws}/pages/${id}`)).status).toBe(409);

	// Its right-click menu: Rename and Delete say why, and Unlock page unlocks it.
	await locked.click({ button: 'right' });
	const menu = page.getByRole('menu', { name: 'Opening hours, page actions' });
	await expect(menu.getByRole('menuitem', { name: 'Rename' })).toHaveAttribute(
		'aria-disabled',
		'true'
	);
	await expect(menu.getByRole('menuitem', { name: 'Rename' })).toHaveAccessibleDescription(
		'This page is locked. Unlock it to rename it.'
	);
	await expect(menu.getByRole('menuitem', { name: 'Delete' })).toHaveAttribute(
		'aria-disabled',
		'true'
	);
	await menu.getByRole('menuitem', { name: 'Unlock page' }).click();
	await expect(lockButton(page)).toHaveAttribute('aria-pressed', 'false');
	await expect(lockedLine(page)).toHaveCount(0);
	await expect(body(page)).toHaveAttribute('contenteditable', 'true');
	await expect(page.getByRole('button', { name: 'Comment on the page' })).toBeVisible();

	// And Lock page there locks it again.
	const open = tree(page).getByRole('treeitem', { name: 'Opening hours', exact: true });
	await open.click({ button: 'right' });
	await page
		.getByRole('menu', { name: 'Opening hours, page actions' })
		.getByRole('menuitem', { name: 'Lock page' })
		.click();
	await expect(lockButton(page)).toHaveAttribute('aria-pressed', 'true');

	// The history says who locked and unlocked it.
	await page.getByRole('button', { name: 'More for this page' }).click();
	await page.getByRole('button', { name: 'History' }).click();
	const history = page.getByRole('dialog', { name: 'History of Opening hours' });
	await expect(history.getByText(/^Locked by /)).toHaveCount(2);
	await expect(history.getByText(/^Unlocked by /)).toHaveCount(1);
	await history.getByRole('button', { name: 'Close' }).click();

	// A subpage may still be added under it.
	await page
		.getByRole('button', { name: /^New page under/ })
		.first()
		.click();
	await page.getByLabel('Page title').fill('Holidays');
	await page.getByLabel('Page title').press('Enter');
	await expect(tree(page).getByRole('treeitem', { name: 'Holidays', exact: true })).toBeVisible();

	// Locked in turn, it keeps its parent where it is, unlocked or not.
	await lockButton(page).click();
	await expect(lockedLine(page)).toBeVisible();
	await locked.click();
	await lockButton(page).click();
	await expect(lockButton(page)).toHaveAttribute('aria-pressed', 'false');
	await page.getByRole('button', { name: 'More for this page' }).click();
	await expect(
		page.getByText('The page "Holidays" under this one is locked. Unlock it to delete this page.')
	).toBeVisible();
	await page.keyboard.press('Escape');
});

test('another device sees a lock at once, and typing that crossed it can be copied', async ({
	page,
	browser
}) => {
	const { ws, id } = await seed(page, 'Roast log', 'Batch one.');
	const other = await browser.newContext({ storageState: OWNER });
	await other.grantPermissions(['clipboard-read', 'clipboard-write']);
	const laptop = await other.newPage();
	await laptop.setViewportSize({ width: 1600, height: 900 });
	await laptop.goto(`/wiki?ws=${ws}&page=${id}`);
	await expect(body(laptop)).toContainText('Batch one.');

	// Live: the lock reaches the other device without a reload, and so does unlocking.
	await lockButton(page).click();
	await expect(lockedLine(laptop)).toBeVisible();
	await expect(body(laptop)).toHaveAttribute('aria-readonly', 'true');
	await lockButton(page).click();
	await expect(lockedLine(laptop)).toHaveCount(0);
	await expect(body(laptop)).toHaveAttribute('contenteditable', 'true');

	// The laptop types offline while the page is locked elsewhere.
	await other.setOffline(true);
	await laptop.evaluate(() => window.dispatchEvent(new Event('offline')));
	await body(laptop).click();
	await laptop.keyboard.press('Control+End');
	await laptop.keyboard.type(' Batch two, offline.');
	await expect(body(laptop)).toContainText('Batch two, offline.');
	await lockButton(page).click();
	await expect(lockedLine(page)).toBeVisible();

	// Back online, its typing is refused and taken back, and can be copied.
	await other.setOffline(false);
	await laptop.evaluate(() => window.dispatchEvent(new Event('online')));
	await expect(
		laptop.getByText(/^Your changes could not be saved\. This page is locked\./)
	).toBeVisible({ timeout: 15_000 });
	await laptop.getByRole('button', { name: 'Copy my changes' }).click();
	await expect
		.poll(() => laptop.evaluate(() => navigator.clipboard.readText()))
		.toContain('Batch one. Batch two, offline.');
	await expect(lockedLine(laptop)).toBeVisible();
	await expect(body(laptop)).not.toContainText('Batch two');
	await expect(body(page)).not.toContainText('Batch two');
	await other.close();
});
