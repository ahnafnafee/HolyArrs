// The theme as a plugin page gets it: resolved colours, corner radius, fonts, mode and name, nothing else.
// The kit HolyArrs puts into every plugin page (backend: plugins/hooks/page_theme.go) turns them into CSS variables.

export interface PageLook {
	mode: 'light' | 'dark';
	/** The theme's name; "Custom" for one the person made, so words they typed never reach a plugin. */
	name: string;
	/** False for the default theme, where pages keep looking as they always did. */
	custom: boolean;
	colors: Record<string, string>;
	radius: string;
	font: string;
	titleFont: string;
}

const COLOURS: Record<string, string> = {
	bg: '--bg', surface: '--surface-1', surface2: '--surface-2', surface3: '--surface-3',
	line: '--line', lineStrong: '--line-strong', text: '--text', muted: '--text-muted',
	accent: '--accent', accentFill: '--accent-fill', accentText: '--accent-text', onAccent: '--on-accent',
	good: '--ok', warn: '--wait', bad: '--fail', info: '--info'
};

const COLOUR = /^(?:#[0-9a-f]{3,8}|(?:rgba?\(|color\(srgb )[0-9.e+\-%,/ ]{1,80}\))$/i;
const FONT = /^[A-Za-z0-9 ,'"_-]{1,300}$/;

/** Only values shaped like a colour, a size or a list of font names; anything else is left out. */
export function checkedLook(raw: PageLook): PageLook {
	return {
		mode: raw.mode === 'dark' ? 'dark' : 'light',
		name: raw.name.slice(0, 60),
		custom: raw.custom,
		colors: Object.fromEntries(Object.entries(raw.colors).filter(([k, v]) => k in COLOURS && COLOUR.test(v))),
		radius: /^\d{1,3}(\.\d{1,3})?px$/.test(raw.radius) ? raw.radius : '',
		font: FONT.test(raw.font) ? raw.font : '',
		titleFont: FONT.test(raw.titleFont) ? raw.titleFont : ''
	};
}

/** Reads the theme showing on <html> now. `name` is the built-in theme's name, if it is one. */
export function pageLook(name: string | undefined): PageLook {
	const root = document.documentElement;
	const css = getComputedStyle(root);
	// A probe works out color-mix() and var() the way the browser draws them.
	const probe = document.body.appendChild(document.createElement('i'));
	probe.style.display = 'none';
	const colors: Record<string, string> = {};
	for (const [key, v] of Object.entries(COLOURS)) {
		probe.style.color = `var(${v})`;
		colors[key] = getComputedStyle(probe).color;
	}
	probe.style.borderTopLeftRadius = 'var(--r-card)';
	const radius = getComputedStyle(probe).borderTopLeftRadius;
	probe.remove();
	return checkedLook({
		mode: root.dataset.theme === 'dark' ? 'dark' : 'light',
		name: name ?? 'Custom',
		// Only a theme other than the default writes palette values on <html> (theme-apply.ts paint).
		custom: root.style.getPropertyValue('--bg') !== '',
		colors,
		radius,
		font: css.getPropertyValue('--font-ui').trim(),
		titleFont: (css.getPropertyValue('--font-title') || css.getPropertyValue('--font-display')).trim()
	});
}

export interface PageFont {
	family: string;
	weight: string;
	style: string;
	range: string;
	data: ArrayBuffer;
}

const unquote = (s: string) => s.trim().replace(/^['"]|['"]$/g, '');

// The frame may not fetch HolyArrs' own files, so the app reads the theme's font files and hands over the bytes.
export async function pageFonts(look: PageLook): Promise<PageFont[]> {
	const want = new Set([look.font, look.titleFont].map((f) => unquote(f.split(',')[0] ?? '')).filter(Boolean));
	const found: Promise<PageFont | null>[] = [];
	for (const sheet of document.styleSheets) {
		let rules: CSSRuleList;
		try {
			rules = sheet.cssRules;
		} catch {
			continue;
		}
		for (const rule of rules) {
			if (!(rule instanceof CSSFontFaceRule)) continue;
			const family = unquote(rule.style.getPropertyValue('font-family'));
			const src = /url\(\s*["']?([^"')]+)/.exec(rule.style.getPropertyValue('src'))?.[1];
			if (!want.has(family) || !src) continue;
			const url = new URL(src, sheet.href ?? location.href);
			if (url.origin !== location.origin) continue;
			found.push(
				fetch(url)
					.then(async (r) => (r.ok ? { family, weight: rule.style.getPropertyValue('font-weight'), style: rule.style.getPropertyValue('font-style'), range: rule.style.getPropertyValue('unicode-range'), data: await r.arrayBuffer() } : null))
					.catch(() => null)
			);
		}
	}
	return (await Promise.all(found)).filter((f) => f !== null);
}
