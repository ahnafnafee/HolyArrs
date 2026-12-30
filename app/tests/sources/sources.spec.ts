import { createServer } from 'node:http';
import { expect, test, type Page } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';
import { indexerKey, indexerPort } from '../fakes/index.mjs';

// Sources against the fake Torznab Source and rss feed in fakes/.
test.describe.configure({ mode: 'serial' });

let page: Page;
const base = `http://127.0.0.1:${indexerPort}`;

test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext()).newPage();
	await signIn(page, owner());
});

async function addSource(name: string, format: string, url: string, key = '') {
	await page.getByRole('button', { name: 'Add an Indexer' }).first().click();
	await page.getByLabel('Name', { exact: true }).fill(name);
	await page.getByLabel('Kind of feed').selectOption(format);
	await page.getByLabel('Address', { exact: true }).fill(url);
	if (key) await page.getByLabel('API key', { exact: true }).fill(key);
	await page.getByText('Reach the local network', { exact: true }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
}

test('a Source is added, tested, shows a wrong key in plain words, pauses and resumes', async () => {
	await page.goto('/settings/sources');
	await expect(page.getByRole('heading', { level: 1, name: 'Indexers' })).toBeVisible();

	await addSource('Lab Torznab', 'torznab', `${base}/api`, indexerKey);
	const row = page.getByTestId('source').filter({ hasText: 'Lab Torznab' });
	await expect(row.getByTestId('source-test')).toHaveText('Connected');
	await expect(row.getByTestId('source-state')).toHaveText('Working');
	await expect(row).not.toContainText(indexerKey);

	// A wrong key.
	await row.getByRole('button', { name: 'Change' }).click();
	await page.getByLabel('API key', { exact: true }).fill('not-the-right-key');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await row.getByRole('button', { name: 'Test' }).click();
	await expect(row.getByTestId('source-test')).toContainText('Key or password refused');

	// Back to the right key, then pause and resume.
	await row.getByRole('button', { name: 'Change' }).click();
	await page.getByLabel('API key', { exact: true }).fill(indexerKey);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await row.getByRole('button', { name: 'Pause' }).click();
	await expect(row.getByTestId('source-state')).toHaveText('Paused');
	await expect(row.getByTestId('source-text')).toContainText('Paused by you');
	await row.getByRole('button', { name: 'Resume' }).click();
	await expect(row.getByTestId('source-state')).toHaveText('Working');
});

test('the feed setting and its health warning use the same words from the language pack', async ({ page }) => {
	await signIn(page, owner());
	const words = {
		'health.groups.sources': 'Indexer',
		'server.migrate.sources': 'Quellen',
		'settings.sources.newest': 'RSS-Überwachung',
		'settings.sources.newestHint': 'HolyArrs prüft diesen Indexer regelmäßig auf neue Releases.',
		'health.check.feed': 'Bei keinem aktiven Indexer ist die {setting} aktiviert. Neue Releases werden daher nur über Suchanfragen gefunden. Aktiviere sie bei mindestens einem Indexer.',
		'settings.sources.auto': 'Automatische Suche',
		'health.check.auto': 'Kein aktiver Indexer nutzt die {setting}. Aktiviere sie bei mindestens einem Indexer.'
	};
	await page.route('**/api/v1/languages/de/pack', (route) => route.fulfill({ json: { keys: Object.keys(words), values: Object.values(words) } }));
	await page.route('**/api/v1/my/profile', (route) => route.fulfill({ json: { language: 'de', display_name: '' } }));
	await page.goto('/settings/sources');
	await page.getByRole('button', { name: 'Add an Indexer' }).first().click();
	await expect(page.getByRole('checkbox', { name: /RSS-Überwachung/ })).toHaveAccessibleName(/prüft diesen Indexer regelmäßig/);

	const feed = { key: 'sources:feed', kind: 'source', subject: 'Sources', state: 'warning', message: 'No turned-on Source watches its newest list, so new releases are found only by searches', since: new Date().toISOString() };
	// The newer server wording, under its newer subject.
	const auto = { ...feed, key: 'sources:auto', subject: 'Indexers', message: 'No enabled Indexer is used for automatic searches, so missing titles are never searched for on their own. Turn on Automatic searches for at least one enabled Indexer.' };
	await page.route('**/api/v1/health/checks', (route) => route.fulfill({ json: { checks: [feed, auto], worst: 'warning' } }));
	await page.goto('/settings/health');
	const rows = page.getByTestId('health-check').locator('.grow');
	// Like every other row: the heading, then the message on its own line.
	await expect(rows.nth(0).locator('b')).toHaveText('Indexer');
	await expect(rows.nth(0).locator('.muted')).toHaveText(words['health.check.feed'].replaceAll('{setting}', 'RSS-Überwachung'));
	await expect(rows.nth(0).locator('br')).toHaveCount(1);
	await expect(rows.nth(1).locator('.muted')).toHaveText(words['health.check.auto'].replaceAll('{setting}', 'Automatische Suche'));
});

test('an rss feed is read and its passkey stays hidden', async () => {
	await addSource('Lab feed', 'rss', `${base}/rss?passkey=hidden-lab-pk`);
	const row = page.getByTestId('source').filter({ hasText: 'Lab feed' });
	await expect(row.getByTestId('source-test')).toHaveText('Connected · 2 Releases');
	await expect(row).not.toContainText('hidden-lab-pk');
});

test('the health page shows state, last answer and calls over time', async () => {
	const row = page.getByTestId('source').filter({ hasText: 'Lab Torznab' });
	// Picks over 30 days sit in the row, the last pick and result in its hover.
	await expect(row.getByTestId('source-picked')).toHaveText('0');
	await expect(row.getByTestId('source-picked')).toHaveAttribute('title', /^0 picked in the last 30 days · last pick never · last result /);
	await page.setViewportSize({ width: 390, height: 844 });
	await expect(row.getByTestId('source-picked')).toBeInViewport();
	expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
	await page.setViewportSize({ width: 1280, height: 800 });
	await row.hover(); // the buttons show on hover (always on phones and on focus)
	await row.getByRole('link', { name: 'Health' }).click();
	await expect(page.getByRole('heading', { level: 1, name: 'Lab Torznab' })).toBeVisible();
	await expect(page.getByTestId('health-state')).toHaveText('Working');
	await expect(page.getByTestId('last-success')).not.toHaveText('Never');
	await expect(page.getByTestId('last-result')).toBeVisible();
	await expect(page.getByText('Nothing picked yet')).toBeVisible();
	// Every save tests the Source again: added, wrong key saved, Test pressed, right key saved.
	await expect(page.getByTestId('call')).toHaveCount(4);
	await expect(page.getByTestId('call').first()).toContainText('Answered');
	await expect(page.getByTestId('call').nth(1)).toContainText('Login refused');
	await page.getByRole('link', { name: 'Indexers' }).first().click();
	const row2 = page.getByTestId('source').filter({ hasText: 'Lab feed' });
	await row2.hover(); // buttons show on hover
	await row2.getByRole('button', { name: 'Remove Lab feed' }).click();
	await page.getByTestId('ask-yes').click();
	await expect(page.getByTestId('source').filter({ hasText: 'Lab feed' })).toHaveCount(0);
});

// Connect Jackett: the guided setup tests the address and key, brings
// the site in as a Source, checks it again, and disconnects (asked first);
// a Source behind a bot check points to it. Only the fake Jackett and the
// fake indexer on this machine answer.
test('Jackett is connected in one step, kept in step, and disconnected; a bot check points to it', async () => {
	test.setTimeout(90_000);
	const me = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const call = (method: string, path: string, data?: unknown) => page.request.fetch(`/api/v1${path}`, { method, data, headers: { 'X-CSRF-Token': me.csrf } });
	try {
		await page.goto('/settings/sources');
		const card = page.locator('#connect-bridge');
		await card.getByTestId('bridge-start').click();
		await card.getByLabel('Address').fill(`${base}/jackett`);
		await card.getByLabel('API key').fill('not-the-key');
		await card.getByTestId('bridge-test').click();
		await expect(card.getByTestId('bridge-result')).toContainText('Jackett turned down the key');
		await card.getByLabel('API key').fill(indexerKey);
		await card.getByTestId('bridge-test').click();
		await expect(card.getByTestId('bridge-result')).toContainText('Jackett · 1 indexer');
		await card.getByTestId('bridge-connect').click();
		await expect(page.getByText('1 Indexer added')).toBeVisible();
		const row = card.getByTestId('bridge');
		await expect(row).toContainText('1 Indexer');
		// The fake Jackett runs on this machine: its Sources may reach the local network, and each Source says so.
		const src = page.getByTestId('source').filter({ hasText: 'Lab Jackett Site' });
		await expect(src).toContainText('/jackett/api/v2.0/indexers/labsite/results/torznab/');
		await expect(src).toContainText('may reach the local network');
		await row.getByTestId('bridge-check').click();
		await expect(page.getByText('Already up to date')).toBeVisible();

		// A site behind a bot check says so, and points here.
		await addSource('Lab Guarded', 'torznab', `${base}/guarded/api`, indexerKey);
		const guarded = page.getByTestId('source').filter({ hasText: 'Lab Guarded' });
		await expect(guarded.getByTestId('source-test')).toContainText("Blocked by the site's bot check. Reach this site through Jackett or Prowlarr.");
		await expect(guarded.getByTestId('source-bridge-link')).toHaveAttribute('href', '#connect-bridge');

		await row.getByTestId('bridge-remove').click();
		const sheet = page.getByRole('dialog', { name: 'Unlink Jackett?' });
		await expect(sheet).toContainText('Remove its 1 Indexer');
		await sheet.getByRole('button', { name: 'Unlink', exact: true }).click();
		await expect(page.getByText('Jackett disconnected')).toBeVisible();
		await expect(card.getByTestId('bridge')).toHaveCount(0);
		await expect(page.getByTestId('source').filter({ hasText: 'Lab Jackett Site' })).toHaveCount(0);
	} finally {
		const bs = ((await (await call('GET', '/bridges')).json()) as { bridges: { id: number }[] }).bridges;
		for (const b of bs) await call('DELETE', `/bridges/${b.id}`);
		const list = ((await (await call('GET', '/sources')).json()) as { sources: { id: number; name: string }[] }).sources;
		for (const s of list.filter((x) => x.name === 'Lab Guarded' || x.name.startsWith('Lab Jackett Site'))) await call('DELETE', `/sources/${s.id}`);
	}
});

test('the Connect card fits a phone and passes the accessibility check', async () => {
	await page.goto('/settings/sources');
	const card = page.locator('#connect-bridge');
	await card.getByTestId('bridge-start').click();
	await card.getByText('Prowlarr', { exact: true }).click();
	// Opened at this machine's own address, which Prowlarr can't reach: the card offers the
	// machine's network address instead ("Prowlarr reaches HolyArrs at … Change"), or an empty
	// field when it has none. Never the loopback address.
	const line = card.getByText(/^Prowlarr reaches HolyArrs at/);
	const field = card.getByLabel('HolyArrs address');
	await expect(line.or(field)).toBeVisible();
	if (await field.isVisible()) await expect(field).toHaveValue('');
	else await expect(line).not.toContainText(/localhost|127\.0\.0\.1/);
	const AxeBuilder = (await import('@axe-core/playwright')).default;
	expect((await new AxeBuilder({ page }).include('#connect-bridge').analyze()).violations).toEqual([]);
	await page.setViewportSize({ width: 360, height: 760 });
	await expect(card.getByTestId('bridge-connect')).toBeVisible();
	// The switch's highlight takes its new size one frame after the window shrinks.
	await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
	await page.setViewportSize({ width: 1280, height: 720 });
});

// A Source tied to a Downloader that was later removed goes back to any
// Downloader, and its settings say so.
test('a Source whose chosen Downloader is gone says so and goes back to any', async () => {
	const me = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const call = (method: string, path: string, data?: unknown) => page.request.fetch(`/api/v1${path}`, { method, data, headers: { 'X-CSRF-Token': me.csrf } });
	const list = ((await (await call('GET', '/sources')).json()) as { sources: { id: number; name: string }[] }).sources;
	const src = list.find((x) => x.name === 'Lab Torznab');
	if (!src) throw new Error('Lab Torznab is missing');
	expect((await call('PUT', `/sources/${src.id}`, { name: 'Lab Torznab', downloader_id: 999999 })).ok()).toBe(true);

	await page.goto('/settings/sources');
	const row = page.getByTestId('source').filter({ hasText: 'Lab Torznab' });
	await row.hover();
	await row.getByRole('button', { name: 'Change' }).click();
	await expect(page.getByTestId('so-send-gone')).toContainText('The chosen downloader was removed');
	await expect(page.getByLabel('Send downloads to')).toHaveValue('0');
	// Read it back only once the save has answered (the row is visible before and after).
	const put = page.waitForResponse((r) => r.url().includes(`/api/v1/sources/${src.id}`) && r.request().method() === 'PUT');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	expect((await put).ok()).toBe(true);
	await expect(row).toBeVisible();
	const saved = ((await (await call('GET', '/sources')).json()) as { sources: { id: number; downloader_id: number }[] }).sources.find((x) => x.id === src.id);
	expect(saved?.downloader_id).toBe(0);
});

test('Try now clears a recovered Indexer from Settings, its row and its Health page', async () => {
	let up = false;
	const feed = createServer((_, res) => {
		res.writeHead(up ? 200 : 401, { 'Content-Type': 'application/xml' });
		res.end(up ? '<rss version="2.0"><channel><title>Lab</title></channel></rss>' : 'refused');
	});
	await new Promise<void>((resolve) => feed.listen(0, '127.0.0.1', resolve));
	const addr = feed.address();
	if (!addr || typeof addr === 'string') throw new Error('Missing feed port');
	const { csrf } = await (await page.request.get('/api/v1/auth/me')).json();
	const headers = { 'X-CSRF-Token': csrf };
	await page.goto('/settings/sources');
	await addSource('Retry feed', 'rss', `http://127.0.0.1:${addr.port}/rss`);
	const row = page.getByTestId('source').filter({ hasText: 'Retry feed' });
	const link = row.getByRole('link', { name: 'Retry feed' });
	await expect(row.getByTestId('source-test')).toBeVisible();
	const path = (await link.getAttribute('href'))!.replace('/settings/', '/api/v1/');
	try {
		// Put the failing feed on backoff and save the failed check.
		expect((await (await page.request.post(path + '/try', { headers })).json()).ok).toBe(false);
		expect((await page.request.post('/api/v1/health/checks/run?only=source', { headers })).ok()).toBe(true);
		await page.reload();
		// The Settings menu marks the page, and the page's own status says so.
		const nav = page.locator('aside').getByRole('link', { name: /^Indexers/ });
		await expect(nav).toHaveAccessibleName('Indexers, needs attention');
		await expect(page.getByTestId('page-status')).toContainText(/needs attention/i);
		await expect(page.getByTestId('source-warnings')).toContainText('The Source Retry feed is not answering');
		await expect(row.getByTestId('source-state')).not.toHaveText('Working');
		const reason = 'Key or password refused';
		await expect(row.getByTestId('source-text')).toContainText(reason);
		await expect(row.getByTestId('source-text')).not.toHaveClass(/sr-only/);
		await link.click();
		await expect(page.getByTestId('health-state')).toBeVisible();
		await expect(page.getByTestId('source-warnings')).toContainText('The Source Retry feed is not answering');
		await expect(page.getByTestId('source-text')).toContainText(reason);
		await expect(page.getByTestId('source-text')).toBeVisible();

		// A repeated failure keeps the last test result until a live recovery.
		const tried = page.getByTestId('source-tried');
		const failedCheck = page.waitForResponse((r) => r.url().endsWith('/health/checks/run?only=source'));
		await page.getByTestId('source-try').click();
		await expect(tried).toContainText('Not connected');
		expect((await failedCheck).ok()).toBe(true);
		const refresh = page.waitForResponse((r) => r.url().includes(path + '/stats?'));
		expect((await (await page.request.post(path + '/try', { headers })).json()).ok).toBe(false);
		await refresh;
		await expect(tried).toContainText('Not connected');
		up = true;
		expect((await (await page.request.post(path + '/try', { headers })).json()).ok).toBe(true);
		await expect(page.getByTestId('health-state')).toHaveText('Working');
		await expect(tried).toHaveCount(0);

		up = false;
		expect((await (await page.request.post(path + '/try', { headers })).json()).ok).toBe(false);
		await expect(page.getByTestId('source-try')).toBeVisible();
		up = true;
		const recheck = page.waitForResponse((r) => r.url().endsWith('/health/checks/run?only=source'));
		await page.getByTestId('source-try').click();
		expect((await recheck).ok()).toBe(true);
		await expect(page.getByTestId('health-state')).toHaveText('Working');
		await expect(page.getByTestId('page-status')).toHaveText('All set');
		await expect(tried).toContainText('Connected');
		await expect(page.getByTestId('source-warnings')).toHaveCount(0);
		await expect(nav).toHaveAccessibleName('Indexers');
		await nav.click();
		await expect(row.getByTestId('source-state')).toHaveText('Working');
		await expect(page.getByTestId('page-status')).toHaveText('All set');

		// The RSS feed still works when the only automatic search is turned off.
		const other = page.getByTestId('source').filter({ hasText: 'Lab Torznab' });
		await other.hover();
		await other.getByRole('button', { name: 'Pause' }).click();
		await expect(page.getByTestId('source-warnings')).toContainText('automatic search');
		await link.click();
		await expect(page.getByTestId('health-state')).toHaveText('Working');
		await expect(page.getByTestId('source-warnings')).toContainText('automatic search');
		await nav.click();
		await other.hover();
		await other.getByRole('button', { name: 'Resume' }).click();
		await expect(page.getByTestId('page-status')).toHaveText('All set');
	} finally {
		feed.close();
		await page.request.delete(path, { headers });
	}
});
