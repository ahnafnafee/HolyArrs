// A theme file is data only: colours, a few numbers and choices from fixed lists. checkTheme cleans one the way the server does (internal/accounts/theme_file.go, same schema.json): unknown keys dropped, colours parsed, numbers clamped, and text nudged until it can be read.

import schema from './themes/schema.json';
import { to } from '#lib/core/paths.ts';

export type Mode = 'light' | 'dark';
export type Palette = Record<string, string>;

export interface ThemeFile {
	format: 1;
	id: string;
	name: string;
	author: string;
	version: string;
	/** The theme pack a copy takes its pictures and videos from. */
	from?: string;
	/** The About text (at most DESCRIPTION_MAX characters) and a way to reach the maker (an https link or an email). */
	description?: string;
	contact?: string;
	/** The maker's GitHub name; their name links to that profile. */
	github?: string;
	light?: Palette;
	dark?: Palette;
	type: { display: string; ui: string; weight: number; uppercase: boolean; tracking: number };
	shape: { radius: number; border: number; shadow: string; controls: string };
	effects: { glass: boolean; glow: boolean; pattern: string; motion: string; particles: string; amount: number; logo: string; size?: number; speed?: number; tint?: string; tintColour?: string };
	// The optional engine blocks (schema.json "sections"). Each keeps only the keys the theme set, cleaned; paint fills the rest
	// from the schema defaults (sectionValue).
	displayFont?: Section;
	edge?: Section;
	surface?: Section;
	decor?: Section;
	particles?: Section;
	backdrop?: Partial<Record<Mode, Section>>;
	/** A person's own background, logo decoration, particles and fonts (theme-custom.svelte.ts). */
	custom?: import('./theme-custom.svelte.ts').Custom;
	sound?: Section;
	/** Per-mode changes to the overridable sections (schema.json "overridable"). */
	overrides?: Partial<Record<Mode, Record<string, Section>>>;
}

export type Section = Record<string, string | number | boolean>;
export type SectionName = 'displayFont' | 'edge' | 'surface' | 'decor' | 'particles' | 'backdrop' | 'sound';
const SECTIONS: SectionName[] = ['displayFont', 'edge', 'surface', 'decor', 'particles', 'backdrop', 'sound'];

/** One value the check changed: a colour too faint to read, or one it could not read at all. */
export interface Nudge {
	mode: Mode;
	key: string;
	from: string;
	to: string;
}

export type Checked = { ok: true; theme: ThemeFile; nudged: Nudge[] } | { ok: false; error: string };

type Rgba = [number, number, number, number];

export const SCHEMA = schema;
/** The longest About text a theme may carry. */
export const DESCRIPTION_MAX = 300;

/** The built-in theme ids in picker order, HolyArrs first; the server keeps the same list (internal/accounts/theme_file.go) and app.html keeps it for the first paint. A pick of an id no longer here falls back to the server default. */
export const BUILT_IN_IDS = ['holyarrs'];

const files = import.meta.glob<ThemeFile>('./themes/*.json', { eager: true, import: 'default' });

/** The built-in themes, HolyArrs first. */
export const BUILT_IN = BUILT_IN_IDS.map((id) => files[`./themes/${id}.json`]);

