// The theme engine: the optional blocks (backdrop, surface, decor, particles, displayFont, edge, sound, overrides) are data only,
// cleaned like the server does; every look comes from its JSON (the theme packs' copies are in test-themes/); and no code or CSS keys off a theme id or uses a particle
// kind to mean a theme.
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { BUILT_IN, BUILT_IN_IDS, assetOK, assetUrl, checkTheme, hasFish, hasHat, keepFiles, type ThemeFile } from './theme-file.ts';
import { paint } from './theme-apply.ts';

// Retro, Matrix, Glass, Christmas and Ocean are theme packs now; their theme files are kept here as test copies.
const PACKS = import.meta.glob<ThemeFile>('./test-themes/*.json', { eager: true, import: 'default' });
const byId = (id: string) => BUILT_IN.find((t) => t.id === id) ?? PACKS[`./test-themes/${id}.json`];
const base = () => JSON.parse(JSON.stringify(byId('holyarrs'))) as ThemeFile & Record<string, unknown>;

describe('engine blocks', () => {
	it('keeps good values, drops bad ones and clamps numbers', () => {
		const raw = {
			...base(),
			id: 'mine',
			surface: { bar: 400, sidebar: -3, veil: 'sometimes', shadow: 'red; x', sheen: 9, floatingBars: 'yes', extra: 1 },
			backdrop: {
				dark: { image: 'bg/dark.webp', video: '../up.mp4', card: 'a/b/c.webp', phoneImage: 'x.exe', anchor: '50% 50%', wash: 40 },
				light: { image: 'https://evil.example/x.webp', video: 'light.webm' }
			},
			particles: { sprites: 'fish/', pace: 9, drawMode: 'dark' },
			displayFont: { file: 'fonts/x.woff2', family: 'My <Font>', widthEm: 0.55 },
			sound: { ambient: 'rain.mp3', volume: 0.5 },
			overrides: { light: { surface: { sheen: 50 }, backdrop: { image: 'x.webp' } }, sepia: { surface: { bar: 1 } } }
		};
		const c = checkTheme(raw);
		expect(c.ok).toBe(true);
		if (!c.ok) return;
		const t = c.theme;
		expect(t.surface).toEqual({ bar: 100, sidebar: 0, sheen: 9 });
		expect(t.backdrop).toEqual({ dark: { image: 'bg/dark.webp', anchor: '50% 50%', wash: 40 }, light: { video: 'light.webm' } });
		expect(t.particles).toEqual({ sprites: 'fish/', pace: 3, drawMode: 'dark' });
		expect(t.displayFont).toEqual({ file: 'fonts/x.woff2', family: 'My Font', widthEm: 0.55 });
		expect(t.sound).toEqual({ volume: 0.5 });
		// Only the overridable blocks, only light and dark.
		expect(t.overrides).toEqual({ light: { surface: { sheen: 50 } } });
		expect(JSON.stringify(t)).not.toContain('evil');
	});

	it('takes asset paths only inside the theme, of the kind asked for', () => {
		expect(assetOK('dark.webp', 'image')).toBe(true);
		expect(assetOK('fish/clownfish.webp', 'image')).toBe(true);
		expect(assetOK('dark.mp4', 'image')).toBe(false);
		for (const bad of ['../dark.webp', '/dark.webp', 'a/b/dark.webp', 'Dark.webp', 'dark.webp?x', 'dark.svg', '']) expect(assetOK(bad, 'image'), bad).toBe(false);
		expect(assetUrl({ id: 'holyarrs', version: '1' }, 'dark.webp')).toBe('/themes/holyarrs/dark.webp');
		expect(assetUrl({ id: 'ocean', version: '1' }, 'fish/')).toBe('/api/v1/public/theme-assets/ocean/1/assets/fish/');
		expect(assetUrl({ id: 'sakura', version: '2' }, 'dark.webp')).toBe('/api/v1/public/theme-assets/sakura/2/assets/dark.webp');
	});

	it('every built-in passes its own check unchanged and fits the size cap', () => {
		for (const t of BUILT_IN) {
			const c = checkTheme(JSON.stringify(t));
			expect(c.ok && c.nudged.length === 0, t.id).toBe(true);
			if (c.ok) for (const k of ['surface', 'decor', 'particles', 'backdrop', 'displayFont', 'edge', 'overrides'] as const) expect(c.theme[k], `${t.id} ${k}`).toEqual(t[k]);
		}
	});
});

