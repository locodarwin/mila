import { describe, expect, it } from 'vitest';
import { attachmentOf, fileUrl, imageAddress, imageSource, outsideImage } from './attachmentUrl';

describe("images' addresses", () => {
	it("know this Mila's attachments", () => {
		expect(attachmentOf(fileUrl('ws-1', 'a-2'))).toEqual({ ws: 'ws-1', id: 'a-2' });
		for (const not of [
			'/api/v1/workspaces/ws-1/attachments/a-2/file?x=1',
			'/api/v1/workspaces/ws 1/attachments/a/file',
			'https://example.com/api/v1/workspaces/w/attachments/a/file',
			'//example.com/api/v1/workspaces/w/attachments/a/file',
			'/api/v1/workspaces/w/file-versions/a/file'
		])
			expect(attachmentOf(not), not).toBeNull();
	});

	it("tell another site's image from Mila's own", () => {
		const here = 'https://mila.example.com/projects/1';
		expect(outsideImage('https://pics.example.org/a.png', here)).toBe(true);
		expect(outsideImage('//pics.example.org/a.png', here)).toBe(true);
		expect(outsideImage('HTTP://pics.example.org/a.png', here)).toBe(true);
		expect(outsideImage('https://mila.example.com/api/v1/x', here)).toBe(false);
		expect(outsideImage(fileUrl('w', 'a'), here)).toBe(false);
		expect(outsideImage('data:image/png;base64,AAAA', here)).toBe(false);
		expect(outsideImage('blob:https://mila.example.com/1', here)).toBe(false);
	});

	it('read an address as the browser does, not as it looks', () => {
		const here = 'https://mila.example.com/projects/1';
		// Each of these goes to another site, though none starts with "//" or "http://".
		for (const [src, href] of [
			['/\\evil.com/x.png', 'https://evil.com/x.png'],
			['\\\\evil.com/x.png', 'https://evil.com/x.png'],
			['http:evil.com/x.png', 'http://evil.com/x.png'],
			['ht\ttps://evil.com/x.png', 'https://evil.com/x.png']
		])
			expect(imageSource(src, here), src).toEqual({ kind: 'outside', href });
		// Mila's own, made whole.
		expect(imageSource(fileUrl('w', 'a'), here)).toEqual({
			kind: 'own',
			href: 'https://mila.example.com/api/v1/workspaces/w/attachments/a/file'
		});
		// Anything but a web address is no picture at all.
		for (const src of ['javascript:alert(1)', 'data:image/png;base64,AAAA', 'file:///etc/x.png'])
			expect(imageSource(src, here).kind, src).toBe('none');
		expect(imageSource('http://[bad', here)).toEqual({ kind: 'none', href: '' });
	});

	it('take a pasted address as an image only when it names one', () => {
		expect(imageAddress(' https://pics.example.org/cat.PNG?size=2 ')).toBe(
			'https://pics.example.org/cat.PNG?size=2'
		);
		expect(imageAddress('https://pics.example.org/page.html')).toBeNull();
		expect(imageAddress('see https://pics.example.org/cat.png')).toBeNull();
		expect(imageAddress('ftp://pics.example.org/cat.png')).toBeNull();
		expect(imageAddress('javascript:alert(1)//.png')).toBeNull();
	});
});