/** Cleans a theme file (text or already parsed). */
export function checkTheme(input: unknown): Checked {
	let raw = input;
	if (typeof input === 'string') {
		if (new TextEncoder().encode(input).length > schema.maxBytes) return { ok: false, error: 'too big' };
		try {
			raw = JSON.parse(input);
		} catch {
			return { ok: false, error: 'not a theme file' };
		}
	} else {
		let text: string | undefined;
		try {
			text = JSON.stringify(input);
		} catch {
			return { ok: false, error: 'not a theme file' };
		}
		if (text === undefined || new TextEncoder().encode(text).length > schema.maxBytes) return { ok: false, error: 'too big' };
	}
	if (!isObj(raw)) return { ok: false, error: 'not a theme file' };
	const id = typeof raw.id === 'string' ? raw.id.trim().toLowerCase() : '';
	if (!new RegExp(schema.idPattern).test(id)) return { ok: false, error: 'bad id' };
	const name = plainText(raw.name, schema.nameMax);
	if (!name) return { ok: false, error: 'no name' };
	const out: ThemeFile = {
		format: 1,
		id,
		name,
		author: plainText(raw.author, schema.authorMax),
		version: plainText(raw.version, schema.versionMax),
		...(plainText(raw.description, DESCRIPTION_MAX) ? { description: plainText(raw.description, DESCRIPTION_MAX) } : {}),
		...(/^(https:\/\/\S+|[^\s@]+@[^\s@]+\.[^\s@]+)$/.test(String(raw.contact ?? '')) ? { contact: String(raw.contact).slice(0, 200) } : {}),
		...(typeof raw.github === 'string' && /^[A-Za-z0-9][A-Za-z0-9-]{0,38}$/.test(raw.github) ? { github: raw.github } : {}),
		type: {
			display: pick(obj(raw.type).display, schema.type.display),
			ui: pick(obj(raw.type).ui, schema.type.ui),
			weight: Math.round(num(obj(raw.type).weight, schema.type.weight) / 100) * 100,
			uppercase: bool(obj(raw.type).uppercase, schema.type.uppercase),
			tracking: Math.round(num(obj(raw.type).tracking, schema.type.tracking) * 1000) / 1000
		},
		shape: {
			radius: Math.round(num(obj(raw.shape).radius, schema.shape.radius)),
			border: Math.round(num(obj(raw.shape).border, schema.shape.border)),
			shadow: pick(obj(raw.shape).shadow, schema.shape.shadow),
			// How buttons, toggles, tabs and fields are drawn: modern (rounded), square (flat, crisp edges) or classic (bevels, offset shadows, striped title bars).
			controls: pick(obj(raw.shape).controls, schema.shape.controls)
		},
		effects: {
			glass: bool(obj(raw.effects).glass, schema.effects.glass),
			glow: bool(obj(raw.effects).glow, schema.effects.glow),
			pattern: pick(obj(raw.effects).pattern, schema.effects.pattern),
			motion: pick(obj(raw.effects).motion, schema.effects.motion),
			particles: pick(obj(raw.effects).particles, schema.effects.particles),
			// How much of the particles: 50 is the kind's own count; a person's Particle amount scales it again.
			amount: Math.round(num(obj(raw.effects).amount, schema.effects.amount)),
			logo: pick(obj(raw.effects).logo, schema.effects.logo),
			// The particles' size and speed (1 is the kind's own) and their colour: their own, the accent, the text colour or a picked one.
			size: Math.round(num(obj(raw.effects).size, schema.effects.size) * 10) / 10,
			speed: Math.round(num(obj(raw.effects).speed, schema.effects.speed) * 10) / 10,
			tint: pick(obj(raw.effects).tint, schema.effects.tint)
		}
	};
	if (typeof raw.from === 'string' && raw.from !== id && new RegExp(schema.idPattern).test(raw.from)) out.from = raw.from;
	const tc = out.effects.tint === 'custom' ? parseColour(obj(raw.effects).tintColour) : null;
	if (tc) out.effects.tintColour = formatColour([tc[0], tc[1], tc[2], 1]);
	const nudged: Nudge[] = [];
	for (const mode of ['light', 'dark'] as Mode[]) {
		if (!isObj(raw[mode])) continue;
		out[mode] = palette(raw[mode] as Record<string, unknown>, mode, nudged);
	}
	if (!out.light && !out.dark) return { ok: false, error: 'no colours' };
	const specs = schema.sections as Record<string, Spec>;
	for (const name of SECTIONS) {
		const c = cleanSection(raw[name], specs[name]);
		if (c) (out as unknown as Record<string, unknown>)[name] = c;
	}
	const ov: NonNullable<ThemeFile['overrides']> = {};
	for (const mode of ['light', 'dark'] as Mode[]) {
		const m: Record<string, Section> = {};
		for (const name of schema.overridable) {
			const c = cleanSection(obj(obj(obj(raw.overrides)[mode])[name]), specs[name]);
			if (c) m[name] = c as Section;
		}
		if (Object.keys(m).length) ov[mode] = m;
	}
	if (Object.keys(ov).length) out.overrides = ov;
	// Own media settings ride along (the files stay in this browser).
	if (isObj(raw.custom) && JSON.stringify(raw.custom).length < 4000) out.custom = JSON.parse(JSON.stringify(raw.custom));
	return { ok: true, theme: out, nudged };
}

