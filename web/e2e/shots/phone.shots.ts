// Phone review: each main screen as a phone shows it, plus its accessibility
// tree, written to PHONE_OUT/<project>/. Not part of `make shots`.
import { test, type Page } from '@playwright/test';
import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { prefer, seed, STATE } from './shots';

const OUT = process.env.PHONE_OUT ?? '/tmp/phone-shots';
test.use({ storageState: STATE });

type Step = [name: string, run: (page: Page) => Promise<void>];

async function snap(page: Page, dir: string, name: string) {
	await page.waitForTimeout(600);
	await page.screenshot({ path: join(dir, `${name}.png`) });
	const tall = await page.evaluate(
		() => document.scrollingElement!.scrollHeight > innerHeight + 40
	);
	if (tall) await page.screenshot({ path: join(dir, `${name}-full.png`), fullPage: true });
	try {
		writeFileSync(join(dir, `${name}.aria.txt`), await page.locator('body').ariaSnapshot());
	} catch {
		/* none */
	}
}

const go = (url: string) => async (page: Page) => {
	await page.goto(url, { timeout: 30_000 });
	await page
		.getByRole('heading', { level: 1 })
		.first()
		.waitFor({ state: 'attached', timeout: 20_000 })
		.catch(() => {});
	await page.waitForTimeout(1500);
};

