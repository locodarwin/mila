// What the documentation's pictures share: the server they're taken on, the
// workspace docs.setup.ts seeds there, and taking a picture in light and dark,
// or in one of the themes Mila ships from Omarchy.
// `make shots` runs them all, in the pinned Playwright image.
import { expect, test, type Locator, type Page } from '@playwright/test';
import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

export const SHOTS_SERVER = 'http://localhost:4177';
export const DATA = join(import.meta.dirname, '../../../tmp/shots');
export const SEED = join(DATA, 'seed.json');
export const STATE = join(DATA, 'state.json');
/** A guest's browser: Lena Hart's, who has two projects shared with her. */
export const GUEST_STATE = join(DATA, 'guest.json');
/** The project the views show, and the task whose panel is shown. */
export const PROJECT = 'Roastery';
export const TASK = 'Service the afterburner';
/**
 * The theme the pictures show, help's and the guide's, a theme from Omarchy by
 * its slug (presets/omarchy.json). Catppuccin comes in light and dark, so each
 * picture is taken in both; a theme of one scheme is taken once and written
 * under both names, and with none they are taken in Standard, light and dark.
 */
export const THEME: string | undefined = 'catppuccin';

/** The sample workspace's JSON export, written by scripts/sample-data.py when the server starts. */
export const SAMPLE = join(DATA, 'sample/mila-sample-small-business.zip');

/** What the setup made, for the pictures to find their way. */
export interface Seed {
	ws: string;
	/** When the setup finished: no picture's clock is earlier, so each tells the day the setup made. */
	now: string;
	/** Projects, tasks and pages by name. */
	projects: Record<string, string>;
	tasks: Record<string, string>;
	pages: Record<string, string>;
	views: Record<string, string>;
}

export const seed = () => JSON.parse(readFileSync(SEED, 'utf8')) as Seed;

/** Calls the API from inside the page, so cookies and Origin are real. */
export async function api(page: Page, method: string, path: string, body?: unknown) {
	const out = await page.evaluate(
		async ([method, path, body]) => {
			const res = await fetch('/api/v1' + path, {
				method,
				headers: { 'Content-Type': 'application/json' },
				body: body === undefined ? undefined : JSON.stringify(body)
			});
			const text = await res.text();
			return { status: res.status, body: text ? JSON.parse(text) : null };
		},
		[method, path, body] as const
	);
	expect(out.status, `${method} ${path}: ${JSON.stringify(out.body)}`).toBeLessThan(300);
	return out.body;
}

/** Selects some words inside an element, as a drag would. */
export async function selectWords(page: Page, root: string, words: string) {
	await page.evaluate(
		([root, words]) => {
			const walk = document.createTreeWalker(document.querySelector(root)!, NodeFilter.SHOW_TEXT);
			for (let n = walk.nextNode(); n; n = walk.nextNode()) {
				const at = (n.textContent ?? '').indexOf(words);
				if (at < 0) continue;
				const range = document.createRange();
				range.setStart(n, at);
				range.setEnd(n, at + words.length);
				getSelection()!.removeAllRanges();
				getSelection()!.addRange(range);
				return;
			}
			throw new Error(`no such words: ${words}`);
		},
		[root, words] as const
	);
}

/**
 * A browser of its own beside the pictures' (closed by the picture's `after`): the
 * person's, by default, or the one `storage` keeps, or signed out. It shows
 * the theme the pictures are in: the person's own, as her device keeps it, or
 * another's, set to match.
 */
