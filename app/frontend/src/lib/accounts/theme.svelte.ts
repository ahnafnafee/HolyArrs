// The look: a theme (HolyArrs by default) shown light, dark or following the system. The first paint reads the same key in app.html, so the page never flashes the wrong colours. `value` is always the mode in use; `choice` is what the person picked.

import { api } from '#lib/core/api.ts';
import { session } from '#lib/core/session.svelte.ts';
import { BUILT_IN, checkTheme, formatColour, rgbHsl, type ThemeFile } from './theme-file.ts';
import { applyPainted, paint, pickMode, type Painted } from './theme-apply.ts';
import { clearOverride, overrideFor, overrides } from './theme-overrides.svelte.ts';

export type Theme = 'light' | 'dark';
export type ThemeChoice = Theme | 'system';

/** What a person picked; saved on the account, or on this device only. `mine` is the server id of one of their own themes. */
export interface ThemePick {
	id: string;
	mine?: number;
	/** The plugin that brings the theme, for a plugin's theme. */
	plugin?: string;
	mode: ThemeChoice;
	accent: string;
	colourBlind: boolean;
}

/** What first paint reads (app.html): the pick plus the CSS values ready to set. */
export interface StoredTheme extends Painted {
	id: string;
	mine?: number;
	plugin?: string;
	mode: ThemeChoice;
	accent?: string;
	colourBlind?: boolean;
	deviceOnly?: boolean;
	posterAccent?: boolean;
	/** Set on the stand-in for a kept pick of a removed built-in. */
	removed?: boolean;
	/** An own theme, kept so first paint and a reload can show it before the server answers. */
	file?: ThemeFile;
}

/** One of the person's own themes, as /my/themes lists it. */
export interface OwnTheme {
	id: number;
	name: string;
	theme: ThemeFile;
}

/** A theme an installed plugin brings (read-only), as /my/themes lists it. */
export interface PluginTheme {
	plugin: string;
	plugin_name: string;
	theme: ThemeFile;
}

/** The account's answer from GET /my/theme. */
interface MyThemeView {
	pick: { id: string; mine?: number; plugin?: string; mode: ThemeChoice; accent: string; colour_blind: boolean };
	default: MyThemeView['pick'];
	saved: boolean;
	theme?: unknown;
}

export const KEY_V2 = 'holyarrs-theme-v2';
const KEY = 'holyarrs-theme';
const RECENT_KEY = 'holyarrs-theme-recent';

const initial = typeof document === 'undefined' ? null : stored();

export const theme = $state<{
	value: Theme;
	choice: ThemeChoice;
	id: string;
	mine: number;
	plugin: string;
	accent: string;
	colourBlind: boolean;
	deviceOnly: boolean;
	posterAccent: boolean;
}>({
	value: current(),
	choice: initial?.mode ?? (typeof document === 'undefined' ? 'system' : storedChoice()),
	id: initial?.id ?? 'holyarrs',
	mine: initial?.mine ?? 0,
	plugin: initial?.plugin ?? '',
	accent: initial?.accent ?? '',
	colourBlind: initial?.colourBlind ?? false,
	deviceOnly: initial?.deviceOnly ?? false,
	posterAccent: initial?.posterAccent ?? false
});

/** The person's own themes, loaded with loadOwnThemes. */
export const ownThemes = $state<{ list: OwnTheme[]; max: number; loaded: boolean; plugins: PluginTheme[]; packs: { id: string; theme: ThemeFile }[] }>({ list: [], max: 50, loaded: false, plugins: [], packs: [] });

// Theme files the app was given, found by pick (pickKey): an own theme by its server number and a plugin's by plugin and id, so
// one that shares an id with a built-in (an imported retro.json) never takes the built-in's place or the other way round.
const known = new Map<string, ThemeFile>();

/** The key a pick's theme file is kept under: own themes and plugin themes apart from built-ins and packs with the same id. */
export function pickKey(p: { id: string; mine?: number; plugin?: string }): string {
	if (p.mine) return `mine:${p.mine}`;
	if (p.plugin) return `plugin:${p.plugin}:${p.id}`;
	return p.id;
}

if (initial?.file) {
	const c = checkTheme(initial.file);
	if (c.ok) {
		const k = pickKey({ id: c.theme.id, mine: initial.mine, plugin: initial.plugin });
		// A built-in kept with the person's changes is not the theme itself (Reset to original must find the real one).
		if (!(overrides[k] && BUILT_IN.some((b) => b.id === k))) known.set(k, c.theme);
	}
}
// The editor's draft, shown on the page while it is open and never kept.
let preview: ThemeFile | null = null;
// The colour of the poster on the title page open now, when the accent follows the poster.
let posterColour = '';

