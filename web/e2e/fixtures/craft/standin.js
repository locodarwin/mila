// A stand-in for WordCraft's and GridCraft's web builds, for the browser
// tests: playwright.config.ts copies it where mila office install puts
// them, as both. It speaks their bridge (craft-web-host) to the relay page
// framing it: ready once loaded, the file taken from open, and Change,
// Save and Save As sending dirty and save as the editors do.
(() => {
	'use strict';
	const app = location.pathname.split('/')[1];
	const ext = app === 'gridcraft' ? 'xlsx' : 'docx';
	let name = '';
	const post = (message, transfer) =>
		window.parent.postMessage(message, location.origin, transfer || []);
	window.addEventListener('message', (e) => {
		if (e.source !== window.parent || e.origin !== location.origin) return;
		if (e.data && e.data.type === app + ':open') {
			name = e.data.name;
			document.getElementById('name').textContent = name;
			document.getElementById('size').textContent = String(e.data.bytes.byteLength);
		}
	});
	const save = (as, saveAs) => {
		const bytes = new TextEncoder().encode('saved by ' + app + ' at ' + Date.now()).buffer;
		post({ type: app + ':save', name: as, bytes, saveAs }, [bytes]);
		post({ type: app + ':dirty', dirty: false });
	};
	document
		.getElementById('change')
		.addEventListener('click', () => post({ type: app + ':dirty', dirty: true }));
	document.getElementById('save').addEventListener('click', () => save(name, false));
	document.getElementById('save-as').addEventListener('click', () => save('Copy.' + ext, true));
	post({ type: app + ':ready', version: '0.0.1', appVersion: '0.0.1', file: null });
})();
