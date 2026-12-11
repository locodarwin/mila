import { describe, expect, it } from 'vitest';
import { outlived, saysNobody, sessionSays } from './owner';

describe('an ended session', () => {
	const state = { setupRequired: false, passkeys: true };

	it("is the server's own answer that nobody is signed in", () => {
		expect(saysNobody(state)).toBe(true);
		expect(saysNobody({ ...state, user: null })).toBe(true);
		expect(saysNobody({ ...state, local: false, organizationButton: 'Okta' })).toBe(true);
	});

	it('is not a session that still works', () => {
		expect(saysNobody({ ...state, user: { id: 'u1', name: 'Sam' } })).toBe(false);
	});

	it('is never an answer from something in between', () => {
		// A proxy's error page, a captive portal's sign-in or a JSON answer of
		// another shape: none says anything about the session.
		expect(saysNobody(undefined)).toBe(false);
		expect(saysNobody(null)).toBe(false);
		expect(saysNobody('<html>Sign in to the Wi-Fi</html>')).toBe(false);
		expect(saysNobody({})).toBe(false);
		expect(saysNobody({ error: 'unauthenticated', message: 'Sign in first.' })).toBe(false);
		expect(saysNobody({ setupRequired: 'false', passkeys: true })).toBe(false);
		expect(saysNobody({ setupRequired: false })).toBe(false);
	});

	it("is said by the open app's check only on the server's own word", () => {
		expect(sessionSays(true, state)).toBe('nobody');
		expect(sessionSays(true, { ...state, user: { id: 'u1', name: 'Sam' } })).toBe('someone');
		// A proxy's own sign-in or error page, whatever its status, or an
		// answer of another shape: the copy stays.
		expect(sessionSays(false, { error: 'unauthenticated' })).toBe('unknown');
		expect(sessionSays(false, state)).toBe('unknown');
		expect(sessionSays(true, '<html>Sign in to the proxy</html>')).toBe('unknown');
		expect(sessionSays(true, null)).toBe('unknown');
		expect(sessionSays(true, { user: { id: 'u1' } })).toBe('unknown');
	});

	it('ends the copy only where there is one and the server said so', () => {
		expect(outlived(true, 'u1')).toBe(true);
		// Offline, or the server out of reach: the app opens from its copy.
		expect(outlived(false, 'u1')).toBe(false);
		// Nobody ever signed in here (a new device, or one being set up), or
		// the copy went already: nothing to end.
		expect(outlived(true, null)).toBe(false);
		expect(outlived(false, null)).toBe(false);
	});
});