/** Light, dark or system for the theme in use. */
export function setTheme(t: ThemeChoice) {
	theme.choice = t;
	show();
	saveToAccount();
}

/** Switches theme, accent or colour-blind status colours. A theme file that is not built in comes along so it can be shown. */
export function setThemePick(p: Partial<ThemePick> & { file?: unknown; deviceOnly?: boolean; posterAccent?: boolean }) {
	if (p.file !== undefined) {
		const c = checkTheme(p.file);
		if (c.ok) known.set(pickKey({ id: c.theme.id, mine: p.id !== undefined ? p.mine : theme.mine, plugin: p.id !== undefined ? p.plugin : theme.plugin }), c.theme);
	}
	if (p.id !== undefined) {
		theme.id = p.id;
		theme.mine = p.mine ?? 0;
		theme.plugin = p.plugin ?? '';
	}
	if (p.mode !== undefined) theme.choice = p.mode;
	if (p.accent !== undefined) theme.accent = /^#[0-9a-f]{6}$/i.test(p.accent) ? p.accent.toLowerCase() : '';
	if (p.colourBlind !== undefined) theme.colourBlind = p.colourBlind;
	if (p.deviceOnly !== undefined) theme.deviceOnly = p.deviceOnly;
	if (p.posterAccent !== undefined) theme.posterAccent = p.posterAccent;
	show();
}

/** The account's saved pick, after sign-in. A device-only pick on this device wins. */
export function useAccountPick(p: ThemePick | null | undefined, file?: unknown) {
	if (!p || theme.deviceOnly) return;
	setThemePick({ ...p, mine: p.mine ?? 0, plugin: p.plugin ?? '', file });
}

/** The pick as the account keeps it. */
export function currentPick(): ThemePick {
	return { id: theme.id, mine: theme.mine || undefined, plugin: theme.plugin || undefined, mode: theme.choice, accent: theme.accent, colourBlind: theme.colourBlind };
}

/** The theme file in use: a built-in, one passed to setThemePick, or HolyArrs when unknown. */
export function activeTheme(): ThemeFile {
	// The person's own changes to this theme win.
	const own = overrideFor(pickKey(theme), theme.id);
	if (own) return own;
	// A file given for this pick (an own theme, a plugin's, or a theme pack that replaces a built-in) wins; then the built-in.
	return known.get(pickKey(theme)) ?? (theme.mine || theme.plugin ? undefined : BUILT_IN.find((t) => t.id === theme.id)) ?? BUILT_IN[0];
}

/** Any theme the app knows by id: built-ins, own themes and ones passed in. */
export function knownTheme(id: string): ThemeFile | undefined {
	return BUILT_IN.find((t) => t.id === id) ?? known.get(id) ?? [...known.values()].find((t) => t.id === id);
}

/** Shows a draft theme on the page without keeping it (the editor's live preview); null puts the picked theme back. */
export function previewTheme(t: ThemeFile | null) {
	preview = t;
	show(false);
}

/** The title page's poster colour, used as the accent while "from the poster" is on; empty when the page closes. */
export function setPosterColour(hex: string) {
	const v = /^#[0-9a-f]{6}$/i.test(hex) ? hex.toLowerCase() : '';
	if (v === posterColour) return;
	posterColour = v;
	if (theme.posterAccent) show(false);
}

/** Reads a loaded poster's main colour (the most colourful, well-lit pixels of a tiny copy) for "accent from the poster". */
export function usePoster(img: HTMLImageElement | null) {
	if (!theme.posterAccent) return;
	if (!img) return setPosterColour('');
	try {
		const c = document.createElement('canvas');
		c.width = c.height = 16;
		const g = c.getContext('2d', { willReadFrequently: true });
		if (!g) return;
		g.drawImage(img, 0, 0, 16, 16);
		const px = g.getImageData(0, 0, 16, 16).data;
		let best = -1, hex = '';
		for (let i = 0; i < px.length; i += 4) {
			const [h, s, l] = rgbHsl([px[i], px[i + 1], px[i + 2]]);
			const score = s * (1 - Math.abs(l - 0.5) * 2);
			if (score > best && h >= 0) [best, hex] = [score, formatColour([px[i], px[i + 1], px[i + 2], 1])];
		}
		setPosterColour(best > 0.15 ? hex : '');
	} catch {
		// A picture from another site cannot be read; the person's own accent stays.
	}
}

/**
 * Switches to another theme or option the way the picker does: a cross-fade (none with reduced motion),
 * saved on the account unless this device keeps its own, added to the recent list. Answers the pick before,
 * so an Undo can put it back. `fade` false applies at once (a switch flip should not move the page).
 */
