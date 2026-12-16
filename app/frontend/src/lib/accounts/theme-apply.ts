// Turns a checked theme into CSS values for <html>. The base mode still sets data-theme, so every fixed colour that is right for light or dark stays right; a theme only swaps the palette inside that mode.

import { customVars } from './theme-custom.svelte.ts';
import { SCHEMA, assetUrl, contrast, fishOf, hasHat, hatOf, formatColour, nudge, over, parseColour, readBackgrounds, sectionValue, type Mode, type ThemeFile, BUILT_IN, AUTO_KEYS, autoColour } from './theme-file.ts';

export interface ApplyOptions {
	/** Any #rrggbb on top of the theme. */
	accent?: string;
	/** Status colours people with colour blindness can tell apart. */
	colourBlind?: boolean;
}

/** What first paint needs: CSS values per mode and the <html> switches. */
export interface Painted {
	vars: Partial<Record<Mode, Record<string, string>>>;
	flags: Record<string, string>;
	/** A font the theme brings (displayFont.file), loaded with FontFace by applyPainted. */
	font?: { family: string; url: string };
}

// Blue, yellow, vermillion and purple stay apart for the common kinds of colour blindness.
const COLOUR_BLIND: Record<Mode, Record<string, string>> = {
	light: { ok: '#0063a6', wait: '#8a6d00', fail: '#b34700', info: '#9a3d78' },
	dark: { ok: '#56b4e9', wait: '#f0e442', fail: '#ff8c42', info: '#e19ccb' }
};

/** Every <html> switch a theme may set; app.html allows only these. */
export const FLAGS = ['glass', 'glow', 'pattern', 'themeMotion', 'colourBlind', 'shadow', 'border', 'titleCase', 'particles', 'particlesAmount', 'frosted', 'logo', 'controls', 'iconTiles', 'pickedStyle', 'shelfHalo', 'displayFit', 'glassLit', 'floatingBars'];

export const FONTS: Record<string, string> = {
	geist: "'Geist Variable', 'Geist', -apple-system, BlinkMacSystemFont, ui-sans-serif, system-ui, sans-serif",
	anton: "'Anton', Impact, 'Arial Narrow', sans-serif",
	chakra: "'Chakra Petch', 'Arial Narrow', sans-serif",
	vt323: "'VT323', ui-monospace, 'Cascadia Mono', monospace",
	serif: "Georgia, 'Times New Roman', serif",
	system: "-apple-system, BlinkMacSystemFont, 'Segoe UI', ui-sans-serif, system-ui, sans-serif"
};

/** The modes a theme has; "system" works only when it has both. */
export function themeModes(t: ThemeFile): Mode[] {
	return (['light', 'dark'] as Mode[]).filter((m) => t[m]);
}

