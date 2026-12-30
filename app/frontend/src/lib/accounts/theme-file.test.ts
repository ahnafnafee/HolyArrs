import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { AUTO_KEYS, BUILT_IN, BUILT_IN_IDS, checkTheme, contrast, formatColour, parseColour, type ThemeFile, over } from './theme-file.ts';
import { paint, pickMode } from './theme-apply.ts';

// Theme packs' theme files, kept as test copies (only HolyArrs is built in).
const PACKS = import.meta.glob<ThemeFile>('./test-themes/*.json', { eager: true, import: 'default' });

const tokens = readFileSync(new URL('../core/tokens.css', import.meta.url), 'utf8');

function block(selector: string): string {
	const i = tokens.indexOf(selector + ' {');
	return tokens.slice(i, tokens.indexOf('}', i));
}

function tokenValue(css: string, key: string): string {
	const m = new RegExp(`--${key}:\\s*([^;]+);`).exec(css);
	return m ? m[1].trim() : '';
}

describe('theme files', () => {
	it('has the 6 built-ins, each clean and readable as shipped', () => {
		expect(BUILT_IN.map((t) => t.id)).toEqual(BUILT_IN_IDS);
		expect(BUILT_IN_IDS).toEqual(['holyarrs']);
		expect(BUILT_IN_IDS.every((id) => BUILT_IN.find((t) => t.id === id)!.light && BUILT_IN.find((t) => t.id === id)!.dark)).toBe(true);
		expect(new Set(BUILT_IN.map((t) => t.name)).size).toBe(BUILT_IN.length);
		for (const t of BUILT_IN) {
			const c = checkTheme(t);
			expect(c.ok, t.id).toBe(true);
			if (c.ok) {
				expect(c.nudged, t.id).toEqual([]);
				// Every shipped value is kept; the derived colours (inverse, on-accent and the rest) are filled in.
				expect(c.theme).toMatchObject(t);
				for (const m of ['light', 'dark'] as const) for (const k of AUTO_KEYS) expect(c.theme[m]?.[k], `${t.id} ${m} ${k}`).toBeTruthy();
			}
		}
	});

	it('keeps HolyArrs equal to tokens.css in light and dark', () => {
		const h = BUILT_IN[0];
		const light = block(":root, [data-theme='light']");
		const dark = block(":root[data-theme='dark'], [data-theme='dark']");
		for (const [k, v] of Object.entries(h.light!)) {
			expect(tokenValue(light, k), `light ${k}`).toBe(v);
		}
		for (const [k, v] of Object.entries(h.dark!)) {
			const css = tokenValue(dark, k);
			expect(css === 'var(--accent)' ? h.dark!.accent : css, `dark ${k}`).toBe(v);
		}
	});

	it('reads text on see-through surfaces as they show over the page (Glass)', () => {
		const g = PACKS['./test-themes/glass.json'];
		for (const m of ['light', 'dark'] as const) {
			const p = g[m]!;
			expect(parseColour(p['surface-1'])![3], m).toBeLessThan(1);
			const card = over(parseColour(p['surface-1'])!, parseColour(p.bg)!);
			for (const k of ['text', 'text-muted', 'accent-text']) expect(contrast(parseColour(p[k])!, card), `${m} ${k}`).toBeGreaterThanOrEqual(4.5);
		}
		// A faint text on a see-through white card over a dark page is nudged, and the card keeps its see-through value.
		const c = checkTheme({ id: 'frost', name: 'Frost', dark: { ...g.dark, 'surface-1': 'rgb(255 255 255 / 60%)', text: '#cccccc' } });
		expect(c.ok && c.theme.dark!['surface-1']).toBe('rgb(255 255 255 / 60%)');
		expect(c.ok && c.nudged.some((n) => n.key === 'text')).toBe(true);
	});

	it('keeps the theme amount in 0-100, 50 when missing', () => {
		const base = { id: 'x', name: 'X', dark: BUILT_IN[0].dark };
		const amt = (v: unknown) => { const c = checkTheme({ ...base, effects: { particles: 'rain', amount: v } }); return c.ok ? c.theme.effects.amount : -1; };
		expect(amt(undefined)).toBe(50);
		expect(amt(140)).toBe(100);
		expect(amt(-3)).toBe(0);
		expect(amt(33.6)).toBe(34);
		expect(amt('lots')).toBe(50);
	});

	it('reads hex, rgb and hsl only', () => {
		expect(formatColour(parseColour('#ABC')!)).toBe('#aabbcc');
		expect(formatColour(parseColour('rgb(0 0 0 / 8%)')!)).toBe('rgb(0 0 0 / 8%)');
		expect(formatColour(parseColour('rgba(255, 0, 0, 0.5)')!)).toBe('rgb(255 0 0 / 50%)');
		expect(formatColour(parseColour('hsl(120deg 100% 25%)')!)).toBe('#008000');
		for (const bad of ['red', 'var(--x)', 'url(http://x)', 'rgb(calc(1) 0 0)', 'expression(alert(1))', '#12', 'rgb(0 0)', '#ff0000;}body{', 42, null]) {
			expect(parseColour(bad), String(bad)).toBeNull();
		}
	});

	it('keeps a known controls look and falls back to modern', () => {
		for (const [v, want] of [['classic', 'classic'], ['square', 'square'], ['bevel', 'modern'], [7, 'modern'], [null, 'modern']] as const) {
			const c = checkTheme({ id: 'x', name: 'x', light: {}, shape: { controls: v } });
			expect(c.ok && c.theme.shape.controls).toBe(want);
		}
	});

	it('drops unknown keys, clamps numbers and refuses what is not a theme', () => {
		const c = checkTheme({
			id: 'Mine', name: '  My <b>theme</b>‮ ', extra: 'x', css: 'body{}',
			dark: { ...BUILT_IN[0].dark, bg: 'url(javascript:alert(1))', hack: '#fff' },
			type: { weight: 5000, tracking: 'wide', display: 'comic' },
			shape: { radius: -4, border: 9, shadow: 'huge' }
		});
		expect(c.ok).toBe(true);
		if (!c.ok) return;
		expect(c.theme.id).toBe('mine');
		expect(c.theme.name).toBe('My btheme/b');
		expect(Object.keys(c.theme)).not.toContain('extra');
		expect(Object.keys(c.theme.dark!)).not.toContain('hack');
		expect(c.theme.dark!.bg).toBe('#0b0b0c');
		expect(c.nudged).toContainEqual({ mode: 'dark', key: 'bg', from: 'url(javascript:alert(1))', to: '#0b0b0c' });
		expect(c.theme.type).toMatchObject({ weight: 900, tracking: 0, display: 'geist' });
		expect(c.theme.shape).toEqual({ radius: 0, border: 2, shadow: 'soft', controls: 'modern' });

		expect(checkTheme('{"id":"x","name":"x","light":{}, "pad":"' + 'a'.repeat(9000) + '"}')).toEqual({ ok: false, error: 'too big' });
		expect(checkTheme('not json').ok).toBe(false);
		expect(checkTheme({ id: '../x', name: 'x', light: {} }).ok).toBe(false);
		expect(checkTheme({ id: 'x', name: 'x' }).ok).toBe(false);
		expect(checkTheme([1, 2]).ok).toBe(false);
	});

	it('keeps the maker\'s GitHub name, and only a name (#3174)', () => {
		const read = (github: unknown) => {
			const out = checkTheme({ format: 1, id: 'x', name: 'X', author: 'Stanley', github, dark: { bg: '#000000', text: '#ffffff' } });
			return out.ok ? out.theme.github : 'refused';
		};
		expect(read('stanley-k')).toBe('stanley-k');
		for (const bad of ['', 5, ['a'], '-a', 'a b', 'a/b', 'https://github.com/a', 'a?x=1', 'a'.repeat(40), undefined]) expect(read(bad)).toBeUndefined();
	});

	it('nudges faint text until it reads at 4.5:1 on bg and surface-1, and says what moved', () => {
		const c = checkTheme({ id: 'faint', name: 'Faint', dark: { ...BUILT_IN[0].dark, 'text-muted': '#333333', 'accent-text': '#550000' }, light: { ...BUILT_IN[0].light, text: '#eeeeee' } });
		expect(c.ok).toBe(true);
		if (!c.ok) return;
		expect(c.nudged.map((n) => `${n.mode} ${n.key}`).sort()).toEqual(['dark accent-text', 'dark text-muted', 'light text']);
		for (const m of ['light', 'dark'] as const) {
			const p = c.theme[m]!;
			for (const k of ['text', 'text-muted', 'accent-text']) {
				for (const bg of ['bg', 'surface-1']) expect(contrast(parseColour(p[k])!, parseColour(p[bg])!), `${m} ${k} on ${bg}`).toBeGreaterThanOrEqual(4.5);
			}
		}
	});
});

