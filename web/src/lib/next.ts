const appOrigin = () => (typeof location === 'undefined' ? 'http://mila.invalid' : location.origin);

/**
 * Where to go after signing in: a path on this site, with its query and
 * fragment, else "/". The address is resolved as the browser would follow
 * it, so `//host`, `/\host` and a tab, CR or LF inside (which the browser
 * drops, making `/<tab>/host` into `//host`) cannot send someone to another
 * site. A path that resolves to one starting `//` (`/a/..//host`) is
 * refused too: given to the browser again, it would be read as a host.
 */
export function safeNext(raw: string | null, here: string = appOrigin()): string {
	if (!raw || !raw.startsWith('/')) return '/';
	let u: URL;
	try {
		u = new URL(raw, `${here}/`);
	} catch {
		return '/';
	}
	if (u.origin !== here || u.pathname.startsWith('//')) return '/';
	return u.pathname + u.search + u.hash;
}

const REMEMBERED = 'mila.next';
const LINK_LIFETIME = 15 * 60_000;

/**
 * Remembers where to go once an email link signs this browser in, for as
 * long as the link works: the link opens on its own page, without ?next=.
 */
export function rememberNext(path: string) {
	try {
		localStorage.setItem(REMEMBERED, JSON.stringify({ path, at: Date.now() }));
	} catch {
		// the link then leads to the inbox
	}
}

/** Where an email link's sign-in goes: the page remembered for it, once, else "/". */
export function takeNext(): string {
	try {
		const saved = JSON.parse(localStorage.getItem(REMEMBERED) ?? 'null');
		localStorage.removeItem(REMEMBERED);
		if (saved && Date.now() - saved.at < LINK_LIFETIME) return safeNext(saved.path);
	} catch {
		// nothing usable remembered
	}
	return '/';
}
