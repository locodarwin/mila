import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { session } from './session.svelte';

// What session.load() makes of each answer to GET /auth/state, given as the
// early answer app.html's head script would have asked for.
describe('loading the session', () => {
	const kept = new Map<string, string>();
	const user = { id: 'u1', email: 'sam@example.com', name: 'Sam', preferences: {} };

	beforeEach(() => {
		kept.clear();
		vi.stubGlobal('localStorage', {
			getItem: (k: string) => kept.get(k) ?? null,
			setItem: (k: string, v: string) => void kept.set(k, v),
			removeItem: (k: string) => void kept.delete(k),
			key: (i: number) => [...kept.keys()][i] ?? null,
			get length() {
				return kept.size;
			}
		});
		// The app has run here before, for Sam.
		kept.set('mila.session', JSON.stringify({ user, passkeys: true, workspaces: [] }));
	});
	afterEach(() => vi.unstubAllGlobals());

	const answer = (res: Promise<Response>) =>
		vi.stubGlobal('window', { milaEarly: { '/auth/state': res } });
	const json = (status: number, body: unknown) =>
		Promise.resolve(
			new Response(JSON.stringify(body), {
				status,
				headers: { 'Content-Type': 'application/json' }
			})
		);

	it("knows the session is over from the server's own answer", async () => {
		answer(json(200, { setupRequired: false, passkeys: true }));
		await session.load();
		expect(session.noSession).toBe(true);
		expect(session.user).toBeNull();
	});

	it('is not over while it still works', async () => {
		answer(json(200, { setupRequired: false, passkeys: true, user }));
		await session.load();
		expect(session.noSession).toBe(false);
		expect(session.user?.id).toBe('u1');
	});

	it('is not over offline: the app opens from its copy', async () => {
		answer(Promise.reject(new TypeError('Failed to fetch')));
		await session.load();
		expect(session.noSession).toBe(false);
		expect(session.user?.id).toBe('u1');
	});

	it('is not over when something in between answers', async () => {
		// A proxy with the server down.
		answer(Promise.resolve(new Response('<html>Bad gateway</html>', { status: 502 })));
		await expect(session.load()).rejects.toThrow();
		expect(session.noSession).toBe(false);
		// The server itself refusing, or failing.
		answer(json(401, { error: 'unauthenticated', message: 'Sign in first.' }));
		await expect(session.load()).rejects.toThrow();
		expect(session.noSession).toBe(false);
		answer(json(500, { error: 'internal', message: 'Something went wrong.' }));
		await expect(session.load()).rejects.toThrow();
		expect(session.noSession).toBe(false);
		// A captive portal's page, answering for the server.
		answer(Promise.resolve(new Response('<html>Sign in to the Wi-Fi</html>', { status: 200 })));
		await expect(session.load()).rejects.toThrow();
		expect(session.noSession).toBe(false);
		answer(json(200, { portal: 'Sign in to the Wi-Fi' }));
		await session.load().catch(() => {});
		expect(session.noSession).toBe(false);
	});
});
