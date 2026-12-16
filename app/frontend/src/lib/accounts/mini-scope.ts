// Lets a theme apply to one element (a Themes card) instead of the whole page. The app's theme rules are written for
// <html> (":root[data-frosted] .card", "[data-theme='dark'] …"). Once per stylesheet, every such rule gets a copy for ".tmini-scope"
// (the card's root, which carries that theme's values and switches), and the page's own rule is kept out of the cards, so the theme
// in use never leaks into a card and a card never leaks into the page.
import { paint, pickMode } from './theme-apply.ts';
import { FLAGS } from './theme-apply.ts';
import type { ThemeFile } from './theme-file.ts';

export const SCOPE = 'tmini-scope';
const kebab = (s: string) => s.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`);
// The theme's own switches (and the particle idle flag the cards set themselves); data-motion, data-look and the like stay the page's.
const THEME_ATTRS = ['data-theme', 'data-particles-idle', ...FLAGS.map((f) => `data-${kebab(f)}`)];
const themeAttr = (s: string) => THEME_ATTRS.some((a) => new RegExp(`\\[${a}(?=[\\]=~|^$*])`).test(s));

const done = new WeakSet<CSSStyleSheet>();
let copies: CSSStyleSheet | null = null;

// Top-level commas only (":not(a, b)" stays one piece).
function split(sel: string): string[] {
	const out: string[] = [];
	let depth = 0, from = 0;
	for (let i = 0; i < sel.length; i++) {
		const c = sel[i];
		if (c === '(' || c === '[') depth++;
		else if (c === ')' || c === ']') depth--;
		else if (c === ',' && depth === 0) (out.push(sel.slice(from, i).trim()), (from = i + 1));
	}
	out.push(sel.slice(from).trim());
	return out;
}
// "a b::before" → "a b:not(.tmini-scope *)::before"
function exclude(s: string): string {
	const m = /(::[\w-]+(?:\([^)]*\))?)$/.exec(s);
	return m ? `${s.slice(0, m.index)}:not(.${SCOPE} *)${m[1]}` : `${s}:not(.${SCOPE} *)`;
}
const ROOT = /^(?::root|html)((?::root)*)((?:\[[^\]]*\]|:not\((?:[^()]|\([^()]*\))*\))*)([\s\S]*)$/;

/** One selector: [the page's version, the card's copy or null]. */
function rewrite(s: string): [string, string | null] {
	const m = ROOT.exec(s);
	if (m) {
		const attrs = m[2], rest = m[3];
		if (attrs && !themeAttr(attrs)) return [s, null];
		const copy = `.${SCOPE}${attrs}${rest}`;
		// A rule for <html> itself (variables) cannot reach into a card: the card's copy of the plain :root rules sets them again.
		return [attrs && rest.trim() ? exclude(s) : s, copy];
	}
	if (/^\[data-theme/.test(s)) {
		const rest = s.replace(/^\[data-theme[^\]]*\]/, '');
		return [rest.trim() ? exclude(s) : s, `.${SCOPE}${s}`];
	}
	return [s, null];
}

function wrap(rule: CSSRule, text: string): string {
	for (let p = rule.parentRule; p; p = p.parentRule) {
		if (p instanceof CSSMediaRule) text = `@media ${p.conditionText}{${text}}`;
		else if (p instanceof CSSSupportsRule) text = `@supports ${p.conditionText}{${text}}`;
		else if (typeof CSSContainerRule !== 'undefined' && p instanceof CSSContainerRule) text = `@container ${(p as CSSContainerRule).containerName ?? ''} ${(p as CSSContainerRule).containerQuery ?? p.conditionText}{${text}}`;
		else if (typeof CSSLayerBlockRule !== 'undefined' && p instanceof CSSLayerBlockRule) text = `@layer ${p.name}{${text}}`;
	}
	return text;
}

// A card is always a 1280×720 laptop screen, whatever the real screen is. A screen-size rule (@media (max-width: 767px) …) is kept
// out of the cards, and when it holds at 1280×720 a copy goes into every card without the screen test.
export const CARD_W = 1280, CARD_H = 720;
// A size test, as the browser writes it back: "(max-width: 767px)" or "(width <= 767px)".
const SIZE = /^\((?:(min|max)-(width|height)\s*:\s*([\d.]+)px|(width|height)\s*(>=|<=|>|<)\s*([\d.]+)px)\)$/;
const SIZE_ANY = /width|height|aspect|orientation/;
/** The size part of a media test at the card's size: holds or not, and what is left to test; null when it cannot be read. */
function atCard(cond: string): { holds: boolean; rest: string } | null {
	if (!SIZE_ANY.test(cond) || /,|\bor\b|\bnot\b|only/.test(cond)) return null;
	let holds = true;
	const rest: string[] = [];
	for (const raw of cond.split(/\s+and\s+/)) {
		const part = raw.trim();
		const m = SIZE.exec(part);
		if (!m) {
			if (SIZE_ANY.test(part)) return null;
			rest.push(part);
			continue;
		}
		const dim = m[2] ?? m[4], n = Number(m[3] ?? m[6]);
		const op = m[1] === 'min' ? '>=' : m[1] === 'max' ? '<=' : m[5];
		const v = dim === 'width' ? CARD_W : CARD_H;
		const ok = op === '>=' ? v >= n : op === '<=' ? v <= n : op === '>' ? v > n : v < n;
		if (!ok) holds = false;
	}
	return { holds, rest: rest.join(' and ') };
}
function sized(list: CSSRuleList, holds: boolean, rest: string, out: string[], outer: CSSRule) {
	for (const r of Array.from(list)) {
		if (r instanceof CSSStyleRule) {
			const parts = split(r.selectorText);
			r.selectorText = parts.map((x) => (ROOT.test(x) && !ROOT.exec(x)![3].trim() ? x : exclude(x))).join(', ');
			if (!holds) continue;
			const cp = parts.map((x) => rewrite(x)[1] ?? (ROOT.test(x) ? `.${SCOPE}${ROOT.exec(x)![2]}${ROOT.exec(x)![3]}` : `.${SCOPE} ${x}`));
			const text = `${cp.join(', ')}{${r.style.cssText}}`;
			out.push(wrap(outer, rest ? `@media ${rest}{${text}}` : text));
		} else if ('cssRules' in r) {
			try { sized((r as CSSGroupingRule).cssRules, holds, rest, out, outer); } catch { /* not readable */ }
		}
	}
}

function walk(list: CSSRuleList, out: string[]) {
	for (const r of Array.from(list)) {
		const card = r instanceof CSSMediaRule ? atCard(r.conditionText) : null;
		if (card) {
			sized((r as CSSMediaRule).cssRules, card.holds, card.rest, out, r);
			continue;
		}
		if (r instanceof CSSStyleRule) {
			const sel = r.selectorText;
			if (!(sel.includes(':root') || sel.includes('html') || sel.includes('[data-theme'))) continue;
			const parts = split(sel).map(rewrite);
			const cp = parts.map((p) => p[1]).filter((x): x is string => !!x);
			if (!cp.length) continue;
			const page = parts.map((p) => p[0]).join(', ');
			if (page !== sel) r.selectorText = page;
			out.push(wrap(r, `${cp.join(', ')}{${r.style.cssText}}`));
		} else if ('cssRules' in r && !(r instanceof CSSStyleRule)) {
			try { walk((r as CSSGroupingRule).cssRules, out); } catch { /* not readable */ }
		}
	}
}

/** Scopes every stylesheet not seen yet; cheap to call again (only new sheets are read). */
export function ensureScope() {
	if (!copies) {
		copies = new CSSStyleSheet();
		document.adoptedStyleSheets = [...document.adoptedStyleSheets, copies];
		// Sheets that arrive later (a component's styles, a hot reload) are scoped too.
		new MutationObserver(() => ensureScope()).observe(document.head, { childList: true, subtree: true, characterData: true });
	}
	const out: string[] = [];
	for (const sh of Array.from(document.styleSheets)) {
		if (done.has(sh)) continue;
		let rules: CSSRuleList;
		try { rules = sh.cssRules; } catch { continue; }
		done.add(sh);
		walk(rules, out);
	}
	for (const t of out) {
		try { copies.insertRule(t, copies.cssRules.length); } catch { /* a rule this browser does not take */ }
	}
}

/** Puts a theme on one card root: its values, mode and switches (never the page's meta colour). */
export function paintCard(el: HTMLElement, file: ThemeFile, want: 'light' | 'dark' | 'system' = 'system') {
	const sys = matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
	const mode = pickMode(file, want, sys);
	const p = paint(file);
	for (const name of [...el.style]) if (name.startsWith('--')) el.style.removeProperty(name);
	for (const [k, v] of Object.entries(p.vars[mode] ?? {})) el.style.setProperty(k, v);
	el.classList.add(SCOPE);
	el.dataset.theme = mode;
	for (const k of FLAGS) delete el.dataset[k];
	for (const [k, v] of Object.entries(p.flags)) el.dataset[k] = v;
	if (p.font && !document.fonts.check(`16px '${p.font.family}'`)) {
		const f = new FontFace(p.font.family, `url(${JSON.stringify(p.font.url)})`, { display: 'swap' });
		f.load().then((ok) => document.fonts.add(ok)).catch(() => {});
	}
	return mode;
}