type Spec = { [k: string]: unknown };

const ASSET_RE = /^([a-z0-9][a-z0-9-]{0,31}\/)?[a-z0-9][a-z0-9_-]{0,63}\.([a-z0-9]{2,5})$/;

/** Keeps the keys of raw that spec knows and whose values check out (the server's cleanSection); undefined when none do. */
function cleanSection(raw: unknown, spec: Spec | undefined): Record<string, unknown> | undefined {
	if (!isObj(raw) || !spec) return undefined;
	const out: Record<string, unknown> = {};
	for (const [k, sv] of Object.entries(spec)) {
		if (!(k in raw)) continue;
		const c = cleanValue(raw[k], sv);
		if (c !== undefined) out[k] = c;
	}
	return Object.keys(out).length ? out : undefined;
}

function cleanValue(v: unknown, spec: unknown): unknown {
	if (typeof spec === 'boolean') return typeof v === 'boolean' ? v : undefined;
	if (Array.isArray(spec)) {
		if (typeof spec[0] === 'string') return typeof v === 'string' && spec.includes(v) ? v : undefined;
		if (typeof v !== 'number' || !Number.isFinite(v) || spec.length !== 3) return undefined;
		return Math.round(clamp(v, spec[0], spec[1]) * 1000) / 1000;
	}
	if (isObj(spec)) return cleanSection(v, spec);
	if (typeof spec !== 'string' || typeof v !== 'string') return undefined;
	if (spec === 'colour') {
		const c = parseColour(v);
		return c ? formatColour(c) : undefined;
	}
	if (spec === 'dir') return /^[a-z0-9][a-z0-9-]{0,31}\/$/.test(v) ? v : undefined;
	if (spec.startsWith('text:')) return plainText(v, Number(spec.slice(5))) || undefined;
	if (spec.startsWith('asset:')) return assetOK(v, spec.slice(6)) ? v : undefined;
	return undefined;
}

/** A file a theme may name for kind (image, video, font, audio): relative, at most one folder deep, plain names, an allowed extension. */
export function assetOK(p: string, kind: string): boolean {
	const m = ASSET_RE.exec(p);
	return !!m && ((schema.assets as Record<string, string[]>)[kind] ?? []).includes(m[2]);
}

/** Where a theme's files are served: a built-in's in static/themes/<id>/, a theme pack's from the server (plugins/theme_packs.go AssetBase). */
export function assetUrl(t: Pick<ThemeFile, 'id' | 'version' | 'from'>, path: string): string {
	if (BUILT_IN_IDS.includes(t.id)) return to(`/themes/${t.id}/${path}`);
	if (t.from) return to(`/api/v1/public/theme-assets/${encodeURIComponent(t.from)}/current/assets/${path}`);
	return to(`/api/v1/public/theme-assets/${encodeURIComponent(t.id)}/${encodeURIComponent(t.version)}/assets/${path}`);
}

