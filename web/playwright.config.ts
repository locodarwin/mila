import { defineConfig, devices } from '@playwright/test';

// Browser tests run against the real binary, so the embedded build, the
// routing, the security headers and sign-in are all part of what is
// tested. The server sends email to a directory the tests read, and its
// log (where the setup link appears) goes to a file.
// MILA_E2E_PORT runs a second server beside one already under test.
const PORT = process.env.MILA_E2E_PORT || '4173';
export const SERVER = `http://localhost:${PORT}`;
/** Another site with pictures, inside the network, that the server may fetch from. */
export const IMAGE_SITE = `http://127.0.0.1:${Number(PORT) + 100}`;
/** A stand-in for Collabora Online, the Word and Excel editor. */
export const COLLABORA = `http://127.0.0.1:${Number(PORT) + 101}`;
/**
 * The server's editor for Word and Excel files (MILA_EDITOR), chosen by
 * MILA_E2E_EDITOR: collabora by default, against the stand-in above;
 * wordcraft, with stand-ins for WordCraft and GridCraft installed
 * (e2e/fixtures/craft) and served at OFFICE, another name for this port;
 * or none. Tests that need one skip under the others.
 */
export const EDITOR = (process.env.MILA_E2E_EDITOR || 'collabora') as
	'none' | 'wordcraft' | 'collabora';
/** The editors' own origin, with wordcraft. */
export const OFFICE = `http://127.0.0.1:${PORT}`;
export const DATA = '../tmp/e2e';

const editorFlags = {
	none: '--editor none',
	wordcraft: `--editor wordcraft --office-origin ${OFFICE}`,
	collabora: `--editor collabora --collabora-url ${COLLABORA}`
}[EDITOR];
// The stand-ins go where mila office install would put the editors.
const standIns =
	EDITOR === 'wordcraft'
		? ' && for a in wordcraft gridcraft; do mkdir -p tmp/e2e/data/office/$a && cp web/e2e/fixtures/craft/* tmp/e2e/data/office/$a/; done'
		: '';

export default defineConfig({
	testDir: 'e2e',
	fullyParallel: true,
	// GitHub's runners have few cores, and Playwright's default of half of
	// them leaves one worker; two halve the run.
	// One server for every test: left to itself Playwright takes half the cores,
	// and at 16 workers ordinary waits run out on pages that have nothing wrong.
	workers: process.env.CI ? 2 : 6,
	// Those runners are slower and vary from run to run, so CI waits longer.
	timeout: process.env.CI ? 60_000 : 30_000,
	expect: { timeout: process.env.CI ? 10_000 : 5_000 },
	reporter: process.env.CI ? 'github' : 'list',
	use: { baseURL: SERVER },
	projects: [
		{ name: 'setup', testMatch: /global\.setup\.ts/ },
		{
			name: 'desktop',
			testMatch: '**/*.e2e.ts',
			dependencies: ['setup'],
			use: { ...devices['Desktop Chrome'] }
		},
		{
			name: 'phone',
			testMatch: '**/*.e2e.ts',
			dependencies: ['setup'],
			use: { ...devices['Pixel 7'] }
		},
		// Tests that change how everyone signs in (requiring a second step) run
		// after the rest. CI runs desktop alone, so there they wait for that;
		// MILA_E2E_LAST=alone runs them straight after the setup.
		{
			name: 'last',
			testMatch: '**/*.last.ts',
			dependencies:
				process.env.MILA_E2E_LAST === 'alone'
					? ['setup']
					: process.env.CI
						? ['desktop']
						: ['desktop', 'phone'],
			use: { ...devices['Desktop Chrome'] }
		}
	],
	webServer: [
		{
			command: [
				'cd .. && make build && rm -rf tmp/e2e && mkdir -p tmp/e2e/inbound' + standIns,
				`&& ./bin/mila serve --update-check off --listen 127.0.0.1:${PORT} --base-url ` + SERVER,
				'--data-dir tmp/e2e/data --smtp-url file://$PWD/tmp/e2e/mail --sign-in-rate 1000 --invite-rate 10000 --oauth on',
				// The organization sign-in's stand-in provider is on this computer.
				'--oidc-allow-private on',
				"--imap-url file://$PWD/tmp/e2e/inbound --inbound-address 'mila+{token}@example.test' --imap-poll 1",
				`--image-link-allow 127.0.0.1:${Number(PORT) + 100} ${editorFlags}`,
				'--log-format text 2>&1 | tee tmp/e2e/server.log'
			].join(' '),
			url: SERVER + '/healthz',
			timeout: 180_000,
			reuseExistingServer: false
		},
		{
			command: `node e2e/fixtures/imagesite.mjs ${Number(PORT) + 100}`,
			url: IMAGE_SITE + '/healthz',
			reuseExistingServer: false
		},
		{
			command: `node e2e/fixtures/collabora.mjs ${Number(PORT) + 101}`,
			url: COLLABORA + '/healthz',
			reuseExistingServer: false
		}
	]
});