test('phone screens', async ({ page }, info) => {
	test.setTimeout(900_000);
	const dir = join(OUT, info.project.name);
	mkdirSync(dir, { recursive: true });
	const s = seed();
	await prefer(page, {
		theme: 'standard',
		customTheme: null,
		scheme: process.env.PHONE_SCHEME ?? 'light'
	});
	const pages = Object.entries(s.pages);
	const proj = s.projects['Roastery'];
	const pg = (t: string) => `/wiki?page=${s.pages[t]}`;
	const tap =
		(name: string, role: 'button' | 'link' | 'tab' = 'button') =>
		async (page: Page) => {
			await page.getByRole(role, { name, exact: true }).first().click({ timeout: 10_000 });
			await page.waitForTimeout(900);
		};
	const then =
		(...fs: ((page: Page) => Promise<void>)[]) =>
		async (page: Page) => {
			for (const f of fs) await f(page);
		};
	const hold =
		(text: string, role: 'button' | 'link' = 'button') =>
		async (page: Page) => {
			const el = page.getByRole(role, { name: new RegExp('^' + text) }).first();
			const b = (await el.boundingBox())!;
			await el.evaluate((e, b) => {
				const o = {
					pointerId: 3,
					pointerType: 'touch',
					isPrimary: true,
					bubbles: true,
					clientX: b.x + 30,
					clientY: b.y + b.height / 2
				};
				e.dispatchEvent(new PointerEvent('pointerdown', o));
				setTimeout(() => e.dispatchEvent(new PointerEvent('pointerup', o)), 900);
			}, b);
			await page.waitForTimeout(1500);
		};
	const scrollDoc = async (page: Page) => {
		await page.evaluate(() => {
			const els = [...document.querySelectorAll('*')].filter(
				(e) =>
					e.scrollHeight > e.clientHeight + 50 && /auto|scroll/.test(getComputedStyle(e).overflowY)
			);
			for (const e of els) e.scrollTop = e.scrollHeight * 0.45;
		});
		await page.waitForTimeout(500);
	};
	const steps: Step[] = [
		['01-inbox', go('/')],
		['02-today', go('/today')],
		['03-upcoming', go('/upcoming')],
		['04-projects', go('/projects')],
		['04b-browse', go('/browse')],
		['04c-browse-scrolled', then(go('/browse'), scrollDoc)],
		['04d-browse-new-project', then(go('/browse'), tap('New project'))],
		['04e-browse-view-menu', then(go('/browse'), hold('Roastery by area', 'link'))],
		['05-project-list', go(`/projects/${proj}?tab=tasks`)],
		['05b-project-list-scrolled', then(go(`/projects/${proj}?tab=tasks`), scrollDoc)],
		['11-task-sheet', go(`/projects/${proj}?tab=tasks&task=${s.tasks['Service the afterburner']}`)],
		['12-search', then(go('/'), tap('Search'))],
		['13-notifications', then(go('/'), tap('Notifications, 18 unread'))],
		['14-workspace-switch', then(go('/'), tap('Switch workspace: Bright Anvil Coffee Roasters'))],
		['20-wiki-main', go('/wiki')],
		['21-wiki-pages-drawer', then(go('/wiki'), tap('Show pages'))],
		['22-wiki-people', go(pg('People'))],
		['23-wiki-roast-profiles', go(pg('Roast profiles'))],
		['23b-wiki-roast-profiles-scrolled', then(go(pg('Roast profiles')), scrollDoc)],
		['24-wiki-price-list', go(pg('Price list'))],
		['25-wiki-your-first-week', go(pg('Your first week'))],
		['26-wiki-box-numbers', go(pg('Box 2025 numbers'))],
		[
			'27-wiki-editing',
			then(go(pg('Procedures')), async (page) => {
				await page.getByRole('textbox', { name: 'Page', exact: true }).click();
				await page.keyboard.press('End');
				await page.waitForTimeout(900);
			})
		],
		['28-wiki-more-menu', then(go(pg('People')), tap('More for this page'))],
		['29-wiki-comments', then(go(pg('Price list')), tap('Comments on this page'))],
		['29b-wiki-markdown', then(go(pg('People')), tap('Markdown'))],
		['29c-project-wiki', go(`/projects/${proj}?tab=wiki`)],
		['30-files', go('/files')],
		['31-files-folder', then(go('/files'), tap('Brand 2 items'))],
		['32-files-projects', then(go('/files'), tap('Projects 6 folders'))],
		[
			'33-files-pdf',
			then(
				go('/files'),
				async (p) => p.getByRole('button', { name: /^Supplier agreement\.pdf/ }).click(),
				async (p) => p.waitForTimeout(2500)
			)
		],
		[
			'34-files-docx',
			then(
				go('/files'),
				async (p) => p.getByRole('button', { name: /^Wholesale terms\.docx/ }).click(),
				async (p) => p.waitForTimeout(2500)
			)
		],
		[
			'35-files-csv',
			then(
				go('/files'),
				async (p) => p.getByRole('button', { name: /^Wholesale price list\.csv/ }).click(),
				async (p) => p.waitForTimeout(2500)
			)
		],
		[
			'36-files-image',
			then(
				go(`/projects/${proj}?tab=files`),
				async (p) => p.getByRole('button', { name: /^Floor plan\.png/ }).click(),
				async (p) => p.waitForTimeout(2500)
			)
		],
		['37-files-upload-menu', then(go('/files'), tap('Upload'))],
		['38-files-hold-menu', then(go('/files'), hold('Supplier agreement'))],
		[
			'39-files-selected',
			then(go('/files'), async (p) =>
				p.getByRole('checkbox', { name: 'Select Supplier agreement.pdf' }).check()
			)
		],
		['39b-project-files', go(`/projects/${proj}?tab=files`)],
		['40-settings', go('/settings')],
		['41-settings-profile', go('/settings/profile')],
		['42-time', go('/time')],
		['43-reports', go('/reports')],
		['44-trash', go('/trash')],
		['45-help', go('/help')]
	];
	writeFileSync(join(dir, 'seed-pages.txt'), pages.map(([t, id]) => `${t}\t${id}`).join('\n'));
	// PHONE_STEPS takes only the steps whose names match it.
	const only = process.env.PHONE_STEPS ? new RegExp(process.env.PHONE_STEPS) : null;
	for (const [name, run] of steps) {
		if (only && !only.test(name)) continue;
		try {
			await run(page);
			await snap(page, dir, name);
		} catch (e) {
			writeFileSync(join(dir, `${name}.error.txt`), String(e));
		}
	}
});
