import { defineConfig, devices } from '@playwright/test';

const port = process.env.HOLYARRS_E2E_PORT ?? '18741';
const control = process.env.HOLYARRS_FAKE_CONTROL_PORT ?? '18742';

// A plugin that acts as a media server: a fresh app of its own with a fake media server plugin
// (see plugin-media-server-server.mjs). Run: npx playwright test -c ../tests/setups/plugin-media-server.config.ts
export default defineConfig({
	testDir: '..',
	fullyParallel: false,
	workers: 1,
	retries: 0,
	reporter: [['list']],
	outputDir: '../../frontend/test-results/plugin-media-server',
	use: { baseURL: `http://127.0.0.1:${port}`, trace: 'retain-on-failure' },
	webServer: {
		command: 'node plugin-media-server-server.mjs',
		env: { HOLYARRS_E2E_PORT: port, HOLYARRS_FAKE_CONTROL_PORT: control },
		url: `http://127.0.0.1:${port}/readyz`,
		reuseExistingServer: false,
		timeout: 240_000,
		stdout: 'ignore',
		stderr: 'pipe'
	},
	projects: [{ name: 'plugin-media-server', testMatch: '**/mediaservers/plugin-media-server.spec.ts', use: { ...devices['Desktop Chrome'] } }]
});