export async function another(
	page: Page,
	s: Seed,
	{ storage, signedOut = false }: { storage?: string; signedOut?: boolean } = {}
) {
	// The pictures' page, reloaded, says which scheme it is in now.
	await page.goto('/settings/appearance');
	await expect(page.getByRole('heading', { name: 'Appearance', exact: true })).toBeVisible();
	const scheme = await page.locator('html').getAttribute('data-scheme');
	const now = await page.context().storageState();
	const use = test.info().project.use;
	const context = await page
		.context()
		.browser()!
		.newContext({
			baseURL: use.baseURL,
			userAgent: use.userAgent,
			viewport: page.viewportSize(),
			deviceScaleFactor: use.deviceScaleFactor,
			reducedMotion: use.reducedMotion,
			serviceWorkers: use.serviceWorkers,
			timezoneId: use.timezoneId,
			locale: use.locale,
			storageState: signedOut
				? { cookies: [], origins: now.origins }
				: storage
					? JSON.parse(readFileSync(storage, 'utf8'))
					: now
		});
	const other = await context.newPage();
	await other.clock.setFixedTime(new Date(Math.max(Date.now(), Date.parse(s.now))));
	// Someone else wears the pictures' theme too.
	if (storage) {
		const look = THEME ? preset(THEME) : null;
		await other.goto('/');
		await api(other, 'PATCH', '/me/settings/preferences', {
			theme: look?.theme ?? 'standard',
			customTheme: look?.id ?? null,
			scheme
		});
	}
	return other;
}

/**
 * Deletes a theme of the person's own that a picture made in the editor,
 * once the editor has saved it, and lets the page hear of it.
 */
export async function dropTheme(page: Page, id: string) {
	await expect
		.poll(async () => (await page.request.get(`/api/v1/me/themes/${id}`)).status(), {
			timeout: 15_000
		})
		.toBe(200);
	await api(page, 'DELETE', `/me/themes/${id}`);
	await page.goto('/settings/appearance');
	await expect(page.getByRole('heading', { name: 'Appearance', exact: true })).toBeVisible();
}

export async function prefer(page: Page, preferences: Record<string, unknown>) {
	if (page.url() === 'about:blank') await page.goto('/');
	await api(page, 'PATCH', '/me/settings/preferences', preferences);
}

/**
 * The preferences that put one of the themes from Omarchy in use, by its slug,
 * as Settings, Appearance does (presets.svelte.ts), and the schemes it comes in.
 */
function preset(slug: string) {
	const file = join(import.meta.dirname, '../../src/lib/theme/presets/omarchy.json');
	const { themes } = JSON.parse(readFileSync(file, 'utf8')) as {
		themes: { slug: string; mode: 'light' | 'dark' | 'both'; doc: { id: string; base: string } }[];
	};
	const p = themes.find((t) => t.slug === slug);
	if (!p) throw new Error(`no theme from Omarchy called ${slug}`);
	return {
		id: p.doc.id,
		theme: p.doc.base,
		schemes: p.mode === 'both' ? (['light', 'dark'] as const) : ([p.mode] as const)
	};
}

/** One picture: how to get the page there, and what part of it to keep. */
export interface Shot {
	name: string;
	/** Gets the page ready and says what to take. */
	take: (page: Page, s: Seed) => Promise<Locator>;
	preferences?: Record<string, unknown>;
	/** For a layout that needs more or less room than most. */
	viewport?: { width: number; height: number };
	/** The part of what's taken to keep, in CSS pixels, where its end is empty. */
	top?: number;
	height?: number;
	/** CSS for the picture, to leave something out. */
	style?: string;
	/** False for a page that never goes quiet, as one the app's early fetch leaves unread. */
	idle?: boolean;
	/** Puts back what the picture changed, so the pictures after it are as they were. */
	after?: (page: Page, s: Seed) => Promise<void>;
}

/** A PNG as WebP, by the browser, so the pictures need no other tool. */
async function webp(page: Page, png: Buffer, quality: number) {
	const out = await page.evaluate(
		async ([data, quality]) => {
			const image = new Image();
			image.src = data as string;
			await image.decode();
			const canvas = document.createElement('canvas');
			canvas.width = image.naturalWidth;
			canvas.height = image.naturalHeight;
			canvas.getContext('2d')!.drawImage(image, 0, 0);
			return {
				data: canvas.toDataURL('image/webp', quality as number),
				size: [image.naturalWidth, image.naturalHeight] as [number, number]
			};
		},
		[`data:image/png;base64,${png.toString('base64')}`, quality] as const
	);
	expect(out.data).toMatch(/^data:image\/webp/);
	return { bytes: Buffer.from(out.data.split(',')[1], 'base64'), size: out.size };
}

