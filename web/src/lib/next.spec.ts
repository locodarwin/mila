import { describe, expect, it } from 'vitest';
import { safeNext } from './next';

const HERE = 'https://mila.example';

describe('safeNext', () => {
	it.each([
		[null, '/'],
		['', '/'],
		['/upcoming', '/upcoming'],
		['/settings/security?x=1', '/settings/security?x=1'],
		['/wiki?page=1#part', '/wiki?page=1#part'],
		['//evil.example/x', '/'],
		['/\\evil.example', '/'],
		['https://evil.example', '/'],
		['javascript:alert(1)', '/'],
		// The browser drops a tab, CR or LF, so each of these is //evil.example.
		['/\t/evil.example/login', '/'],
		['/\r/evil.example/login', '/'],
		['/\n/evil.example/login', '/'],
		['/\t\\evil.example', '/'],
		['/\\\tevil.example', '/'],
		['\t//evil.example', '/'],
		// Dot segments that leave a path starting // would name a host next time.
		['/a/..//evil.example/x', '/'],
		['/.//evil.example', '/'],
		['/x/%2e%2e//evil.example', '/'],
		['/a/../upcoming', '/upcoming'],
		// Inside a path they are dropped and the path stays here.
		['/up\tcoming', '/upcoming']
	])('%j goes to %s', (raw, want) => {
		expect(safeNext(raw, HERE)).toBe(want);
	});

	it('reads ?next= as the login page gets it', () => {
		const next = new URL(`${HERE}/login?again=1&next=/%09/evil.example/login`).searchParams.get(
			'next'
		);
		expect(safeNext(next, HERE)).toBe('/');
	});
});