export function switchTheme(p: Partial<ThemePick> & { file?: unknown; deviceOnly?: boolean; posterAccent?: boolean }, fade = true): ThemePick & { deviceOnly: boolean; posterAccent: boolean } {
	const before = { ...currentPick(), deviceOnly: theme.deviceOnly, posterAccent: theme.posterAccent };
	// The account is saved once the new pick is in: a cross-fade runs the change a moment later.
	const run = () => {
		setThemePick(p);
		saveToAccount();
	};
	const doc = typeof document === 'undefined' ? undefined : (document as Document & { startViewTransition?: (cb: () => void) => unknown });
	const reduce = typeof matchMedia !== 'undefined' && (matchMedia('(prefers-reduced-motion: reduce)').matches || document.documentElement.dataset.motion === 'reduce');
	if (fade && doc?.startViewTransition && !reduce) doc.startViewTransition(run);
	else run();
	if (p.id !== undefined) remember(p.id);
	return before;
}

/** The last three themes used on this device, newest first. */
export function recentThemes(): string[] {
	try {
		const v = JSON.parse(localStorage.getItem(RECENT_KEY) || '[]');
		return Array.isArray(v) ? v.filter((x) => typeof x === 'string').slice(0, 3) : [];
	} catch {
		return [];
	}
}

/** Loads the account's pick after sign-in; a device-only pick on this device wins. */
export async function loadAccountTheme(): Promise<void> {
	try {
		const v = await api.get<MyThemeView>('/my/theme');
		if (!v.saved) return;
		useAccountPick({ id: v.pick.id, mine: v.pick.mine, plugin: v.pick.plugin, mode: v.pick.mode, accent: v.pick.accent, colourBlind: v.pick.colour_blind }, v.theme);
	} catch {
		// Offline or an older server: the copy on this device stays.
	}
}

/** The server default for the sign-in pages, used only when this device has no pick of its own. */
export function useSigninTheme(p: { id: string; mode: ThemeChoice; accent?: string; colour_blind?: boolean; file?: unknown } | undefined) {
	const own = stored();
	// A kept pick of a removed built-in is no pick: the server default shows, in the person's light/dark choice.
	if (!p || (own && !own.removed)) return;
	// An installed theme pack comes with its file, so the sign-in pages paint it like the signed-in ones.
	if (!BUILT_IN.some((t) => t.id === p.id)) {
		const c = p.file === undefined ? null : checkTheme(p.file);
		if (!c?.ok || c.theme.id !== p.id) return;
		known.set(pickKey({ id: p.id }), c.theme);
	}
	theme.id = p.id;
	theme.mine = 0;
	theme.plugin = '';
	theme.choice = own?.removed ? own.mode : p.mode;
	theme.accent = p.accent ?? '';
	theme.colourBlind = own?.removed ? !!own.colourBlind : !!p.colour_blind;
	show(false);
}

/** Loads the person's own themes and makes them known, so a pick of one can be shown. */
export async function loadOwnThemes(): Promise<void> {
	try {
		const r = await api.get<{ themes: OwnTheme[]; max: number; plugins?: PluginTheme[]; packs?: { id: string; theme: ThemeFile }[] }>('/my/themes');
		ownThemes.list = r.themes ?? [];
		ownThemes.max = r.max ?? 50;
		ownThemes.plugins = r.plugins ?? [];
		// Installed theme packs (Retro, Matrix and the rest came out of the app into the theme list).
		ownThemes.packs = (r.packs ?? []).filter((p) => checkTheme(p.theme).ok);
		// A plugin theme in use whose plugin was stopped or removed: the account's answer (the default) takes over.
		if (theme.plugin && !ownThemes.plugins.some((p) => p.plugin === theme.plugin && p.theme.id === theme.id)) await loadAccountTheme();
		for (const o of ownThemes.list) {
			const c = checkTheme(o.theme);
			if (c.ok) known.set(pickKey({ id: c.theme.id, mine: o.id }), c.theme);
		}
		for (const o of ownThemes.plugins) {
			const c = checkTheme(o.theme);
			if (c.ok) known.set(pickKey({ id: c.theme.id, plugin: o.plugin }), c.theme);
		}
	} finally {
		ownThemes.loaded = true;
	}
}

/** Keeps a theme in My themes (a new one, or a change to `id`); answers its server id and what the check nudged. */
export async function keepOwnTheme(t: ThemeFile, id = 0): Promise<{ id: number; theme: ThemeFile; nudged: unknown[] }> {
	const r = id ? await api.put<{ id: number; theme: ThemeFile; nudged: unknown[] }>(`/my/themes/${id}`, t) : await api.post<{ id: number; theme: ThemeFile; nudged: unknown[] }>('/my/themes', t);
	known.set(pickKey({ id: r.theme.id, mine: r.id }), r.theme);
	// A new theme starts clean, even when it got the number of one deleted earlier.
	if (!id) clearOverride(pickKey({ id: '', mine: r.id }));
	await loadOwnThemes();
	return r;
}