/**
 * Takes each shot in light and dark, as `<name>-<scheme>.webp` in `out`, and
 * returns each one's size in pixels. With `theme`, the slug of a theme from
 * Omarchy, they are taken in that theme instead: one made in a single scheme
 * is taken once, in it, and written under both names, so a page showing the
 * dark one in dark mode still finds it.
 */
export async function takeAll(
	page: Page,
	shots: Shot[],
	out: string,
	{
		viewport,
		quality = 0.9,
		theme
	}: { viewport: { width: number; height: number }; quality?: number; theme?: string }
) {
	const s = seed();
	const sizes: Record<string, [number, number]> = {};
	const look = theme ? preset(theme) : null;
	// Each picture in every scheme before the next, so that what one changes
	// and puts back after itself is the same for each of its schemes.
	for (const shot of shots) {
		for (const scheme of look?.schemes ?? (['light', 'dark'] as const)) {
			await prefer(page, {
				...(look
					? { theme: look.theme, customTheme: look.id, scheme }
					: { theme: 'standard', customTheme: null, scheme }),
				taskPanel: 'boxes',
				...shot.preferences
			});
			const names = look?.schemes.length === 1 ? ['light', 'dark'] : [scheme];
			await page.setViewportSize(shot.viewport ?? viewport);
			// The app's clock stands still for each picture, at the moment it is
			// taken: what the setup made shows its day, and what a picture makes
			// shows just now, never in the future.
			await page.clock.setFixedTime(new Date(Math.max(Date.now(), Date.parse(s.now))));
			const target = await shot.take(page, s);
			await expect(page.locator('html')).toHaveAttribute('data-scheme', scheme);
			if (look) await expect(page.locator('html')).toHaveAttribute('data-custom-theme', look.id);
			if (shot.idle !== false) await target.page().waitForLoadState('networkidle');
			await target.page().evaluate(() => document.fonts.ready);
			const options = { animations: 'disabled', caret: 'hide', style: shot.style } as const;
			const box = await target.boundingBox();
			if (!box) throw new Error(`${shot.name} has nothing to show`);
			// What of it the window shows: a page's scrolling part draws nothing past it.
			const view = target.page().viewportSize()!;
			const top = Math.max(box.y + (shot.top ?? 0), 0);
			const bottom = Math.min(
				box.y + box.height,
				shot.height === undefined ? Infinity : top + shot.height,
				view.height
			);
			const left = Math.max(box.x, 0);
			const right = Math.min(box.x + box.width, view.width);
			const png = await target.page().screenshot({
				...options,
				clip: { x: left, y: top, width: right - left, height: bottom - top }
			});
			const { bytes, size } = await webp(page, png, quality);
			for (const name of names) writeFileSync(join(out, `${shot.name}-${name}.webp`), bytes);
			sizes[shot.name] = size;
			// Whatever a shot opened (a menu, a dialog) goes before the next.
			await page.keyboard.press('Escape');
			await page.mouse.move(0, 0);
			await shot.after?.(page, s);
		}
	}
	return sizes;
}

/** Sizes as JSON, as the formatter would write it, so that make lint stays happy. */
export function sizesJson(sizes: Record<string, [number, number]>) {
	const lines = Object.entries(sizes)
		.toSorted(([a], [b]) => a.localeCompare(b))
		.map(([name, [w, h]]) => `\t"${name}": [${w}, ${h}]`);
	return `{\n${lines.join(',\n')}\n}\n`;
}
