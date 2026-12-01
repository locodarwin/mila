// The codes an authenticator app shows (RFC 6238: HMAC-SHA1, 30 seconds,
// six digits), for a key as Mila shows it to type into one.
import { createHmac } from 'node:crypto';

const ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';

function base32(text: string): Buffer {
	let bits = '';
	for (const c of text.replace(/\s+/g, '').toUpperCase()) {
		bits += ALPHABET.indexOf(c).toString(2).padStart(5, '0');
	}
	const bytes = [];
	for (let i = 0; i + 8 <= bits.length; i += 8) bytes.push(parseInt(bits.slice(i, i + 8), 2));
	return Buffer.from(bytes);
}

/** The code for a key at a moment; `steps` moves it on by 30 seconds each. */
export function appCode(secret: string, steps = 0, at = Date.now()): string {
	const counter = Buffer.alloc(8);
	counter.writeBigUInt64BE(BigInt(Math.floor(at / 30_000) + steps));
	const sum = createHmac('sha1', base32(secret)).update(counter).digest();
	const off = sum[sum.length - 1] & 0x0f;
	const v = (sum.readUInt32BE(off) & 0x7fffffff) % 1_000_000;
	return String(v).padStart(6, '0');
}