/** Removes one of the person's own themes; when it is the one in use, HolyArrs takes over. */
export async function dropOwnTheme(id: number): Promise<void> {
	await api.del(`/my/themes/${id}`);
	if (theme.mine === id) switchTheme({ id: 'holyarrs', mine: 0 }, false);
	// After the switch, so the page no longer shows its pictures when they are deleted.
	clearOverride(pickKey({ id: '', mine: id }));
	await loadOwnThemes();
}

// Follow the system while the person has not picked light or dark.
if (typeof matchMedia !== 'undefined') {
	try {
		matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
			if (theme.choice === 'system') show(false);
		});
	} catch {
		// Old browsers without addEventListener on media queries keep the first answer.
	}
}

function show(keep = true) {
	const t = preview ?? activeTheme();
	const accent = theme.posterAccent && posterColour ? posterColour : theme.accent;
	const shown = paint(t, { accent: accent || undefined, colourBlind: theme.colourBlind });
	const mode = pickMode(t, theme.choice, systemTheme());
	theme.value = mode;
	if (typeof document !== 'undefined') applyPainted(document.documentElement, shown, mode);
	if (!keep || preview) return;
	// The kept copy never carries a poster's colour: the next page load starts from the person's own accent.
	const p = accent === theme.accent ? shown : paint(t, { accent: theme.accent || undefined, colourBlind: theme.colourBlind });
	const copy: StoredTheme = { id: t.id, mode: theme.choice, ...p };
	if (theme.mine) copy.mine = theme.mine;
	if (theme.plugin) copy.plugin = theme.plugin;
	if (theme.accent) copy.accent = theme.accent;
	if (theme.colourBlind) copy.colourBlind = true;
	if (theme.deviceOnly) copy.deviceOnly = true;
	if (theme.posterAccent) copy.posterAccent = true;
	// Any file that is not the built-in itself comes along, so an own theme named like a built-in paints as itself on the next load.
	if (theme.mine || theme.plugin || !BUILT_IN.includes(t)) copy.file = t;
	try {
		localStorage.setItem(KEY_V2, JSON.stringify(copy));
		// Older builds (a rollback) still read the plain mode.
		if (theme.choice === 'system') localStorage.removeItem(KEY);
		else localStorage.setItem(KEY, theme.choice);
	} catch {
		// Private windows may refuse storage; the choice then lasts this visit.
	}
}

// Saves the pick on the account so it follows the person to other devices. A device-only pick stays here, and the account keeps its last shared pick.
function saveToAccount() {
	if (session.s.state !== 'signed_in' || theme.deviceOnly) return;
	const p = currentPick();
	void api.put('/my/theme', { id: p.id, mine: p.mine ?? 0, plugin: p.plugin ?? '', mode: p.mode, accent: p.accent, colour_blind: p.colourBlind }).catch(() => {});
}

function remember(id: string) {
	try {
		const list = [id, ...recentThemes().filter((x) => x !== id)].slice(0, 3);
		localStorage.setItem(RECENT_KEY, JSON.stringify(list));
	} catch {
		// Without storage the menu shows the theme in use only.
	}
}

function systemTheme(): Theme {
	if (typeof matchMedia === 'undefined') return 'light';
	return matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
}

function stored(): StoredTheme | null {
	try {
		const v = JSON.parse(localStorage.getItem(KEY_V2) || 'null');
		if (!v || typeof v.id !== 'string' || !(v.mode === 'light' || v.mode === 'dark' || v.mode === 'system')) return null;
		// A built-in that was removed: the default look takes over (then the account's pick or the server default), still in the
		// person's light/dark and colour-blind picks.
		if (!v.mine && !v.plugin && !v.file && !BUILT_IN.some((t) => t.id === v.id)) return { id: 'holyarrs', mode: v.mode, colourBlind: v.colourBlind === true || undefined, removed: true } as StoredTheme;
		return v;
	} catch {
		// A broken copy is dropped; the old key or the default takes over.
	}
	return null;
}

function storedChoice(): ThemeChoice {
	try {
		const t = localStorage.getItem(KEY);
		return t === 'light' || t === 'dark' ? t : 'system';
	} catch {
		return 'system';
	}
}

function current(): Theme {
	if (typeof document === 'undefined') return 'light';
	return document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light';
}
