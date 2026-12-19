// A person's own background, logo decoration, particles and fonts for a theme ("custom" in the theme file).
// Files live in this browser's IndexedDB (never localStorage); the theme keeps only "idb:<id>" keys and the settings.
// Media is always drawn as a picture, video or CSS background, never inlined, so an SVG cannot run anything.

import { t } from '#lib/core/i18n/i18n.svelte.ts';

export type BgSpec = { type: 'none' | 'picture' | 'video'; file?: string; wash: number; fit: 'cover' | 'contain'; pos: string; blur: number; drift: boolean };
export type LogoSpec = { on: boolean; file?: string; size: number; x: number; y: number; rot: number; sidebar: boolean; loading: boolean; tab: boolean };
export type PartSpec = { on: boolean; files: string[]; shape: string; char: string; move: 'fall' | 'rise' | 'drift' | 'float' | 'twinkle'; min: number; max: number; speed: number; spin: boolean; opacity: number; tint: 'accent' | 'text' | 'custom' | 'none'; colour: string };
export type FontSpec = { display?: { file: string; name: string }; ui?: { file: string; name: string }; ok?: boolean };
export type Custom = { bg?: Partial<Record<'light' | 'dark', BgSpec>>; logo?: LogoSpec; particles?: PartSpec; fonts?: FontSpec };

export const LIMITS = { image: 5 * 1024 * 1024, video: 20 * 1024 * 1024, logo: 1024 * 1024, sprite: 256 * 1024, font: 2 * 1024 * 1024 };
export const newBg = (): BgSpec => ({ type: 'none', wash: 40, fit: 'cover', pos: '50% 50%', blur: 0, drift: false });
export const newLogo = (): LogoSpec => ({ on: true, size: 100, x: 62, y: -30, rot: 0, sidebar: true, loading: true, tab: false });
export const newParts = (): PartSpec => ({ on: true, files: [], shape: 'star', char: '', move: 'fall', min: 6, max: 14, speed: 1, spin: true, opacity: 80, tint: 'accent', colour: '#ffffff' });

const DB = 'holyarrs-mock-theme-media';
let dbp: Promise<IDBDatabase> | null = null;
function db(): Promise<IDBDatabase> {
	dbp ??= new Promise((res, rej) => {
		const r = indexedDB.open(DB, 1);
		r.onupgradeneeded = () => r.result.createObjectStore('files');
		r.onsuccess = () => res(r.result);
		r.onerror = () => rej(r.error);
	});
	return dbp;
}

/** Object URLs for stored files, by key; reading it inside a $derived or $effect re-runs once a file has loaded. */
export const media = $state<Record<string, string>>({});
const loading = new Set<string>();

export async function putFile(f: Blob): Promise<string> {
	const key = `idb:${Date.now().toString(36)}${Math.random().toString(36).slice(2, 7)}`;
	const d = await db();
	await new Promise<void>((res, rej) => {
		const tx = d.transaction('files', 'readwrite');
		tx.objectStore('files').put(f, key);
		tx.oncomplete = () => res();
		tx.onerror = () => rej(tx.error);
	});
	media[key] = URL.createObjectURL(f);
	return key;
}

/** Deletes stored files no theme uses any more; a browser without storage has nothing to delete. */
export async function dropFiles(keys: string[]): Promise<void> {
	if (!keys.length || typeof indexedDB === 'undefined') return;
	try {
		const d = await db();
		const tx = d.transaction('files', 'readwrite');
		for (const k of keys) {
			tx.objectStore('files').delete(k);
			if (media[k]) URL.revokeObjectURL(media[k]);
			delete media[k];
		}
	} catch {
		/* storage off or blocked: the files stay, nothing else breaks */
	}
}

/** The URL for a stored file ('' until it has loaded). */
export function mediaUrl(key: string | undefined): string {
	if (!key || !key.startsWith('idb:')) return '';
	const u = media[key];
	if (u) return u;
	if (typeof indexedDB !== 'undefined' && !loading.has(key)) {
		loading.add(key);
		db()
			.then((d) => new Promise<Blob | undefined>((res) => {
				const r = d.transaction('files').objectStore('files').get(key);
				r.onsuccess = () => res(r.result as Blob | undefined);
				r.onerror = () => res(undefined);
			}))
			.then((b) => { if (b) media[key] = URL.createObjectURL(b); });
	}
	return '';
}