describe('theme looks come from their JSON', () => {
	it('Glass: lit glass and floating bars, per-mode sheen and orb mix', () => {
		const p = paint(byId('glass'));
		expect(p.flags).toMatchObject({ glassLit: '', floatingBars: '', frosted: '' });
		expect(p.vars.dark!['--glass-sheen']).toBe('rgb(255 255 255 / 9%)');
		expect(p.vars.light!['--glass-sheen']).toBe('rgb(255 255 255 / 50%)');
		expect(p.vars.dark!['--glass-bar']).toBe('rgb(14 18 44 / 45%)');
		expect(p.vars.light!['--glass-bar']).toBe('rgb(255 255 255 / 42%)');
		expect(p.vars.light!['--orb-mix']).toBe('40%');
		expect(p.vars.dark!['--orb-mix']).toBe('34%');
		// Frosted cards are never veiled, with no special case for the orbs.
		expect(p.vars.dark!['--surface-1']).not.toContain('--card-veil');
	});

	it('Ocean and Christmas: lighter bars; Ocean fish from the shared folder', () => {
		for (const id of ['ocean', 'christmas']) {
			const p = paint(byId(id));
			expect(p.vars.dark!['--glass-bar-mix']).toBe('40%');
			expect(p.vars.light!['--glass-sidebar-mix']).toBe('38%');
		}
		// The Ocean pack brings its own fish, served from the installed pack.
		expect(paint(byId('ocean')).vars.dark!['--particles-sprites']).toContain('/api/v1/public/theme-assets/ocean/');
	});

	it('the Santa hat and the fish show only when the theme brings the pictures', () => {
		const pack = paint(byId('christmas'));
		expect(pack.flags.logo).toBe('santa-hat');
		expect(pack.vars.dark!['--logo-hat']).toBe('url("/api/v1/public/theme-assets/christmas/1.0.0/assets/hat.webp")');
		expect(pack.vars.light!['--logo-hat-still']).toBe('url("/api/v1/public/theme-assets/christmas/1.0.0/assets/hat-still.webp")');
		// Saved before themes brought their own pictures: loads, asks for nothing.
		const old = JSON.parse(JSON.stringify(byId('christmas'))) as ThemeFile;
		delete old.decor;
		old.effects.particles = 'aquarium';
		const c = checkTheme(old);
		expect(c.ok && c.theme.effects.logo).toBe('santa-hat');
		if (!c.ok) return;
		const p = paint(c.theme);
		expect(p.flags.logo).toBeUndefined();
		expect(p.flags.particles).toBe('aquarium');
		for (const k of ['--logo-hat', '--logo-hat-still', '--particles-sprites']) expect(p.vars.dark![k]).toBeUndefined();
		expect([hasHat(c.theme), hasFish(c.theme)]).toEqual([false, false]);
		expect([hasHat(byId('christmas')), hasFish(byId('ocean'))]).toEqual([true, true]);
	});

	it('a copy still finds the pack files, through export and import', () => {
		const copy = JSON.parse(JSON.stringify(byId('christmas'))) as ThemeFile;
		keepFiles(copy);
		copy.id = 'christmas-2-abc';
		const c = checkTheme(JSON.stringify(copy));
		expect(c.ok && c.theme.from).toBe('christmas');
		if (!c.ok) return;
		expect(paint(c.theme).vars.dark!['--logo-hat']).toBe('url("/api/v1/public/theme-assets/christmas/current/assets/hat.webp")');
		const plain = base();
		keepFiles(plain);
		expect(plain.from).toBeUndefined();
	});

	it('sheets and glass panels take the theme surface; the HolyArrs palette keeps its own grey', () => {
		for (const id of ['christmas', 'ocean']) {
			const p = paint(byId(id));
			for (const m of ['light', 'dark'] as const) {
				expect(p.vars[m]!['--theme-sheet-a']).toBe('var(--surface-1)');
				expect(p.vars[m]!['--theme-float']).toMatch(/^#|^rgb/);
				expect(p.vars[m]!['--theme-glass-a']).toContain('72%');
			}
		}
		const own = paint({ ...base(), id: 'mine' } as ThemeFile);
		const def = paint(byId('holyarrs'));
		for (const p of [own, def]) for (const m of ['light', 'dark'] as const) expect(Object.keys(p.vars[m]!).filter((k) => k.startsWith('--theme-'))).toEqual([]);
	});

	it('Matrix: tinted picks, accent tiles, shelf halo and fitted display words', () => {
		const p = paint(byId('matrix'));
		expect(p.flags).toMatchObject({ pickedStyle: 'tint', iconTiles: 'accent', shelfHalo: '', displayFit: '' });
		expect(p.vars.dark).toMatchObject({ '--display-width-em': '0.55', '--display-min': '17px', '--display-max': '34px', '--display-rail': '32px', '--display-weight': '400' });
	});

	it('Retro: classic edges in dark from its overrides', () => {
		const p = paint(byId('retro'));
		expect(p.vars.dark).toMatchObject({ '--edge-ink': '#747c82', '--hard-shadow': '#080a0c' });
		expect(p.vars.light!['--edge-ink']).toBeUndefined();
	});

	it('the default look writes no values, without looking at the id', () => {
		expect(paint(byId('holyarrs')).vars.dark).toEqual({});
		const renamed = { ...byId('holyarrs'), name: 'Mine' };
		expect(Object.keys(paint(renamed).vars.dark!).length).toBeGreaterThan(0);
	});
});

// The guard: themes are data. No CSS or code may pick a theme by id or use a particle kind to stand for a theme.
describe('no theme special cases in code', () => {
	const src = join(__dirname, '..', '..');
	const files: string[] = [];
	const walk = (d: string) => {
		for (const n of readdirSync(d)) {
			const p = join(d, n);
			if (statSync(p).isDirectory()) {
				if (n !== 'i18n' && n !== 'node_modules') walk(p);
			} else if (/\.(ts|svelte|css|html)$/.test(n) && !/\.test\.ts$/.test(n)) files.push(p);
		}
	};
	walk(src);
	const ids = [...BUILT_IN_IDS, ...Object.values(PACKS).map((t) => t.id)].join('|');
	const rules: [string, RegExp][] = [
		['page switch on a particle kind', /data-particles=['"]?[a-z]/],
		['backdrop picked by folder', /data-folder/],
		['theme id compared in code', new RegExp(`\\.id\\s*[!=]==?\\s*['"](${ids})['"]|['"](${ids})['"]\\s*[!=]==?\\s*[\\w.]*\\.id\\b`)],
		['theme files addressed by theme', new RegExp(`/themes/(${ids})/`)],
		['dataset particles compared to a kind', /dataset\.particles\s*[!=]==?\s*['"]/]
	];
	it('finds none', () => {
		const hits: string[] = [];
		for (const f of files) {
			const lines = readFileSync(f, 'utf8').split('\n');
			lines.forEach((line, i) => {
				for (const [what, re] of rules) if (re.test(line)) hits.push(`${f.slice(src.length)}:${i + 1} ${what}: ${line.trim().slice(0, 120)}`);
			});
		}
		expect(hits).toEqual([]);
	});
	it('catches one', () => {
		expect(rules.some(([, re]) => re.test(":root[data-particles='code'] .tile {}"))).toBe(true);
		expect(rules.some(([, re]) => re.test("if (t.id === 'glass') x()"))).toBe(true);
		expect(rules.some(([, re]) => re.test("url('/themes/ocean/dark.webp')"))).toBe(true);
	});
});

describe('an imported theme that shares a built-in id', () => {
	beforeEach(() => {
		const store: Record<string, string> = {};
		const root = { dataset: {} as Record<string, string>, style: Object.assign([] as string[], { setProperty: () => {}, removeProperty: () => {} }), ownerDocument: { querySelector: () => null } };
		vi.stubGlobal('document', { documentElement: root, addEventListener: () => {} });
		vi.stubGlobal('localStorage', { getItem: (k: string) => store[k] ?? null, setItem: (k: string, v: string) => (store[k] = v), removeItem: (k: string) => delete store[k] });
		vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener: () => {} }));
		vi.resetModules();
	});
	afterEach(() => vi.unstubAllGlobals());

	const imported = (): ThemeFile => {
		const t = JSON.parse(JSON.stringify(byId('holyarrs'))) as ThemeFile;
		t.light!.accent = '#123456';
		t.dark!.accent = '#abcdef';
		return t;
	};

	it('shows as itself with both modes, and the built-in stays itself', async () => {
		const s = await import('./theme.svelte.ts');
		const own = imported();
		s.setThemePick({ id: 'holyarrs', mine: 4, file: own });
		expect(s.activeTheme().dark?.accent).toBe('#abcdef');
		expect(s.activeTheme().light?.accent).toBe('#123456');
		s.setThemePick({ id: 'holyarrs', mine: 0 });
		expect(s.activeTheme()).toEqual(byId('holyarrs'));
		expect(s.activeTheme().dark).toBeTruthy();
		// A light-only own theme named like the built-in never takes the built-in's dark mode away.
		const lightOnly = { ...imported(), dark: undefined };
		s.setThemePick({ id: 'holyarrs', mine: 9, file: lightOnly });
		expect(s.activeTheme().dark).toBeUndefined();
		s.setThemePick({ id: 'holyarrs', mine: 0 });
		expect(s.activeTheme().dark).toBeTruthy();
	});

	it('keeps its file for the next load even with a built-in id', async () => {
		const s = await import('./theme.svelte.ts');
		s.setThemePick({ id: 'holyarrs', mine: 4, file: imported() });
		vi.resetModules();
		const again = await import('./theme.svelte.ts');
		expect(again.activeTheme().dark?.accent).toBe('#abcdef');
	});
});

describe('a removed own theme leaves no copy behind', () => {
	let store: Record<string, string>;
	beforeEach(() => {
		store = {};
		const root = { dataset: {} as Record<string, string>, style: Object.assign([] as string[], { setProperty: () => {}, removeProperty: () => {} }), ownerDocument: { querySelector: () => null } };
		vi.stubGlobal('document', { documentElement: root, addEventListener: () => {} });
		vi.stubGlobal('localStorage', { getItem: (k: string) => store[k] ?? null, setItem: (k: string, v: string) => (store[k] = v), removeItem: (k: string) => delete store[k] });
		vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener: () => {} }));
		vi.resetModules();
	});
	afterEach(() => {
		vi.unstubAllGlobals();
		vi.restoreAllMocks();
	});

	const file = (id: string, accent: string): ThemeFile => {
		const t = JSON.parse(JSON.stringify(byId('holyarrs'))) as ThemeFile;
		t.id = id;
		t.name = id;
		t.dark!.accent = accent;
		return t;
	};
	const serve = async (themes: { id: number; theme: ThemeFile }[]) => {
		const { api } = await import('#lib/core/api.ts');
		vi.spyOn(api, 'get').mockResolvedValue({ themes, max: 50 });
		vi.spyOn(api, 'del').mockResolvedValue(undefined);
	};

	it('drops the changes with the theme it removes', async () => {
		const s = await import('./theme.svelte.ts');
		const o = await import('./theme-overrides.svelte.ts');
		await serve([]);
		o.setOverride('mine:1', file('red', '#ff0000'));
		await s.dropOwnTheme(1);
		expect(o.overrides['mine:1']).toBeUndefined();
		expect(store['holyarrs.theme-overrides']).toBe('{}');
	});

	it('never puts an older theme on a new one that got its number', async () => {
		const s = await import('./theme.svelte.ts');
		const o = await import('./theme-overrides.svelte.ts');
		o.setOverride('mine:1', file('red', '#ff0000'));
		s.setThemePick({ id: 'green', mine: 1, file: file('green', '#00ff00') });
		await serve([{ id: 1, theme: file('green', '#00ff00') }]);
		await s.loadOwnThemes();
		expect(s.activeTheme().dark?.accent).toBe('#00ff00');
		// Left alone, not deleted: on a shared browser they can be another account's changes to its own theme.
		expect(o.overrides['mine:1']?.name).toBe('red');
		expect(o.overrideFor('mine:1', 'green')).toBeUndefined();
	});

	it('a new theme with an old number and the same file id starts clean', async () => {
		const s = await import('./theme.svelte.ts');
		const o = await import('./theme-overrides.svelte.ts');
		const { api } = await import('#lib/core/api.ts');
		o.setOverride('mine:1', file('red', '#ff00ff'));
		vi.spyOn(api, 'post').mockResolvedValue({ id: 1, theme: file('red', '#ff0000'), nudged: [] });
		await serve([{ id: 1, theme: file('red', '#ff0000') }]);
		await s.keepOwnTheme(file('red', '#ff0000'));
		expect(o.overrides['mine:1']).toBeUndefined();
	});

	it('deletes the removed changes\' files and keeps ones another theme uses', async () => {
		const files = new Map<string, unknown>([['idb:video1', 1], ['idb:shared1', 2]]);
		const store = { delete: (k: string) => files.delete(k), put: () => {}, get: () => ({}) };
		const db = { transaction: () => ({ objectStore: () => store }) };
		vi.stubGlobal('indexedDB', { open: () => { const r: Record<string, unknown> = { result: db }; queueMicrotask(() => (r.onsuccess as () => void)()); return r; } });
		vi.stubGlobal('URL', Object.assign(URL, { revokeObjectURL: () => {} }));
		const o = await import('./theme-overrides.svelte.ts');
		const withFiles = (id: string, keys: string[]) => ({ ...file(id, '#ff0000'), custom: { bg: { dark: { type: 'video', file: keys[0], wash: 0, fit: 'cover', pos: '', blur: 0, drift: false } }, logo: { file: keys[1] } } }) as unknown as ThemeFile;
		o.setOverride('mine:1', withFiles('red', ['idb:video1', 'idb:shared1']));
		o.setOverride('pack', withFiles('pack', ['idb:other', 'idb:shared1']));
		o.clearOverride('mine:1');
		await new Promise((r) => setTimeout(r, 0));
		expect([...files.keys()]).toEqual(['idb:shared1']);
	});

	it('keeps the changes of the theme still there', async () => {
		const s = await import('./theme.svelte.ts');
		const o = await import('./theme-overrides.svelte.ts');
		o.setOverride('mine:1', file('red', '#ff00ff'));
		await serve([{ id: 1, theme: file('red', '#ff0000') }]);
		await s.loadOwnThemes();
		expect(o.overrides['mine:1']?.dark?.accent).toBe('#ff00ff');
	});
});
