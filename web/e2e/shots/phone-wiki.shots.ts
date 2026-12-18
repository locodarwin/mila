// Phone review of the wiki: each of its screens as a phone shows it, plus the
// accessibility tree, written to PHONE_OUT/<project>/. Not part of `make shots`.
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

test('phone wiki screens', async ({ page }, info) => {
	test.setTimeout(900_000);
	const dir = join(OUT, info.project.name);
	mkdirSync(dir, { recursive: true });
	const s = seed();
	await prefer(page, {
		theme: 'standard',
		customTheme: null,
		scheme: process.env.PHONE_SCHEME ?? 'light'
	});
	const proj = s.projects['Roastery'];
	const box = s.projects['Holiday box 2025'];
	const pg = (t: string) => `/wiki?page=${s.pages[t]}`;
	const tap =
		(name: string | RegExp, role: 'button' | 'link' | 'tab' | 'menuitem' = 'button') =>
		async (page: Page) => {
			await page
				.getByRole(role, { name, exact: typeof name === 'string' })
				.first()
				.click({ timeout: 10_000 });
			await page.waitForTimeout(900);
		};
	const then =
		(...fs: ((page: Page) => Promise<void>)[]) =>
		async (page: Page) => {
			for (const f of fs) await f(page);
		};
	const edit = async (page: Page) => {
		await page.getByRole('textbox', { name: 'Page', exact: true }).click();
		await page.keyboard.press('End');
		await page.waitForTimeout(900);
	};
	const scrollPage = async (page: Page) => {
		await page.evaluate(() => {
			const leaf = document.querySelector('.leaf');
			if (leaf) leaf.scrollTop = leaf.scrollHeight * 0.45;
		});
		await page.waitForTimeout(500);
	};
	const scrollTable = async (page: Page) => {
		await page.evaluate(() => {
			const t = document.querySelector('.tableWrapper');
			t?.scrollIntoView({ block: 'center' });
			if (t) t.scrollLeft = t.scrollWidth;
		});
		await page.waitForTimeout(500);
	};
	const steps: Step[] = [
		['20-wiki-main', go('/wiki')],
		['21-wiki-pages-drawer', then(go(pg('Roast profiles')), tap('Show pages'))],
		[
			'21b-wiki-pages-find',
			then(go('/wiki'), tap('Show pages'), async (p) => {
				await p.getByLabel('Find a page by its title').fill('ro');
				await p.waitForTimeout(500);
			})
		],
		['22-wiki-people', go(pg('People'))],
		['23-wiki-roast-profiles', go(pg('Roast profiles'))],
		['23b-wiki-roast-profiles-scrolled', then(go(pg('Roast profiles')), scrollPage)],
		['23c-wiki-table-sideways', then(go(pg('Roast profiles')), scrollTable)],
		['24-wiki-price-list', go(pg('Price list'))],
		['25-wiki-your-first-week', go(pg('Your first week'))],
		['26-wiki-box-numbers', go(`/projects/${box}?tab=wiki&page=${s.pages['Box 2025 numbers']}`)],
		['27-wiki-editing', then(go(pg('Procedures')), edit)],
		['27b-wiki-editing-insert', then(go(pg('Procedures')), edit, tap('Insert'))],
		['27c-wiki-editing-style', then(go(pg('Procedures')), edit, tap(/^Text style/))],
		[
			'27d-wiki-slash-menu',
			then(go(pg('Procedures')), edit, async (p) => {
				await p.keyboard.press('Enter');
				await p.keyboard.type('/');
				await p.waitForTimeout(700);
			})
		],
		[
			'27e-wiki-link-menu',
			then(go(pg('Procedures')), edit, async (p) => {
				await p.keyboard.press('Enter');
				await p.keyboard.type('[[ro');
				await p.waitForTimeout(700);
			})
		],
		['27f-wiki-editing-done', then(go(pg('Procedures')), edit, tap('Done'))],
		['28-wiki-more-menu', then(go(pg('People')), tap('More for this page'))],
		['29-wiki-comments', then(go(pg('Price list')), tap(/^Comments on this page/))],
		[
			'29a-wiki-comment-write',
			then(go(pg('Price list')), tap(/^Comments on this page/), tap('Comment on the page'))
		],
		[
			'29b-wiki-markdown',
			then(go(pg('People')), tap('More for this page'), tap('Edit as Markdown', 'menuitem'))
		],
		['29c-project-wiki', go(`/projects/${proj}?tab=wiki`)],
		[
			'29d-wiki-history',
			then(go(pg('Your first week')), tap('More for this page'), tap('History', 'menuitem'))
		],
		[
			'29e-wiki-font-size',
			then(go(pg('People')), tap('More for this page'), tap('Font and size', 'menuitem'))
		],
		['29f-wiki-locked', then(go(pg('Food safety')), async (p) => p.waitForTimeout(300))],
		[
			'29j-wiki-save-template',
			then(go(pg('People')), tap('More for this page'), tap('Save as a template', 'menuitem'))
		],
		[
			'29k-wiki-attach-files',
			then(go(pg('People')), tap('More for this page'), tap('Attach from Files…', 'menuitem'))
		],
		['29g-project-wiki-editing', then(go(`/projects/${proj}?tab=wiki`), edit)],
		['29h-task-notes', go(`/projects/${proj}?tab=tasks&task=${s.tasks['Food safety audit']}`)],
		[
			'29i-task-notes-editing',
			then(go(`/projects/${proj}?tab=tasks&task=${s.tasks['Food safety audit']}`), async (p) => {
				await p.getByRole('textbox', { name: 'Notes', exact: true }).click();
				await p.keyboard.press('End');
				await p.waitForTimeout(900);
			})
		]
	];
	for (const [name, run] of steps) {
		try {
			await run(page);
			await snap(page, dir, name);
		} catch (e) {
			writeFileSync(join(dir, `${name}.error.txt`), String(e));
		}
	}
});
