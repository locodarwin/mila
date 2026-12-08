import { describe, expect, it } from 'vitest';
import { editorLines, secureOrigin, suggestCollabora, suggestOffice } from './editing';

describe('secureOrigin', () => {
	it('counts HTTPS and this computer as secure, and nothing else', () => {
		expect(secureOrigin('https://office.mila.example.com')).toBe(true);
		expect(secureOrigin('http://localhost:8081')).toBe(true);
		expect(secureOrigin('http://127.0.0.1:8081')).toBe(true);
		expect(secureOrigin('http://192.168.1.37:8081')).toBe(false);
		expect(secureOrigin('http://office.example.com')).toBe(false);
		expect(secureOrigin('not an address')).toBe(false);
	});
});

describe('suggestions', () => {
	it('gives a named Mila a second name, and an address the next port', () => {
		expect(suggestOffice('https://mila.example.com')).toEqual({
			origin: 'https://office.mila.example.com',
			listen: ''
		});
		expect(suggestOffice('http://192.168.1.37:8080')).toEqual({
			origin: 'http://192.168.1.37:8081',
			listen: ':8081'
		});
		expect(suggestCollabora('https://mila.example.com')).toBe('https://collabora.example.com');
		expect(suggestCollabora('https://example.com')).toBe('https://collabora.example.com');
		expect(suggestCollabora('http://192.168.1.37:8080')).toBe('http://192.168.1.37:9980');
	});
});

describe('editorLines', () => {
	it('offers every editor but the one on now, with its address', () => {
		const none = editorLines({ editor: 'none', base_url: 'https://mila.example.com' });
		expect(none.map((l) => l.id)).toEqual(['wordcraft', 'collabora']);
		expect(none[0].text).toBe(
			'MILA_EDITOR=wordcraft\nMILA_OFFICE_ORIGIN=https://office.mila.example.com'
		);
		const wc = editorLines({
			editor: 'wordcraft',
			base_url: 'http://192.168.1.37:8080',
			wordcraft: { origin: 'http://192.168.1.37:8081', listen: ':8081' }
		});
		expect(wc.map((l) => l.id)).toEqual(['none', 'collabora']);
		expect(wc[1].text).toBe('MILA_EDITOR=collabora\nMILA_COLLABORA_URL=http://192.168.1.37:9980');
		const cool = editorLines({
			editor: 'collabora',
			base_url: 'http://192.168.1.37:8080',
			collabora: { url: 'http://192.168.1.35:9980' }
		});
		expect(cool[1].text).toBe(
			'MILA_EDITOR=wordcraft\nMILA_OFFICE_ORIGIN=http://192.168.1.37:8081\nMILA_OFFICE_LISTEN=:8081'
		);
	});
});