/** CSS values and switches for a theme. The default theme without overrides sets no palette values: tokens.css already is that look. */
export function paint(t: ThemeFile, o: ApplyOptions = {}): Painted {
	const plain = !o.accent && !o.colourBlind && (t === BUILT_IN[0] || JSON.stringify(t) === JSON.stringify(BUILT_IN[0]));
	const vars: Painted['vars'] = {};
	for (const mode of themeModes(t)) {
		vars[mode] = plain ? {} : modeVars(t, mode, o);
	}
	const shared: Record<string, string> = {};
	if (!plain) {
		// The display font is for page titles only (--t-large-title, --t-title1); cards, buttons and text over art keep the UI font.
		const df = t.displayFont;
		const own = df && typeof df.family === 'string' && typeof df.file === 'string' ? df.family : '';
		shared['--font-title'] = own ? `'${own}', ${FONTS[t.type.display] ?? FONTS.geist}` : (FONTS[t.type.display] ?? FONTS.geist);
		shared['--font-ui'] = FONTS[t.type.ui] ?? FONTS.geist;
		Object.assign(shared, customVars(t.custom, shared['--font-title'], shared['--font-ui']));
		shared['--radius-scale'] = String(Math.round((t.shape.radius / 12) * 1000) / 1000);
		shared['--border-w'] = `${t.shape.border}px`;
		shared['--shadow-style'] = t.shape.shadow;
		shared['--title-weight'] = String(t.type.weight);
		shared['--title-case'] = t.type.uppercase ? 'uppercase' : 'none';
		shared['--title-tracking'] = `${t.type.tracking}em`;
		// Big fitted words (Explore categories, the Popular rail): the display face's caps width, sizes and tracking (displayFont).
		if (df?.widthEm) {
			shared['--display-width-em'] = String(df.widthEm);
			shared['--display-min'] = `${df.min ?? 0}px`;
			shared['--display-max'] = `${df.max || 34}px`;
			shared['--display-rail'] = `${df.rail || 32}px`;
			shared['--display-tracking'] = `${df.tracking ?? 0}em`;
			shared['--display-weight'] = String(df.weight || t.type.weight);
		}
	}
	for (const mode of themeModes(t)) Object.assign(vars[mode]!, shared);
	const flags: Record<string, string> = {};
	if (t.effects.glass) flags.glass = '';
	if (t.effects.glow) flags.glow = '';
	if (t.effects.pattern !== 'none') flags.pattern = t.effects.pattern;
	if (t.effects.motion !== 'normal') flags.themeMotion = t.effects.motion;
	// The app's own canvas (ThemeParticles.svelte) reads this; the theme only names one of the fixed kinds.
	if (t.effects.particles && t.effects.particles !== 'none') {
		flags.particles = t.effects.particles;
		const amount = Math.round(t.effects.amount ?? 50);
		if (amount !== 50) flags.particlesAmount = String(Math.max(0, Math.min(100, amount)));
	}
	// Frosted: Glass with see-through surfaces, so cards blur what is behind them (tokens.css). Opaque themes keep plain glass bars.
	if (t.effects.glass && isFrosted(t)) flags.frosted = '';
	// BrandMark and the loading screens read this: a decoration from the fixed list, with the theme's own pictures (modeVars).
	if (t.effects.logo && t.effects.logo !== 'none' && hasHat(t)) flags.logo = t.effects.logo;
	if (t.shape.shadow !== 'soft') flags.shadow = t.shape.shadow;
	// Square or classic controls (tokens.css); modern sets nothing, so today's look stays exact.
	if (t.shape.controls && t.shape.controls !== 'modern') flags.controls = t.shape.controls;
	if (t.shape.border > 1 || t.shape.shadow === 'hard') flags.border = String(t.shape.border);
	if (t.type.uppercase) flags.titleCase = '';
	if (o.colourBlind) flags.colourBlind = '';
	// Engine blocks that switch whole rule sets in tokens.css; the values themselves are per-mode vars (modeVars).
	const anyMode = (name: 'surface' | 'decor', key: string) => themeModes(t).some((m) => !!sectionValue(t, m, name, key));
	if (t.displayFont?.widthEm) flags.displayFit = '';
	if (sectionValue(t, themeModes(t)[0], 'decor', 'iconTiles') !== 'rainbow') flags.iconTiles = String(sectionValue(t, themeModes(t)[0], 'decor', 'iconTiles'));
	if (sectionValue(t, themeModes(t)[0], 'decor', 'pickedStyle') !== 'fill') flags.pickedStyle = String(sectionValue(t, themeModes(t)[0], 'decor', 'pickedStyle'));
	if (anyMode('decor', 'shelfHalo')) flags.shelfHalo = '';
	if (flags.frosted !== undefined && (anyMode('surface', 'sheen') || anyMode('surface', 'rim'))) flags.glassLit = '';
	if (flags.frosted !== undefined && anyMode('surface', 'floatingBars')) flags.floatingBars = '';
	const p: Painted = { vars, flags };
	if (t.displayFont && typeof t.displayFont.file === 'string' && typeof t.displayFont.family === 'string') p.font = { family: t.displayFont.family, url: assetUrl(t, t.displayFont.file) };
	return p;
}

/** The mode to show: the person's pick when the theme has it, else the theme's own. */
export function pickMode(t: ThemeFile, choice: Mode | 'system', system: Mode): Mode {
	const has = themeModes(t);
	const want = choice === 'system' ? system : choice;
	return has.includes(want) ? want : has[0];
}

/** Puts painted values on an element (the page root). Old values from another theme are cleared first. */
export function applyPainted(el: HTMLElement, p: Painted, mode: Mode) {
	for (const name of [...el.style]) if (name.startsWith('--')) el.style.removeProperty(name);
	for (const [k, v] of Object.entries(p.vars[mode] ?? {})) el.style.setProperty(k, v);
	el.dataset.theme = mode;
	for (const k of FLAGS) delete el.dataset[k];
	for (const [k, v] of Object.entries(p.flags)) el.dataset[k] = v;
	if (p.font && typeof FontFace !== 'undefined' && !el.ownerDocument.fonts?.check?.(`16px '${p.font.family}'`)) {
		const f = new FontFace(p.font.family, `url(${JSON.stringify(p.font.url)})`, { display: 'swap' });
		f.load().then((ok) => el.ownerDocument.fonts.add(ok)).catch(() => {});
	}
	const meta = el.ownerDocument.querySelector('meta[name=theme-color]');
	const bg = p.vars[mode]?.['--bg'] ?? (mode === 'dark' ? '#0b0b0c' : '#ffffff');
	if (meta) meta.setAttribute('content', bg);
}

