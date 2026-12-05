// Another site with pictures on it, for the browser tests of an image put in
// by its link: Mila's server fetches from it (the test server lets it reach
// this one address inside its network, --image-link-allow, and never by a
// redirect). Started beside the server by playwright.config.ts:
// node e2e/fixtures/imagesite.mjs <port>.
import { createServer } from 'node:http';
import { deflateSync } from 'node:zlib';

/** A plain PNG of w by h, all one color. */
function png(w, h) {
	const table = Array.from({ length: 256 }, (_, n) => {
		let c = n;
		for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
		return c >>> 0;
	});
	const crc = (buf) => {
		let c = 0xffffffff;
		for (const b of buf) c = table[(c ^ b) & 0xff] ^ (c >>> 8);
		return (c ^ 0xffffffff) >>> 0;
	};
	const chunk = (type, data) => {
		const len = Buffer.alloc(4);
		len.writeUInt32BE(data.length);
		const body = Buffer.concat([Buffer.from(type, 'ascii'), data]);
		const sum = Buffer.alloc(4);
		sum.writeUInt32BE(crc(body));
		return Buffer.concat([len, body, sum]);
	};
	const head = Buffer.alloc(13);
	head.writeUInt32BE(w, 0);
	head.writeUInt32BE(h, 4);
	head[8] = 8;
	head[9] = 2;
	const rows = Buffer.alloc((w * 3 + 1) * h);
	for (let y = 0; y < h; y++)
		for (let x = 0; x < w; x++) rows.set([40, 120, 200], y * (w * 3 + 1) + 1 + x * 3);
	return Buffer.concat([
		Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
		chunk('IHDR', head),
		chunk('IDAT', deflateSync(rows)),
		chunk('IEND', Buffer.alloc(0))
	]);
}

const picture = png(60, 40);
const port = Number(process.argv[2] || 4273);
createServer((req, res) => {
	const path = new URL(req.url ?? '/', 'http://x').pathname;
	if (path === '/healthz') return res.end('ok');
	if (path === '/heron.png' || path === '/photos/marsh') {
		res.setHeader('Content-Type', 'image/png');
		return res.end(picture);
	}
	if (path === '/moved.png') {
		res.statusCode = 302;
		res.setHeader('Location', '/heron.png');
		return res.end();
	}
	if (path === '/page.png') {
		// Named and typed as a picture, but a web page.
		res.setHeader('Content-Type', 'image/png');
		return res.end('<!doctype html><title>Not a picture</title>');
	}
	res.statusCode = 404;
	res.end('not found');
}).listen(port, '127.0.0.1');
