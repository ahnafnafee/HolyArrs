import { defineConfig, devices } from '@playwright/test';
import { resolve } from 'node:path';

const port = 18746;
export default defineConfig({
	testDir: '..',
	testMatch: '**/mediafiles/library-folder-filter.spec.ts',
	workers: 1,
	retries: 0,
	reporter: [['list']],
	outputDir: '../../frontend/test-results/library-folder-filter',
	use: { baseURL: `http://127.0.0.1:${port}`, trace: 'retain-on-failure' },
	webServer: {
		command: `npm run dev -- --host 127.0.0.1 --port ${port} --strictPort`,
		cwd: resolve(import.meta.dirname, '../../frontend'),
		url: `http://127.0.0.1:${port}`,
		reuseExistingServer: false,
		timeout: 120_000
	},
	projects: [
		{ name: 'desktop', use: { ...devices['Desktop Chrome'] } },
		{ name: 'phone', use: { ...devices['Pixel 7'] } }
	]
});