/** Checks a picked file against the allowed types and size. */
export function fileOK(f: File, kind: 'image' | 'video' | 'logo' | 'sprite' | 'font'): string {
	const ext = f.name.split('.').pop()?.toLowerCase() ?? '';
	const types: Record<string, string[]> = { image: ['jpg', 'jpeg', 'png', 'webp', 'avif'], video: ['mp4', 'webm'], logo: ['png', 'webp', 'svg'], sprite: ['png', 'webp', 'svg'], font: ['woff2', 'woff', 'ttf', 'otf'] };
	if (!types[kind].includes(ext)) return t('accounts.theme.file.use', { types: types[kind].join(', ').toUpperCase() });
	if (f.size > LIMITS[kind]) return t('accounts.theme.file.tooBig', { max: LIMITS[kind] >= 1024 * 1024 ? `${LIMITS[kind] / 1024 / 1024} MB` : `${LIMITS[kind] / 1024} KB` });
	return '';
}

// Own fonts: loaded once through the FontFace API under their own family name; a font that fails leaves the theme font in place.
const fonts = $state<Record<string, 'ok' | 'fail' | 'wait'>>({});
export const fontFamily = (key: string) => `own-${key.slice(4)}`;
export function fontState(key: string | undefined): 'ok' | 'fail' | 'wait' | '' {
	if (!key) return '';
	if (!fonts[key]) {
		fonts[key] = 'wait';
		const go = (u: string) => {
			const ff = new FontFace(fontFamily(key), `url(${u})`);
			ff.load().then((f) => { document.fonts.add(f); fonts[key] = 'ok'; }).catch(() => (fonts[key] = 'fail'));
		};
		const u = mediaUrl(key);
		if (u) go(u);
		else {
			let n = 0;
			const iv = setInterval(() => {
				const v = media[key];
				if (v || ++n > 40) { clearInterval(iv); if (v) go(v); else fonts[key] = 'fail'; }
			}, 100);
		}
	}
	return fonts[key];
}

/** CSS values for the logo decoration and own fonts (theme-apply.ts paint adds them, so cards and the page both get them). */
export function customVars(c: Custom | undefined, fallbackTitle: string, fallbackUi: string): Record<string, string> {
	const out: Record<string, string> = {};
	const l = c?.logo;
	const lu = mediaUrl(l?.file);
	if (l?.on && lu) {
		out['--logo-deco'] = `url("${lu}")`;
		out['--logo-deco-size'] = `${l.size}%`;
		out['--logo-deco-x'] = `${l.x}%`;
		out['--logo-deco-y'] = `${l.y}%`;
		out['--logo-deco-rot'] = `${l.rot}deg`;
		out['--logo-deco-sidebar'] = l.sidebar ? 'block' : 'none';
		out['--logo-deco-loading'] = l.loading ? 'block' : 'none';
	}
	const d = c?.fonts?.ok ? c.fonts.display : undefined, u = c?.fonts?.ok ? c.fonts.ui : undefined;
	if (d && fontState(d.file) === 'ok') out['--font-title'] = `'${fontFamily(d.file)}', ${fallbackTitle}`;
	if (u && fontState(u.file) === 'ok') out['--font-ui'] = `'${fontFamily(u.file)}', ${fallbackUi}`;
	return out;
}

/** The browser tab icon with the decoration drawn on, when the theme asks for it. */
let lastIcon = '';
export function tabIcon(c: Custom | undefined) {
	if (typeof document === 'undefined') return;
	const link = document.querySelector<HTMLLinkElement>('link[rel~="icon"]');
	if (!link) return;
	link.dataset.base ??= link.href;
	const l = c?.logo, lu = mediaUrl(l?.file);
	const want = l?.on && l.tab && lu ? `${lu}|${l.size}|${l.x}|${l.y}|${l.rot}` : '';
	if (want === lastIcon) return;
	lastIcon = want;
	if (!want || !l) { link.href = link.dataset.base; return; }
	const cv = document.createElement('canvas');
	cv.width = cv.height = 64;
	const g = cv.getContext('2d')!;
	const base = new Image(), deco = new Image();
	let n = 0;
	const done = () => {
		if (++n < 2) return;
		g.drawImage(base, 8, 8, 48, 48);
		const s = 48 * l.size / 100;
		g.save();
		g.translate(8 + 48 * l.x / 100 + s / 2 - 24 * 0, 8 + 48 * l.y / 100 + s / 2);
		g.rotate(l.rot * Math.PI / 180);
		g.drawImage(deco, -s / 2, -s / 2, s, s);
		g.restore();
		link.href = cv.toDataURL('image/png');
	};
	base.onload = deco.onload = done;
	base.onerror = deco.onerror = done;
	base.src = link.dataset.base;
	deco.src = lu;
}

/** The size of a stored file in bytes (0 when missing), for the share window's file list. */
export async function fileSize(key: string | undefined): Promise<number> {
	if (!key || !key.startsWith('idb:') || typeof indexedDB === 'undefined') return 0;
	const d = await db();
	return new Promise((res) => {
		const r = d.transaction('files').objectStore('files').get(key);
		r.onsuccess = () => res((r.result as Blob | undefined)?.size ?? 0);
		r.onerror = () => res(0);
	});
}
