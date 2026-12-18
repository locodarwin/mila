import { defineConfig, devices } from '@playwright/test';
import shots from './playwright.shots.config';

// Phone review pictures: the docs seed, every main screen at phone sizes.
const phone = (name: string, use: object) => ({
	name,
	dependencies: ['seed'],
	testMatch: /phone.*\.shots\.ts/,
	use
});
export default defineConfig({
	...shots,
	projects: [
		{ name: 'seed', testMatch: /docs\.setup\.ts/ },
		phone('pixel7', { ...devices['Pixel 7'], deviceScaleFactor: 2 }),
		phone('iphone', { ...devices['iPhone 13'] }),
		phone('small', {
			...devices['Pixel 7'],
			viewport: { width: 360, height: 680 },
			screen: { width: 360, height: 680 },
			deviceScaleFactor: 2
		})
	]
});
