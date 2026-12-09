// Highlights in fixed colors, the same in every theme and scheme, with the
// same dark words on each, red, orange and purple among them; and the bar's
// Font list, one font to a line, gone through with the arrow keys.
import { expect, test, type Page } from '@playwright/test';
import { axe } from './axe';
import { apiCall, OWNER } from './helpers';

test.use({ storageState: OWNER });
test.skip(({ isMobile }) => isMobile, 'the formatting bar is tried at the desktop width');

async function seed(page: Page) {
	await page.goto('/');
	const ws: string = (await apiCall(page, 'POST', '/workspaces', { name: `Marks ${Date.now()}` }))
		.body.id;
	return { ws };
}

const body = (page: Page) => page.getByLabel('Page', { exact: true });
const bar = (page: Page) => page.getByRole('toolbar', { name: 'Formatting' });

/** The wiki's main page, once the visit that makes it has reached the server. */
async function mainPage(page: Page, ws: string) {
	let id = '';
	await expect
		.poll(async () => {
			id = (await apiCall(page, 'GET', `/workspaces/${ws}/pages`)).body.items[0]?.id ?? '';
			return id;
		})
		.not.toBe('');
	return id;
}

const pageBody = async (page: Page, ws: string) =>
	(await apiCall(page, 'GET', `/workspaces/${ws}/pages`)).body.items[0]?.body as string;

/** Selects the line the caret is on, trying again if the editor missed it (wikiformatting). */
async function selectLine(page: Page) {
	await expect(async () => {
		await page.keyboard.press('End');
		await page.keyboard.press('Shift+Home');
		await expect(bar(page)).toBeVisible({ timeout: 1000 });
	}).toPass();
}

test('highlights are the same colors in every theme, with dark words on them', async ({ page }) => {
	const { ws } = await seed(page);
	await page.goto(`/wiki?ws=${ws}`);
	await expect(body(page)).toBeVisible();
	const main = await mainPage(page, ws);
	const colors = ['yellow', 'green', 'blue', 'pink', 'red', 'orange', 'purple', 'gray'];
	await apiCall(page, 'PATCH', `/workspaces/${ws}/pages/${main}`, {
		body: colors
			.map((c) => `<mark data-color="${c}">${c} [a link](https://example.com) and \`code\`</mark>`)
			.join('\n\n')
	});
	await expect(body(page).locator('p')).toHaveCount(colors.length);
	await expect(body(page).locator('mark[data-color="gray"]').first()).toBeVisible();

	/**
	 * Each line's highlight, as drawn: its background, and the color of its
	 * words, its link and its code (a link or code may sit inside the mark or
	 * around it, so each is read where its words are).
	 */
	const drawn = () =>
		body(page)
			.locator('p')
			.evaluateAll((lines) =>
				lines.map((p) => {
					const colorOf = (words: string) => {
						const walker = document.createTreeWalker(p, NodeFilter.SHOW_TEXT);
						for (let n = walker.nextNode(); n; n = walker.nextNode())
							if (n.textContent?.includes(words)) return getComputedStyle(n.parentElement!).color;
						return null;
					};
					const mark = p.querySelector('mark')!;
					return {
						color: mark.getAttribute('data-color'),
						bg: getComputedStyle(mark).backgroundColor,
						text: colorOf(' and '),
						link: colorOf('a link'),
						code: colorOf('code')
					};
				})
			);
	const setTheme = (theme: string, scheme: string) =>
		page.evaluate(
			([theme, scheme]) => {
				document.documentElement.dataset.theme = theme;
				document.documentElement.dataset.scheme = scheme;
			},
			[theme, scheme]
		);

	const was = await page.evaluate(() => [
		document.documentElement.dataset.theme ?? '',
		document.documentElement.dataset.scheme ?? ''
	]);
	await setTheme('standard', 'light');
	const light = await drawn();
	await setTheme('calm', 'dark');
	const dark = await drawn();
	await setTheme('playful', 'dark');
	const playful = await drawn();
	expect(dark).toEqual(light);
	expect(playful).toEqual(light);
	// Every one its own color, the words dark on it, links and code too.
	expect(new Set(light.map((m) => m.bg)).size).toBe(colors.length);
	for (const m of light) {
		expect(m.link, m.color!).toBe(m.text);
		expect(m.code, m.color!).toBe(m.text);
		const [r, g, b] = m.text!.match(/\d+/g)!.map(Number);
		expect(r + g + b, m.color!).toBeLessThan(120);
	}
	// In the theme it started in, the highlights pass axe's contrast check.
	await setTheme(was[0], was[1]);
	await axe(page);
});