describe('theme apply', () => {
	const holy = BUILT_IN[0];
	const matrix = PACKS['./test-themes/matrix.json'];

	it('sets nothing for plain HolyArrs, so tokens.css stays the look', () => {
		expect(paint(holy)).toEqual({ vars: { light: {}, dark: {} }, flags: {} });
	});

	it('sets the palette, derived shades and switches for another theme', () => {
		const p = paint(matrix);
		expect(Object.keys(p.vars)).toEqual(['light', 'dark']);
		expect(p.vars.dark!['--bg']).toBe('#000500');
		expect(p.vars.dark!['--accent-soft']).toContain('#34a05a');
		expect(p.flags).toMatchObject({ glow: '', themeMotion: 'calm', particles: 'code', shadow: 'none' });
		// Particle themes let a little of the drawing through their cards; the side bar stays solid.
		expect(p.vars.dark!['--surface-1']).toBe('color-mix(in srgb, #041007 var(--card-veil, 100%), transparent)');
		expect(p.vars.dark!['--sidebar-solid']).toBe('#041007');
		expect(pickMode(matrix, 'light', 'light')).toBe('light');
		const darkOnly = { ...matrix, id: 'dark-only', light: undefined };
		expect(pickMode(darkOnly, 'light', 'light')).toBe('dark');
		expect(pickMode(holy, 'system', 'dark')).toBe('dark');
	});

	it('derives a readable accent text from any accent, and swaps status colours for colour blindness', () => {
		const p = paint(holy, { accent: '#ffff00', colourBlind: true });
		expect(p.vars.light!['--accent']).toBe('#ffff00');
		const at = parseColour(p.vars.light!['--accent-text'])!;
		expect(contrast(at, [255, 255, 255, 1])).toBeGreaterThanOrEqual(4.5);
		expect(p.vars.light!['--ok']).toBe('#0063a6');
		expect(p.flags.colourBlind).toBe('');
	});
});
