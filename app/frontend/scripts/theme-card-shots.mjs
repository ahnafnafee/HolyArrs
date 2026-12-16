// Takes the theme card pictures: the real Home page in every built-in theme, light and dark, saved as small webp halves in static/themes/cards/.
// Run against a throwaway test install (never a real library):
//   HA_URL=http://10.10.25.25:18729 HA_USER=... HA_PASS=... node scripts/theme-card-shots.mjs [--raw <folder>]
// The account's theme is put back to HA_RESTORE (default cyberpunk) with mode system at the end.
import { chromium } from '@playwright/test';
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const BASE = (process.env.HA_URL ?? '').replace(/\/$/, '');
const USER = process.env.HA_USER ?? '';
const PASS = process.env.HA_PASS ?? '';
if (!BASE || !USER || !PASS) throw new Error('set HA_URL, HA_USER and HA_PASS');
const RESTORE = process.env.HA_RESTORE ?? 'cyberpunk';
const THEMES = ['holyarrs'];
const rawAt = process.argv.indexOf('--raw');
const RAW = rawAt > 0 ? process.argv[rawAt + 1] : '';
const OUT = join(dirname(fileURLToPath(import.meta.url)), '..', 'static', 'themes', 'cards');

// The page is 1440x900; each half keeps the top-left 640x800 (sidebar, top bar, first rows) and is saved at 2x the card half (about 130x162 css px).
const VIEW = { width: 1440, height: 900 };
const CROP = { x: 0, y: 0, width: 640, height: 800 };
const SIZE = { width: 260, height: 325 };
const MAX_BYTES = 15_000;

const browser = await chromium.launch();
const ctx = await browser.newContext({ viewport: VIEW, deviceScaleFactor: 1, reducedMotion: 'no-preference' });
const page = await ctx.newPage();
await page.goto(BASE + '/signin');
const login = await page.request.post(BASE + '/api/v1/auth/login', { data: { name: USER, password: PASS } });
if (!login.ok()) throw new Error('sign-in failed: ' + login.status());
const csrf = (await (await page.request.get(BASE + '/api/v1/auth/me')).json()).csrf ?? '';
const setTheme = async (id, mode) => {
	const r = await page.request.put(BASE + '/api/v1/my/theme', { headers: { 'X-CSRF-Token': csrf }, data: { id, mine: 0, plugin: '', mode, accent: '', colour_blind: false } });
	if (!r.ok()) throw new Error(`theme ${id}/${mode}: ${r.status()}`);
};

mkdirSync(OUT, { recursive: true });
if (RAW) mkdirSync(RAW, { recursive: true });
try {
	for (const id of THEMES) {
		for (const mode of ['light', 'dark']) {
			await setTheme(id, mode);
			await page.emulateMedia({ colorScheme: mode });
			// Drop the kept copy so the page takes the account's pick.
			await page.evaluate(() => localStorage.clear()).catch(() => {});
			await page.goto(BASE + '/', { waitUntil: 'networkidle' });
			await page.evaluate(() => document.fonts.ready);
			// Fade-ins settle, pictures load, and fish/snow/rain get into the middle of the scene.
			await page.waitForTimeout(6000);
			const png = await page.screenshot({ clip: CROP });
			if (RAW) writeFileSync(join(RAW, `${id}-${mode}.png`), await page.screenshot());
			const file = await shrink(png);
			writeFileSync(join(OUT, `${id}-${mode}.webp`), file);
			console.log(`${id}-${mode}.webp ${file.length} B`);
		}
	}
} finally {
	await setTheme(RESTORE, 'system').catch((e) => console.error('restore failed', e));
	await browser.close();
}

// Scales and encodes in the browser (Chromium writes webp), stepping the quality down until it fits.
async function shrink(png) {
	const p = await ctx.newPage();
	const b64 = await p.evaluate(async ({ src, size, max }) => {
		const img = new Image();
		img.src = src;
		await img.decode();
		const c = document.createElement('canvas');
		c.width = size.width;
		c.height = size.height;
		const g = c.getContext('2d');
		g.imageSmoothingQuality = 'high';
		g.drawImage(img, 0, 0, size.width, size.height);
		let out = '';
		for (let q = 0.8; q >= 0.3; q -= 0.05) {
			out = c.toDataURL('image/webp', q);
			if ((out.length - 23) * 0.75 <= max) break;
		}
		return out.split(',')[1];
	}, { src: 'data:image/png;base64,' + png.toString('base64'), size: SIZE, max: MAX_BYTES });
	await p.close();
	return Buffer.from(b64, 'base64');
}
