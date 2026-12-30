import { expect, test } from '@playwright/test';
import { noSidewaysScroll, owner, signIn } from '../helpers/helpers.ts';

test('phone: bottom menu, one column, no sideways scroll on any page', async ({ page }) => {
	await signIn(page, owner());
	const tabs = page.locator('nav.tabbar');
	await expect(tabs).toBeVisible();
	await expect(page.locator('aside.ui-sidebar')).toBeHidden();

	const urls = ['/', '/library', '/library/1', '/search', '/downloads', '/calendar', '/settings'];
	for (const url of urls) {
		await page.goto(url);
		await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
		await noSidewaysScroll(page);
	}
	for (const url of [
		'/settings/library-folders',
		'/settings/naming',
		'/library/rename',
		'/library/import',
		'/settings/sources',
		'/settings/downloaders',
		'/settings/tmdb',
		'/settings/backups',
		'/settings/sign-in',
		'/settings/account',
		'/settings/users',
		'/settings/music',
		'/settings/requests',
		'/settings/alerts',
		'/account',
		'/requests',
		'/settings/this-app',
		'/settings/appearance'
	]) {
		await page.goto(url);
		await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
		await noSidewaysScroll(page);
	}

	// Downloads lives in the Manage sheet behind the last tab.
	await tabs.getByRole('button', { name: /^Manage/ }).click();
	await page.getByRole('dialog', { name: 'Manage' }).getByRole('link', { name: 'Downloads', exact: true }).click();
	await expect(page).toHaveURL(/\/downloads$/);
	await expect(tabs.getByRole('button', { name: /^Manage/ })).toHaveClass(/active/);
	await tabs.getByRole('button', { name: /^Manage/ }).click();
	await expect(page.getByRole('dialog', { name: 'Manage' }).getByRole('link', { name: 'Downloads', exact: true })).toHaveAttribute('aria-current', 'page');
});

