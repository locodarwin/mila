import { expect, test, type BrowserContext, type Page } from '@playwright/test';
import { axe } from './axe';
import { apiCall, newPerson, SIGNED_OUT } from './helpers';

test.skip(({ isMobile }) => isMobile, 'the viewer works the same on a phone');

// A 1 by 1 PNG.
const PNG = Buffer.from(
	'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
	'base64'
);

/** Someone new with a task holding a picture and a text file, its panel open. */
async function taskWithFiles(context: () => Promise<BrowserContext>, name: string) {
	const person = await newPerson(context, name);
	const ws = person.workspace.id;
	const me = (await apiCall(person.page, 'GET', '/me')).body;
	const made = await apiCall(person.page, 'POST', `/workspaces/${ws}/tasks`, {
		id: crypto.randomUUID(),
		title: 'With pictures',
		sort_key: 'a0',
		created_by: me.id
	});
	expect(made.status).toBeLessThan(300);
	await person.page.goto(`/?task=${made.body.id}&ws=${ws}`);
	const add = person.page.locator('input[type="file"]').first();
	await add.setInputFiles({ name: 'photo.png', mimeType: 'image/png', buffer: PNG });
	await expect(person.page.getByRole('link', { name: 'photo.png' })).toBeVisible();
	await add.setInputFiles({ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('hi') });
	await expect(person.page.getByRole('link', { name: 'notes.txt' })).toBeVisible();
	return person;
}

async function seesPicture(page: Page) {
	const peek = page.getByRole('dialog', { name: 'photo.png' });
	await expect(peek).toBeVisible();
	await expect
		.poll(() =>
			peek.getByRole('img', { name: 'photo.png' }).evaluate((i: HTMLImageElement) => i.naturalWidth)
		)
		.toBe(1);
	return peek;
}

test('a picture attached to a task opens over the page, and Escape goes back to the task', async ({
	browser
}) => {
	const { page, context } = await taskWithFiles(() => browser.newContext(SIGNED_OUT), 'Pia');
	const at = page.url();
	const tabs = context.pages().length;
	const link = page.getByRole('link', { name: 'photo.png' });
	await link.click();
	const peek = await seesPicture(page);
	expect(page.url()).toBe(at);
	await axe(page);
	expect(context.pages()).toHaveLength(tabs);
	await page.keyboard.press('Escape');
	await expect(peek).toBeHidden();
	await expect(link).toBeFocused();

	// Close, and the file's menu Open, do the same.
	await link.click();
	await seesPicture(page);
	await peek.getByRole('button', { name: 'Close' }).click();
	await expect(peek).toBeHidden();
	await link.click({ button: 'right' });
	await page.getByRole('menuitem', { name: 'Open' }).click();
	await seesPicture(page);
	const saved = page.waitForEvent('download');
	await peek.getByRole('button', { name: 'Download' }).click();
	expect((await saved).suggestedFilename()).toBe('photo.png');
	await page.keyboard.press('Escape');
	await expect(peek).toBeHidden();
	await context.close();
});

test("in the app's window, a stored file never takes the window: a picture shows over the page, anything else downloads", async ({
	browser
}) => {
	const { page, context } = await taskWithFiles(async () => {
		const context = await browser.newContext(SIGNED_OUT);
		await context.addInitScript(() => {
			(window as unknown as Record<string, unknown>).__TAURI_INTERNALS__ = {
				invoke: async () => undefined
			};
		});
		return context;
	}, 'Rhea');
	const at = page.url();
	const picture = (await page.getByRole('link', { name: 'photo.png' }).getAttribute('href'))!;
	const text = (await page.getByRole('link', { name: 'notes.txt' }).getAttribute('href'))!;

	// A link for a new tab to the picture, as a link in notes or a comment would be.
	await page.evaluate((href) => {
		const link = document.createElement('a');
		link.href = href;
		link.target = '_blank';
		link.id = 'elsewhere';
		link.textContent = 'photo.png';
		document.body.append(link);
	}, picture);
	await page.locator('#elsewhere').dispatchEvent('click');
	await seesPicture(page);
	expect(page.url()).toBe(at);
	await page.keyboard.press('Escape');

	// Anything else downloads, and the window stays on Mila.
	const saved = page.waitForEvent('download');
	await page.evaluate((href) => void window.open(href, '_blank'), text);
	expect((await saved).suggestedFilename()).toBe('notes.txt');
	await expect(page.getByRole('dialog')).toBeHidden();
	expect(page.url()).toBe(at);
	await context.close();
});
