// A stand-in OpenID Connect provider for the browser tests, on a port of
// this computer: a discovery document, keys of its own, an authorization
// endpoint that signs in whoever the test says at once and sends the browser
// back, and a token endpoint that checks the client, the redirect address and
// PKCE. Its ID tokens can be told to get things wrong. Mila reaches it over
// plain http only because it is on this computer.
import { createHash, generateKeyPairSync, randomBytes, sign } from 'node:crypto';
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http';
import type { AddressInfo } from 'node:net';

export interface Person {
	email: string;
	name?: string;
	/** email_verified; undefined leaves it out. */
	verified?: boolean;
	/**
	 * The provider's own name for them, the ID token's sub; undefined makes
	 * one from the address, lowercased, so one person keeps one however their
	 * address is written.
	 */
	sub?: string;
}

/** What the next ID tokens get wrong. */
export interface Spoil {
	issuer?: string;
	audience?: string;
	expired?: boolean;
}

export interface StandIn {
	issuer: string;
	clientId: string;
	clientSecret: string;
	/** Who signs in at the provider next. */
	as(person: Person): void;
	spoil(s: Spoil): void;
	close(): Promise<void>;
}

const b64 = (b: Buffer | string) => Buffer.from(b).toString('base64url');

export async function standInProvider(): Promise<StandIn> {
	const { privateKey, publicKey } = generateKeyPairSync('rsa', { modulusLength: 2048 });
	const jwk = publicKey.export({ format: 'jwk' });
	const clientId = 'mila-e2e';
	const clientSecret = randomBytes(12).toString('base64url');
	let person: Person = { email: 'nobody@example.com', verified: true };
	let spoiled: Spoil = {};
	const codes = new Map<
		string,
		{ redirect: string; challenge: string; nonce: string; person: Person }
	>();
	let issuer = '';

	const json = (res: ServerResponse, status: number, body: unknown) => {
		res.writeHead(status, { 'Content-Type': 'application/json' });
		res.end(JSON.stringify(body));
	};
	const form = (req: IncomingMessage) =>
		new Promise<URLSearchParams>((done) => {
			let raw = '';
			req.on('data', (c) => (raw += c));
			req.on('end', () => done(new URLSearchParams(raw)));
		});

	function idToken(nonce: string, p: Person): string {
		const now = Math.floor(Date.now() / 1000);
		const claims: Record<string, unknown> = {
			iss: spoiled.issuer ?? issuer,
			sub: p.sub ?? `sub-${p.email.toLowerCase()}`,
			aud: spoiled.audience ?? clientId,
			iat: spoiled.expired ? now - 7200 : now,
			exp: spoiled.expired ? now - 3600 : now + 3600,
			nonce,
			email: p.email,
			name: p.name ?? p.email
		};
		if (p.verified !== undefined) claims.email_verified = p.verified;
		const head = b64(JSON.stringify({ alg: 'RS256', kid: 'k1', typ: 'JWT' }));
		const body = b64(JSON.stringify(claims));
		const sig = sign('RSA-SHA256', Buffer.from(`${head}.${body}`), privateKey);
		return `${head}.${body}.${b64(sig)}`;
	}

	const server = createServer(async (req, res) => {
		const url = new URL(req.url ?? '/', issuer);
		if (req.method === 'GET' && url.pathname === '/.well-known/openid-configuration') {
			return json(res, 200, {
				issuer,
				authorization_endpoint: `${issuer}/authorize`,
				token_endpoint: `${issuer}/token`,
				jwks_uri: `${issuer}/keys`,
				response_types_supported: ['code'],
				subject_types_supported: ['public'],
				id_token_signing_alg_values_supported: ['RS256'],
				code_challenge_methods_supported: ['S256']
			});
		}
		if (req.method === 'GET' && url.pathname === '/keys') {
			return json(res, 200, { keys: [{ ...jwk, kid: 'k1', use: 'sig', alg: 'RS256' }] });
		}
		if (req.method === 'GET' && url.pathname === '/authorize') {
			const q = url.searchParams;
			const redirect = q.get('redirect_uri') ?? '';
			if (
				q.get('client_id') !== clientId ||
				q.get('response_type') !== 'code' ||
				q.get('code_challenge_method') !== 'S256' ||
				!redirect
			) {
				res.writeHead(400);
				return res.end('bad authorization request');
			}
			const code = randomBytes(16).toString('base64url');
			codes.set(code, {
				redirect,
				challenge: q.get('code_challenge') ?? '',
				nonce: q.get('nonce') ?? '',
				person: { ...person }
			});
			const back = new URL(redirect);
			back.searchParams.set('code', code);
			back.searchParams.set('state', q.get('state') ?? '');
			res.writeHead(302, { Location: back.toString() });
			return res.end();
		}
		if (req.method === 'POST' && url.pathname === '/token') {
			const f = await form(req);
			let [id, secret] = [f.get('client_id'), f.get('client_secret')];
			const basic = req.headers.authorization?.match(/^Basic (.+)$/)?.[1];
			if (basic) {
				const [u, p] = Buffer.from(basic, 'base64').toString().split(':');
				[id, secret] = [decodeURIComponent(u), decodeURIComponent(p)];
			}
			if (id !== clientId || secret !== clientSecret) {
				return json(res, 401, { error: 'invalid_client' });
			}
			const g = codes.get(f.get('code') ?? '');
			codes.delete(f.get('code') ?? '');
			const challenge = createHash('sha256')
				.update(f.get('code_verifier') ?? '')
				.digest('base64url');
			if (!g || f.get('redirect_uri') !== g.redirect || challenge !== g.challenge) {
				return json(res, 400, { error: 'invalid_grant' });
			}
			return json(res, 200, {
				access_token: randomBytes(16).toString('base64url'),
				token_type: 'Bearer',
				expires_in: 3600,
				id_token: idToken(g.nonce, g.person)
			});
		}
		res.writeHead(404);
		res.end();
	});
	await new Promise<void>((done) => server.listen(0, '127.0.0.1', done));
	issuer = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
	return {
		issuer,
		clientId,
		clientSecret,
		as: (p) => (person = { verified: true, ...p }),
		spoil: (s) => (spoiled = s),
		close: () => new Promise((done) => server.close(() => done()))
	};
}