test('phone: What\'s new rows fit and read at 360 and 390', async ({ page }) => {
	await signIn(page, owner());
	for (const width of [360, 390]) {
		await page.setViewportSize({ width, height: 800 });
		await page.goto('/health?tab=updates');
		const box = page.getByTestId('whats-new');
		await expect(box).toBeVisible();
		await expect(box.getByRole('heading', { name: /^What's new/ })).toBeVisible();
		await noSidewaysScroll(page);
		// Each row head stays inside the screen, and its version is real, readable text.
		const rows = await box.locator('li.rel .rh').evaluateAll((els, w) =>
			els.map((el) => {
				const r = el.getBoundingClientRect();
				const v = el.querySelector('.rv');
				const vr = v?.getBoundingClientRect();
				return {
					inside: r.left >= -1 && r.right <= w + 1,
					text: (v?.textContent ?? '').trim(),
					size: v ? parseFloat(getComputedStyle(v).fontSize) : 0,
					seen: !!vr && vr.width > 0 && vr.right <= w + 1
				};
			}), width);
		for (const row of rows) {
			expect(row.inside, `row sticks out at ${width}px`).toBe(true);
			expect(row.text.length, `empty version at ${width}px`).toBeGreaterThan(0);
			expect(row.size, `version text too small at ${width}px`).toBeGreaterThanOrEqual(12);
			expect(row.seen, `version cut off at ${width}px`).toBe(true);
		}
	}
});

test('phone: the sort buttons over the Add-ons tables are big enough to tap', async ({ page }) => {
	await signIn(page, owner());
	await page.setViewportSize({ width: 390, height: 800 });
	for (const [url, heads] of [
		['/add-ons/indexers', '.cols.head button'],
		['/add-ons/languages', '.cols.head button.sorter']
	] as const) {
		await page.goto(url);
		const buttons = page.locator(heads);
		await expect(buttons.first()).toBeVisible();
		// Height from the box; width from what a tap 21px either side of the centre reaches (a narrow label gets a wider hit area).
		const sizes = await buttons.evaluateAll((els) =>
			els.filter((e) => (e as HTMLElement).offsetParent).map((e) => {
				const b = e.getBoundingClientRect();
				const hits = [-21, 21].every((dx) => e.contains(document.elementFromPoint(b.left + b.width / 2 + dx, b.top + b.height / 2)));
				return { n: (e.textContent ?? '').trim(), h: b.height, hits };
			})
		);
		expect(sizes.length, `${url} shows no sort buttons`).toBeGreaterThan(0);
		for (const s of sizes) {
			expect(s.h, `${url}: sort button "${s.n}" is ${Math.round(s.h)}px tall`).toBeGreaterThanOrEqual(44);
			expect(s.hits, `${url}: sort button "${s.n}" is under 44px wide to a finger`).toBe(true);
		}
	}
});

// A short phone screen: the details sheet of a blocked import must leave room to read why and what to do.
test('phone: a blocked import shows its reason in a readable part of the details sheet', async ({ page }) => {
	await signIn(page, owner());
	const why = 'The file is a sample, not the movie: 48 MB for a 2 hour runtime';
	const row = { id: 990001, phase: 'import_refused', state: 'completed', label: 'Completed', text: '', progress: 1, speed: 0, active: false, name: 'Quiet.Meridian.2024.1080p.WEB-DL.x264-GROUP', title: 'Quiet Meridian', year: 2024, version: 'Main', kind: 'movie', downloader: 'qBittorrent', downloader_kind: 'qbittorrent', protocol: 'torrent', size: 48_000_000, finished_at: '2026-12-17T10:00:00Z', updated_at: '2026-12-17T10:05:00Z', can_act: true, can_import: true, refused_why: why, import_folder: '/downloads/complete/Quiet.Meridian.2024' };
	await page.route('**/api/v1/downloads/view**', async (route) => {
		const res = await route.fetch();
		const body = await res.json();
		await route.fulfill({ response: res, json: { ...body, downloads: [row, { ...row, id: 990002, title: 'Quiet Harbour', name: 'Quiet.Harbour.2023.1080p.WEB-DL.x264-GROUP', year: 2023, import_folder: '/downloads/complete/Quiet.Harbour.2023' }] } });
	});
	for (const [width, height] of [[360, 640], [390, 700]] as const) {
		await page.setViewportSize({ width, height });
		await page.goto('/downloads');
		const line = page.locator('[data-testid="dl-table-row"]').filter({ hasText: 'Quiet Meridian' }).getByTestId('dl-line');
		await line.click();
		const sheet = page.getByTestId('dl-pane');
		const reason = sheet.getByTestId('dl-panel').getByText(why).first();
		await expect(reason).toBeAttached();
		await page.waitForTimeout(400);
		await page.screenshot({ path: test.info().outputPath(`blocked-sheet-${width}x${height}.png`) });
		// The part of the sheet that scrolls to the reason, and how tall it is on screen.
		const room = await reason.evaluate((el) => {
			let p = el.parentElement;
			while (p && !(['auto', 'scroll'].includes(getComputedStyle(p).overflowY) && p.scrollHeight > p.clientHeight)) p = p.parentElement;
			return p ? Math.round(p.clientHeight) : -1;
		});
		expect(room, `the details scroll in ${room}px at ${width}x${height}`).toBeGreaterThanOrEqual(200);
		await reason.scrollIntoViewIfNeeded();
		await expect(reason).toBeInViewport();
		await page.screenshot({ path: test.info().outputPath(`blocked-sheet-${width}x${height}-reason.png`) });
		// Scrolled down, the grab bar is still there to close the sheet.
		const grab = sheet.getByTestId('dl-pane-grab');
		await sheet.evaluate((el) => (el.scrollTop = el.scrollHeight));
		expect(await sheet.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);
		await expect(grab).toBeInViewport();
		const byHand = sheet.getByTestId('dl-import-by-hand');
		await byHand.scrollIntoViewIfNeeded();
		await expect(byHand).toBeInViewport();
		await sheet.evaluate((el) => (el.scrollTop = el.scrollHeight));
		expect(await sheet.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);
		// Another download opens at the top of its details, not where the last one was left.
		await page.locator('[data-testid="dl-table-row"]').filter({ hasText: 'Quiet Harbour' }).getByTestId('dl-line').click();
		await expect(sheet).toContainText('Quiet Harbour');
		await expect.poll(() => sheet.evaluate((el) => el.scrollTop)).toBe(0);
		await grab.click();
		await expect(sheet).toHaveCount(0);
		await noSidewaysScroll(page);
	}
});