/** The theme's Santa hat pictures in a mode, moving and still; null unless it brings both. */
export function hatOf(t: ThemeFile, mode: Mode): { anim: string; still: string } | null {
	const anim = sectionValue(t, mode, 'decor', 'hat'), still = sectionValue(t, mode, 'decor', 'hatStill');
	return typeof anim === 'string' && typeof still === 'string' ? { anim: assetUrl(t, anim), still: assetUrl(t, still) } : null;
}

export const hasHat = (t: ThemeFile): boolean => !!(hatOf(t, 'light') || hatOf(t, 'dark'));

/** The theme's own fish pictures folder, '' when it brings none. */
export function fishOf(t: ThemeFile, mode: Mode): string {
	const dir = sectionValue(t, mode, 'particles', 'sprites');
	return typeof dir === 'string' ? assetUrl(t, dir) : '';
}

export const hasFish = (t: ThemeFile): boolean => !!(fishOf(t, 'light') || fishOf(t, 'dark'));

/** Call before giving a copy its new id, so it keeps finding the pack's pictures and videos. */
export function keepFiles(t: ThemeFile): void {
	const b = t.backdrop, files = [t.displayFont?.file, t.sound?.ambient, ...[b?.light, b?.dark].flatMap((m) => [m?.image, m?.phoneImage, m?.video, m?.card])];
	if (files.some((v) => typeof v === 'string') || hasHat(t) || hasFish(t)) t.from ??= t.id;
}

/** A section value with the schema default filled in: the mode's override, then the theme's own, then the default. */
export function sectionValue(t: ThemeFile, mode: Mode, name: SectionName, key: string): string | number | boolean | undefined {
	const own = t.overrides?.[mode]?.[name]?.[key] ?? (t[name] as Section | undefined)?.[key];
	if (own !== undefined) return own;
	const spec = (schema.sections as Record<string, Spec>)[name]?.[key];
	if (typeof spec === 'boolean') return spec;
	if (Array.isArray(spec)) return spec[typeof spec[0] === 'string' ? 0 : 2] as string | number;
	return undefined;
}

/** Reads a CSS colour written as hex, rgb() or hsl(); anything else is null. */
export function parseColour(s: unknown): Rgba | null {
	if (typeof s !== 'string' || s.length > 48) return null;
	const v = s.trim().toLowerCase();
	let m = /^#([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$/.exec(v);
	if (m) {
		let h = m[1];
		if (h.length <= 4) h = [...h].map((c) => c + c).join('');
		const n = (i: number) => parseInt(h.slice(i, i + 2), 16);
		return [n(0), n(2), n(4), h.length === 8 ? n(6) / 255 : 1];
	}
	m = /^(rgba?|hsla?)\(([^()]*)\)$/.exec(v);
	if (!m) return null;
	const parts = m[2].trim().split(/\s*[,/]\s*|\s+/);
	if (parts.length !== 3 && parts.length !== 4) return null;
	const nums = parts.map((p) => /^-?(\d+\.?\d*|\.\d+)(%|deg)?$/.test(p));
	if (nums.includes(false)) return null;
	const val = (p: string, scale: number) => (p.endsWith('%') ? (parseFloat(p) / 100) * scale : parseFloat(p));
	const a = parts.length === 4 ? clamp(val(parts[3], 1), 0, 1) : 1;
	if (m[1].startsWith('rgb')) return [clamp(val(parts[0], 255), 0, 255), clamp(val(parts[1], 255), 0, 255), clamp(val(parts[2], 255), 0, 255), a].map((x, i) => (i < 3 ? Math.round(x) : x)) as Rgba;
	const h = parseFloat(parts[0]);
	const [r, g, b] = hslRgb([((h % 360) + 360) % 360, clamp(val(parts[1], 1), 0, 1), clamp(val(parts[2], 1), 0, 1)]);
	return [Math.round(r), Math.round(g), Math.round(b), a];
}

