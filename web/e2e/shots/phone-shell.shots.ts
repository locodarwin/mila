// Phone review for the app's frame: task lists, the project page, search and
// the other pages, written to PHONE_OUT/<project>/shell/. Not part of `make shots`.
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

test('shell phone screens', async ({ page }, info) => {
	test.setTimeout(900_000);
	const dir = join(OUT, info.project.name, 'shell');
	mkdirSync(dir, { recursive: true });
	const s = seed();
	await prefer(page, {
		theme: 'standard',
		customTheme: null,
		scheme: process.env.PHONE_SCHEME ?? 'light'
	});
	const proj = s.projects['Roastery'];
	const tap =
		(name: string | RegExp, role: 'button' | 'link' | 'tab' = 'button') =>
		async (page: Page) => {
			await page
				.getByRole(role, { name, exact: typeof name === 'string' })
				.first()
				.click({ timeout: 10_000 });
			await page.waitForTimeout(900);
		};
	const choose = (label: string) => async (page: Page) => {
		await page.locator('[role^="menuitem"]', { hasText: label }).first().click({ timeout: 10_000 });
		await page.waitForTimeout(1200);
	};
	const then =
		(...fs: ((page: Page) => Promise<void>)[]) =>
		async (page: Page) => {
			for (const f of fs) await f(page);
		};
	const hold = (text: string) => async (page: Page) => {
		const el = page.getByRole('button', { name: text, exact: true }).first();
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
	const project = `/projects/${proj}?tab=tasks`;
	const steps: Step[] = [
		['01-inbox', go('/')],
		['01b-inbox-more', then(go('/'), tap('More for Inbox'))],
		['01c-inbox-show-as', then(go('/'), tap(/^Show as: /))],
		['01d-inbox-filter', then(go('/'), tap('Filter'))],
		['01e-inbox-hold', then(go('/'), hold('Read the lease renewal'))],
		['02-today', go('/today')],
		['03-upcoming', go('/upcoming')],
		['03b-upcoming-board', then(go('/upcoming'), tap(/^Show as: /), choose('Board'))],
		['04-projects', go('/projects')],
		['05-project-list', go(project)],
		['05b-project-list-scrolled', then(go(project), scrollDoc)],
		['05c-project-more', then(go(project), tap('More for Roastery'))],
		['05d-project-show-as', then(go(project), tap(/^Show as: /))],
		['05e-project-statuses', then(go(project), tap('More for Roastery'), choose('Edit statuses'))],
		['06-project-board', then(go(project), tap(/^Show as: /), choose('Board'))],
		['07-project-table', then(go(project), tap(/^Show as: /), choose('Table'))],
		['08-project-timeline', then(go(project), tap(/^Show as: /), choose('Timeline'))],
		['09-project-calendar', then(go(project), tap(/^Show as: /), choose('Calendar'))],
		['09b-project-list-again', then(go(project), tap(/^Show as: /), choose('List'))],
		['10-project-time', go(`/projects/${proj}?tab=time`)],
		['10b-saved-view', go(`/views/${s.views['Roastery by area']}`)],
		['11-task-sheet', go(`/projects/${proj}?tab=tasks&task=${s.tasks['Service the afterburner']}`)],
		['12-search', then(go('/'), tap('Search'))],
		[
			'12b-search-typed',
			then(go('/'), tap('Search'), async (p) => {
				await p.keyboard.type('roast');
				await p.waitForTimeout(900);
			})
		],
		['13-notifications', then(go('/'), tap(/^Notifications/))],
		['14-workspace-switch', then(go('/'), tap(/^Switch workspace/))],
		['40-settings', go('/settings')],
		['41-settings-profile', go('/settings/profile')],
		['42-time', go('/time')],
		['43-reports', go('/reports')],
		['44-trash', go('/trash')],
		['45-help', go('/help')],
		['46-help-topic', go('/help/touch-gestures')]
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