/** A theme whose surfaces are see-through in either mode. */
export function isFrosted(t: ThemeFile): boolean {
	return themeModes(t).some((m) => (parseColour(t[m]!['surface-1'])?.[3] ?? 1) < 1);
}

function modeVars(t: ThemeFile, mode: Mode, o: ApplyOptions): Record<string, string> {
	const pal = { ...t[mode]! };
	if (o.colourBlind) Object.assign(pal, COLOUR_BLIND[mode]);
	// A palette saved without its automatic colours (inverse and the rest) gets them worked out, never the word "undefined".
	for (const k of AUTO_KEYS) if (!pal[k]) pal[k] = formatColour(autoColour(k, Object.fromEntries(Object.entries(pal).map(([n, v]) => [n, parseColour(v)])), mode));
	const bgs = readBackgrounds(Object.fromEntries(SCHEMA.readOn.map((k) => [k, parseColour(pal[k])])));
	const accent = o.accent ? parseColour(o.accent) : null;
	if (accent && accent[3] === 1) {
		pal.accent = formatColour(accent);
		pal['accent-text'] = formatColour(nudge(accent, bgs, SCHEMA.minContrast));
	}
	const out: Record<string, string> = {};
	for (const k of SCHEMA.palette) out[`--${k}`] = pal[k] ?? (BUILT_IN[0][mode] as Record<string, string>)[k];
	const page = parseColour(pal.bg) ?? [0, 0, 0, 1];
	// The side bar and other solid parts take a see-through surface as it shows over the page.
	const solid = (k: string) => formatColour(over(parseColour(pal[k]) ?? page, [page[0], page[1], page[2], 1]));
	const soft = mode === 'dark' ? 16 : 10;
	out['--accent-soft'] = `color-mix(in srgb, ${pal.accent} ${soft}%, transparent)`;
	// Buttons put white words on the accent fill: darken it just enough that those words pass 4.5:1 (88% for most accents).
	const ac = parseColour(pal.accent) ?? [0, 0, 0, 1];
	let fill = Number(sectionValue(t, mode, 'decor', 'accentFill') ?? 88);
	while (fill > 40 && contrast([255, 255, 255, 1], [ac[0] * fill / 100, ac[1] * fill / 100, ac[2] * fill / 100, 1]) < 4.5) fill -= 2;
	out['--accent-fill'] = `color-mix(in srgb, ${pal.accent} ${fill}%, #000)`;
	out['--accent-fill-hover'] = `color-mix(in srgb, ${pal.accent} ${fill - 6}%, #000)`;
	out['--sidebar-solid'] = solid(mode === 'dark' ? 'surface-1' : 'surface-2');
	out['--surface-1-solid'] = solid('surface-1');
	// Sheets (the library list and tool pages, History's filter menu, the Requests glass) keep their own grey gradient only with the
	// HolyArrs surfaces; any other palette paints them from its own surface, so a theme never leaves a neutral grey panel behind.
	const own = BUILT_IN[0][mode] as Record<string, string> | undefined;
	if (!own || ['bg', 'surface-1', 'surface-2', 'surface-3'].some((k) => pal[k] !== own[k])) {
		out['--theme-sheet-a'] = 'var(--surface-1)'; out['--theme-sheet-b'] = 'var(--surface-1)';
		// Menus that float over the page take the solid surface; the glass panels over posters (Requests, Reports) a tinted see-through one.
		out['--theme-float'] = solid('surface-1');
		out['--theme-glass-a'] = `color-mix(in srgb, ${solid('surface-1')} 72%, transparent)`; out['--theme-glass-b'] = `color-mix(in srgb, ${solid('surface-1')} 80%, transparent)`;
	}
	// Particle themes: cards let a little of the drawing through (--card-veil, tokens.css), so it is not only in the gutters.
	// Under Reduce motion or with Show particles off the veil is 100% and cards are as solid as ever.
	const veil = sectionValue(t, mode, 'surface', 'veil');
	if (veil === 'on' || (veil === 'auto' && t.effects.particles !== 'none' && !isFrosted(t))) out['--surface-1'] = `color-mix(in srgb, ${pal['surface-1']} var(--card-veil, 100%), transparent)`;
	out['--sidebar-bg'] = `color-mix(in srgb, ${out['--sidebar-solid']} 86%, transparent)`;
	// Surface: how see-through the glass bars are, and the lit glass (sheen, rim, drop) and floating bars of frosted themes.
	const sv = (k: string) => sectionValue(t, mode, 'surface', k);
	const set = (name: 'surface' | 'edge' | 'particles', k: string) => (t.overrides?.[mode]?.[name]?.[k] ?? (t[name] as Record<string, unknown> | undefined)?.[k]) !== undefined;
	if (set('surface', 'bar')) out['--glass-bar-mix'] = `${sv('bar')}%`;
	if (set('surface', 'sidebar')) out['--glass-sidebar-mix'] = `${sv('sidebar')}%`;
	const shade = parseColour(String(sv('shadow') ?? '#000000')) ?? [0, 0, 0, 1];
	const tint = (a: unknown) => `rgb(${shade[0]} ${shade[1]} ${shade[2]} / ${Number(a)}%)`;
	if (set('surface', 'sheen')) out['--glass-sheen'] = `rgb(255 255 255 / ${sv('sheen')}%)`;
	if (set('surface', 'rim')) out['--glass-rim'] = `rgb(255 255 255 / ${sv('rim')}%)`;
	if (set('surface', 'drop')) out['--glass-drop'] = `0 ${sv('dropY')}px ${sv('dropBlur')}px ${tint(sv('drop'))}`;
	if (set('surface', 'lift')) out['--glass-lift'] = `0 18px 50px ${tint(sv('lift'))}, 0 2px 8px ${tint(set('surface', 'liftNear') ? sv('liftNear') : Number(sv('lift')) / 2)}`;
	if (set('surface', 'ring')) out['--glass-ring'] = `rgb(255 255 255 / ${sv('ring')}%)`;
	if (sv('floatingBars')) {
		const s1 = parseColour(pal['surface-1']) ?? page;
		out['--glass-bar'] = `rgb(${s1[0]} ${s1[1]} ${s1[2]} / ${sv('floatBar')}%)`;
		out['--glass-bar-sheen'] = `rgb(255 255 255 / ${sv(set('surface', 'barSheen') ? 'barSheen' : 'sheen')}%)`;
	}
	// Edge colours of the classic controls and hard shadows (tokens.css falls back to its own when unset).
	for (const [k, v] of [['ink', '--edge-ink'], ['drop', '--edge-drop'], ['hi', '--edge-hi'], ['lo', '--edge-lo'], ['hardShadow', '--hard-shadow']]) {
		const c = t.overrides?.[mode]?.edge?.[k] ?? t.edge?.[k];
		if (typeof c === 'string') out[v] = c;
	}
	// Particle parameters, read by ThemeParticles.svelte (0 pace: follow the theme motion).
	if (set('particles', 'drawMode')) out['--particles-draw'] = String(sectionValue(t, mode, 'particles', 'drawMode'));
	if (set('particles', 'pace')) out['--particles-pace'] = String(sectionValue(t, mode, 'particles', 'pace'));
	if (set('particles', 'orbMix')) out['--orb-mix'] = `${sectionValue(t, mode, 'particles', 'orbMix')}%`;
	const fish = fishOf(t, mode);
	if (fish) out['--particles-sprites'] = JSON.stringify(fish);
	const hat = hatOf(t, mode);
	if (hat) {
		out['--logo-hat'] = `url(${JSON.stringify(hat.anim)})`;
		out['--logo-hat-still'] = `url(${JSON.stringify(hat.still)})`;
	}
	for (const k of ['ok', 'wait', 'fail', 'info']) {
		out[`--${k}-text`] = formatColour(nudge(parseColour(pal[k])!, bgs, SCHEMA.minContrast));
	}
	// The 17-colour plan. Words on accent buttons, toasts, badges, the switch thumb and shadows follow the palette.
	out['--text-on-red'] = 'var(--on-accent)';
	out['--inverse-text'] = 'var(--bg)';
	const okc = parseColour(pal.ok) ?? [31, 122, 53, 1];
	let okf = 88;
	while (okf > 30 && contrast([255, 255, 255, 1], [okc[0] * okf / 100, okc[1] * okf / 100, okc[2] * okf / 100, 1]) < 4.5) okf -= 2;
	out['--ok-fill'] = `color-mix(in srgb, ${pal.ok} ${okf}%, #000)`;
	out['--ok-fill-hover'] = `color-mix(in srgb, ${pal.ok} ${okf - 6}%, #000)`;
	out['--mark-have'] = 'var(--ok)'; out['--mark-dl'] = 'var(--info)'; out['--mark-ask'] = 'var(--wait)'; out['--mark-no'] = 'var(--fail)';
	out['--seg-thumb'] = mode === 'dark' ? 'var(--surface-3)' : 'var(--surface-1)';
	const sh = parseColour(out['--scrim']) ?? [0, 0, 0, 1];
	out['--shade'] = `rgb(${Math.round(sh[0])} ${Math.round(sh[1])} ${Math.round(sh[2])})`;
	return out;
}
