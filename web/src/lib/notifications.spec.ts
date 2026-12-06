import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from './api/client';
import { MORE_PAGES, notifications, type Notification } from './notifications.svelte';

// Each GET answers with the next of `pages`, as the server would page them.
vi.mock('./api/client', () => ({
	api: { GET: vi.fn() },
	call: (p: Promise<unknown>) => p,
	ApiError: class extends Error {}
}));
vi.mock('./desktop', () => ({ isDesktop: () => false, desktopNotify: vi.fn() }));

let made = 0;
function note(read: boolean): Notification {
	made++;
	return {
		id: `n${String(made).padStart(4, '0')}`,
		title: `Notice ${made}`,
		url: `/?task=t${made}`,
		createdAt: new Date(2026, 0, 1, 0, made).toISOString(),
		readAt: read ? new Date(2026, 0, 2).toISOString() : null
	} as Notification;
}

/** Serves `pages` in turn, the last with no cursor after it. */
function serve(pages: Notification[][]) {
	const get = vi.mocked(api.GET);
	get.mockReset();
	pages.forEach((items, i) => {
		const next = i < pages.length - 1 ? items.at(-1)!.id : undefined;
		get.mockResolvedValueOnce({ items, unread: 1, next } as never);
	});
	return get;
}

const readPage = () => Array.from({ length: 30 }, () => note(true));

beforeEach(async () => {
	notifications.forget();
	notifications.restore('u1');
	// The first page: one unread, so the list is not empty.
	serve([[note(false), ...readPage().slice(1)], []]);
	await notifications.refresh();
	notifications.next = notifications.items.at(-1)!.id;
});

describe('more', () => {
	it('loads one page with read ones shown', async () => {
		const get = serve([readPage(), readPage(), [note(false)]]);
		expect(await notifications.more(false)).toBe(30);
		expect(get).toHaveBeenCalledTimes(1);
		expect(notifications.items).toHaveLength(60);
	});

	it('goes on past pages of only read ones until one shows', async () => {
		const unread = note(false);
		const get = serve([readPage(), readPage(), [unread, ...readPage()], readPage()]);
		expect(await notifications.more(true)).toBe(1);
		expect(get).toHaveBeenCalledTimes(3);
		expect(notifications.visible(true).map((n) => n.id)).toContain(unread.id);
		expect(notifications.next).not.toBeNull();
	});

	it(`stops after ${MORE_PAGES} pages with nothing to show`, async () => {
		const get = serve(Array.from({ length: MORE_PAGES + 2 }, readPage));
		expect(await notifications.more(true)).toBe(0);
		expect(get).toHaveBeenCalledTimes(MORE_PAGES);
		// More remain, so Show older stays.
		expect(notifications.next).not.toBeNull();
		expect(notifications.items).toHaveLength(30 + 30 * MORE_PAGES);
	});

	it('stops where the list ends', async () => {
		const get = serve([readPage(), readPage()]);
		expect(await notifications.more(true)).toBe(0);
		expect(get).toHaveBeenCalledTimes(2);
		expect(notifications.next).toBeNull();
	});

	it('passes each page the cursor the one before gave', async () => {
		const first = readPage();
		const get = serve([first, [note(false)]]);
		const start = notifications.next;
		await notifications.more(true);
		const befores = get.mock.calls.map(
			(c) => (c[1] as { params: { query: { before: string } } }).params.query.before
		);
		expect(befores).toEqual([start, first.at(-1)!.id]);
	});
});
