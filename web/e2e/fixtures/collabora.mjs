// A stand-in for Collabora Online, for the browser tests of editing Word and
// Excel files: its discovery, and an editor page that takes the form Mila
// posts into its frame, checks the token by calling Mila back as Collabora
// would (CheckFileInfo), and speaks enough of Collabora's postMessage API
// for the app: Frame_Ready, Document_Loaded once the host says it is
// ready, and UI_Close from its Close button. Started beside the server by
// playwright.config.ts: node e2e/fixtures/collabora.mjs <port>.
import { createServer } from 'node:http';

const port = Number(process.argv[2] || 4274);
const origin = `http://127.0.0.1:${port}`;
const urlsrc = `${origin}/browser/fake/cool.html?`;

const discovery = `<?xml version="1.0" encoding="utf-8"?>
<wopi-discovery>
	<net-zone name="external-http">
		<app name="writer">
${['docx', 'doc', 'odt'].map((e) => `			<action ext="${e}" name="edit" urlsrc="${urlsrc}"/>\n			<action ext="${e}" name="view" urlsrc="${urlsrc}"/>`).join('\n')}
		</app>
		<app name="calc">
${['xlsx', 'xls', 'ods'].map((e) => `			<action ext="${e}" name="edit" urlsrc="${urlsrc}"/>\n			<action ext="${e}" name="view" urlsrc="${urlsrc}"/>`).join('\n')}
		</app>
	</net-zone>
</wopi-discovery>
`;

const escape = (s) => String(s).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);

/** The editor's page: what it was sent, and the messages. */
function page(info, form) {
	const host = JSON.stringify(info.PostMessageOrigin ?? '');
	return `<!doctype html>
<html><head><meta charset="utf-8"><title>Fake editor</title></head>
<body>
<h1 id="name">${escape(info.BaseFileName ?? 'no file')}</h1>
<p id="user">${escape(info.UserFriendlyName ?? '')}</p>
<p id="write">${info.UserCanWrite ? 'can write' : 'read only'}</p>
<p id="ttl">${escape(form.access_token_ttl ?? '')}</p>
<p id="state">waiting</p>
<button id="close" type="button">Close</button>
<script>
const host = ${host};
const send = (id, values) => parent.postMessage(JSON.stringify({ MessageId: id, SendTime: Date.now(), Values: values || {} }), host);
addEventListener('message', (e) => {
	if (e.origin !== host) return;
	const m = JSON.parse(e.data);
	if (m.MessageId === 'Host_PostmessageReady') {
		document.getElementById('state').textContent = 'host ready';
		send('App_LoadingStatus', { Status: 'Document_Loaded' });
	}
});
document.getElementById('close').onclick = () => send('UI_Close', { EverModified: false });
send('App_LoadingStatus', { Status: 'Frame_Ready' });
</script>
</body></html>`;
}

createServer(async (req, res) => {
	const url = new URL(req.url ?? '/', origin);
	if (url.pathname === '/healthz') return res.end('ok');
	if (url.pathname === '/hosting/discovery') {
		res.setHeader('Content-Type', 'text/xml');
		return res.end(discovery);
	}
	if (url.pathname === '/browser/fake/cool.html' && req.method === 'POST') {
		let body = '';
		for await (const chunk of req) body += chunk;
		const form = Object.fromEntries(new URLSearchParams(body));
		const src = url.searchParams.get('WOPISrc') ?? '';
		let info = {};
		if (form.access_token && src) {
			const answer = await fetch(`${src}?access_token=${encodeURIComponent(form.access_token)}`);
			if (answer.ok) info = await answer.json();
		}
		res.setHeader('Content-Type', 'text/html; charset=utf-8');
		return res.end(page(info, form));
	}
	res.statusCode = 404;
	res.end('not found');
}).listen(port, '127.0.0.1');