test('the bar highlights in red, orange and purple, kept in the Markdown', async ({ page }) => {
	const { ws } = await seed(page);
	await page.goto(`/wiki?ws=${ws}`);
	await body(page).click();
	await page.keyboard.type('Water the beds');
	await selectLine(page);
	await bar(page).getByRole('button', { name: 'Highlight' }).click();
	const swatches = bar(page).getByRole('group', { name: 'Highlight color' }).getByRole('button');
	await expect(swatches).toHaveText(['', '', '', '', '', '', '', '', 'No highlight']);
	expect(await swatches.evaluateAll((b) => b.map((x) => x.getAttribute('aria-label')))).toEqual([
		'Yellow',
		'Green',
		'Blue',
		'Pink',
		'Red',
		'Orange',
		'Purple',
		'Gray',
		'No highlight'
	]);
	for (const [color, name] of [
		['red', 'Red'],
		['orange', 'Orange'],
		['purple', 'Purple']
	]) {
		if (!(await bar(page).isVisible())) await selectLine(page);
		if (!(await swatches.first().isVisible()))
			await bar(page).getByRole('button', { name: 'Highlight' }).click();
		await bar(page).getByRole('button', { name, exact: true }).click();
		await expect(body(page).locator(`mark[data-color="${color}"]`)).toHaveText('Water the beds');
		await expect
			.poll(() => pageBody(page, ws))
			.toBe(`<mark data-color="${color}">Water the beds</mark>`);
	}
});

test('Font is a list, one font to a line, gone through with the arrow keys', async ({ page }) => {
	const { ws } = await seed(page);
	await page.goto(`/wiki?ws=${ws}`);
	await body(page).click();
	await page.keyboard.type('Sow the peas');
	await selectLine(page);
	await bar(page).getByRole('button', { name: 'Font' }).click();
	const list = bar(page).getByRole('group', { name: 'Font' });
	const fonts = list.getByRole('button');
	await expect(fonts).toHaveCount(8);
	// One to a line: each under the one before, all starting at the same left edge.
	const boxes = await fonts.evaluateAll((all) =>
		all.map((b) => {
			const r = b.getBoundingClientRect();
			return { left: r.left, top: r.top, bottom: r.bottom };
		})
	);
	for (let i = 1; i < boxes.length; i++) {
		expect(Math.abs(boxes[i].left - boxes[0].left)).toBeLessThan(1);
		expect(boxes[i].top).toBeGreaterThanOrEqual(boxes[i - 1].bottom - 1);
	}
	// Each in its own font; the one in use (the theme's, to start) is marked and has focus.
	await expect(list.getByRole('button', { name: 'Source Serif' })).toHaveCSS(
		'font-family',
		/Source Serif/
	);
	const theme = list.getByRole('button', { name: "Theme's" });
	await expect(theme).toHaveAttribute('aria-pressed', 'true');
	await expect(theme).toBeFocused();
	await axe(page);

	// Down and Up go through it, round from the ends; Enter picks.
	await page.keyboard.press('ArrowDown');
	await expect(list.getByRole('button', { name: 'Inter' })).toBeFocused();
	await page.keyboard.press('ArrowUp');
	await page.keyboard.press('ArrowUp');
	await expect(list.getByRole('button', { name: "This device's mono" })).toBeFocused();
	await page.keyboard.press('ArrowDown');
	await page.keyboard.press('ArrowDown');
	await page.keyboard.press('ArrowDown');
	await expect(list.getByRole('button', { name: 'Nunito' })).toBeFocused();
	await page.keyboard.press('Enter');
	await expect(body(page).locator('span[data-font="nunito"]')).toHaveText('Sow the peas');

	// Opened again, Nunito is marked; Escape goes back to Font, and again puts the bar away.
	await selectLine(page);
	const font = bar(page).getByRole('button', { name: 'Font' });
	await font.click();
	await expect(list.getByRole('button', { name: 'Nunito' })).toHaveAttribute(
		'aria-pressed',
		'true'
	);
	await expect(list.getByRole('button', { name: 'Nunito' })).toBeFocused();
	await page.keyboard.press('Escape');
	await expect(font).toBeFocused();
	await page.keyboard.press('Escape');
	await expect(bar(page)).toBeHidden();
});