/** Writes a colour the one way the app keeps it: #rrggbb, or rgb(r g b / n%) when see-through. */
export function formatColour([r, g, b, a]: Rgba): string {
	if (a >= 1) return '#' + [r, g, b].map((v) => v.toString(16).padStart(2, '0')).join('');
	return `rgb(${r} ${g} ${b} / ${Math.round(a * 100)}%)`;
}

/** The WCAG contrast of two opaque colours. */
export function contrast(a: Rgba | number[], b: Rgba | number[]): number {
	const x = lum(a), y = lum(b);
	return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

/** Lightens or darkens fg (over bgs[0]) in 1% lightness steps until it reaches min on every bg. */
export function nudge(fg: Rgba, bgs: Rgba[], min: number): Rgba {
	const lighter = lum(bgs[0]) < 0.18;
	let c = fg;
	const [h, s, l0] = rgbHsl(over(fg, bgs[0]));
	for (let i = 1; i <= 100 && !bgs.every((b) => contrast(over(c, b), b) >= min); i++) {
		const l = clamp(l0 + (lighter ? i : -i) / 100, 0, 1);
		const [r, g, b] = hslRgb([h, s, l]);
		c = [Math.round(r), Math.round(g), Math.round(b), 1];
	}
	return c;
}

export function rgbHsl([r, g, b]: number[]): [number, number, number] {
	const R = r / 255, G = g / 255, B = b / 255;
	const max = Math.max(R, G, B), min = Math.min(R, G, B);
	const l = (max + min) / 2;
	if (max === min) return [0, 0, l];
	const d = max - min;
	const s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
	const h = max === R ? (G - B) / d + (G < B ? 6 : 0) : max === G ? (B - R) / d + 2 : (R - G) / d + 4;
	return [h * 60, s, l];
}

export function hslRgb([h, s, l]: [number, number, number]): [number, number, number] {
	const k = (n: number) => (n + h / 30) % 12;
	const a = s * Math.min(l, 1 - l);
	const f = (n: number) => l - a * Math.max(-1, Math.min(k(n) - 3, 9 - k(n), 1));
	return [f(0) * 255, f(8) * 255, f(4) * 255];
}

function palette(raw: Record<string, unknown>, mode: Mode, nudged: Nudge[]): Palette {
	const base = (BUILT_IN[0] as ThemeFile)[mode] as Palette;
	const out: Palette = {};
	const parsed: Record<string, Rgba> = {};
	for (const key of schema.palette) {
		let c = parseColour(raw[key]);
		if (!c && AUTO_KEYS.includes(key) && raw[key] === undefined) continue;
		if (!c) {
			c = parseColour(base[key]) as Rgba;
			if (raw[key] !== undefined) nudged.push({ mode, key, from: String(raw[key]).slice(0, 48), to: base[key] });
		}
		parsed[key] = c;
	}
	// The page colour is read as solid: a see-through one would show whatever is behind the app.
	parsed.bg = [...parsed.bg.slice(0, 3), 1] as Rgba;
	// Colours left out of the file follow their parent colour (the editor shows them as Auto).
	for (const key of AUTO_KEYS) if (!parsed[key]) parsed[key] = autoColour(key, parsed, mode);
	const bgs = readBackgrounds(parsed);
	for (const key of schema.mustRead) {
		const fixed = nudge(parsed[key], bgs, schema.minContrast);
		if (fixed !== parsed[key]) nudged.push({ mode, key, from: formatColour(parsed[key]), to: formatColour(fixed) });
		parsed[key] = fixed;
	}
	for (const key of schema.palette) out[key] = formatColour(parsed[key]);
	return out;
}

/** The backgrounds text must read on, as they show: the page colour, and see-through surfaces (Glass) laid over it. */
export function readBackgrounds(pal: Record<string, Rgba | null | undefined>): Rgba[] {
	const bg: Rgba = [...((pal.bg ?? [0, 0, 0, 1]) as Rgba).slice(0, 3), 1] as Rgba;
	return schema.readOn.map((k) => (k === 'bg' ? bg : over((pal[k] ?? bg) as Rgba, bg)));
}

export function over([r, g, b, a]: Rgba, bg: Rgba): Rgba {
	if (a >= 1) return [r, g, b, 1];
	return [Math.round(r * a + bg[0] * (1 - a)), Math.round(g * a + bg[1] * (1 - a)), Math.round(b * a + bg[2] * (1 - a)), 1];
}

function lum([r, g, b]: Rgba | number[]): number {
	const f = (v: number) => {
		const c = v / 255;
		return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
	};
	return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
}

function plainText(v: unknown, max: number): string {
	if (typeof v !== 'string') return '';
	// Control and hidden format characters never reach the page.
	return [...v.replace(/[\p{Cc}\p{Cf}<>]/gu, '').trim()].slice(0, max).join('').trim();
}

function pick(v: unknown, list: string[]): string {
	return typeof v === 'string' && list.includes(v) ? v : list[0];
}

function num(v: unknown, [lo, hi, def]: number[]): number {
	return typeof v === 'number' && Number.isFinite(v) ? clamp(v, lo, hi) : def;
}

function bool(v: unknown, def: boolean): boolean {
	return typeof v === 'boolean' ? v : def;
}

function obj(v: unknown): Record<string, unknown> {
	return isObj(v) ? v : {};
}

function isObj(v: unknown): v is Record<string, unknown> {
	return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function clamp(v: number, lo: number, hi: number): number {
	return Math.min(hi, Math.max(lo, v));
}

/** Colours that follow a parent colour unless the theme sets them. */
export const AUTO_KEYS = ['accent-text', 'on-accent', 'line-strong', 'surface-3', 'scrim', 'inverse'];
/** The parent each automatic colour follows (the editor's Auto chip). */
export const AUTO_PARENT: Record<string, string> = { 'accent-text': 'accent', 'on-accent': 'accent', 'line-strong': 'line', 'surface-3': 'surface-2', scrim: 'bg', inverse: 'text' };
/** Works out an automatic colour from the rest of the palette. */
export function autoColour(key: string, p: Record<string, Rgba | null | undefined>, mode: Mode): Rgba {
	// Whole channel numbers, so the colour writes out as #rrggbb or rgb(r g b / n%).
	const [r, gr, bl, al] = autoRaw(key, p, mode);
	return [Math.round(r), Math.round(gr), Math.round(bl), al];
}
function autoRaw(key: string, p: Record<string, Rgba | null | undefined>, mode: Mode): Rgba {
	const g = (k: string): Rgba => (p[k] ?? [0, 0, 0, 1]) as Rgba;
	const mix = (a: Rgba, b: Rgba, t: number): Rgba => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t, a[3] + (b[3] - a[3]) * t];
	switch (key) {
		case 'accent-text': return nudge(g('accent'), readBackgrounds(p), schema.minContrast);
		case 'on-accent': {
			const a = g('accent');
			const fill: Rgba = [a[0] * 0.88, a[1] * 0.88, a[2] * 0.88, 1];
			return contrast([0, 0, 0, 1], fill) > contrast([255, 255, 255, 1], fill) ? [0, 0, 0, 1] : [255, 255, 255, 1];
		}
		case 'line-strong': { const l = g('line'); return [l[0], l[1], l[2], Math.min(1, l[3] * 2)]; }
		case 'surface-3': { const s2 = g('surface-2'); return mix(s2, [...g('text').slice(0, 3), s2[3]] as Rgba, 0.05); }
		case 'scrim': { const b = g('bg'); const k = mode === 'dark' ? 0.25 : 0.15; return [b[0] * k, b[1] * k, b[2] * k, mode === 'dark' ? 0.6 : 0.4]; }
		case 'inverse': { const t = g('text'); return [t[0], t[1], t[2], 1]; }
	}
	return [0, 0, 0, 1];
}
