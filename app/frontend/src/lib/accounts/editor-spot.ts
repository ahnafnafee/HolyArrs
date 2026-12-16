// Finds where one theme colour is used in the editor's live preview, so hovering a colour can ring and zoom those parts.
// Each element's look is read, the colour is swapped for a test value, read again and put back before anything paints;
// whatever changed uses that colour. Positions are in the preview's own 1280 x 720 page.
import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { SCHEMA } from './theme-file.ts';

export type Rect = { x: number; y: number; w: number; h: number; label: string };
export type SpotResult = { spots: Rect[]; none: boolean };

const PART: [RegExp, string][] = [
	[/tank|sky|backdrop/, 'background'], [/\btone\b/, 'dot'], [/\bsec\b/, 'section'], [/ui-seg/, 'switch'], [/ui-btn|ui-ibtn/, 'button'],
	[/\bgo\b/, 'arrow'], [/\bdiv\b/, 'divider'], [/\bshell\b/, 'page'], [/\btile\b/, 'tile'], [/ui-sbi/, 'nav'], [/\bcount\b/, 'badge'],
	[/\bfind\b/, 'search'], [/ui-topbar|\bbar\b/, 'topbar'], [/amenu/, 'alerts'], [/arow/, 'alertRow'], [/spill/, 'pill'], [/sdot|bdot/, 'dot'],
	[/alink/, 'link'], [/atime/, 'time'], [/afoot/, 'divider'], [/\bbell\b/, 'bell'], [/ui-sidebar/, 'sidebar'], [/shelf/i, 'row'],
	[/wide|card/i, 'card'], [/\bpage\b/, 'page'], [/pill/, 'highlight'], [/\bic\b/, 'icon'], [/label/, 'label']
];
// Part ids, never shown: the label is looked up when the spot is drawn.
function partId(e: Element): string {
	const tag = e.closest('[data-part]')?.getAttribute('data-part');
	if (tag) return tag;
	const c = typeof e.className === 'string' ? e.className : (e.getAttribute('class') ?? '');
	for (const [re, n] of PART) if (re.test(c)) return n;
	if (/^H\d$/.test(e.tagName)) return 'heading';
	return e.parentElement && e.parentElement.tagName !== 'BODY' ? partId(e.parentElement) : 'part';
}
export const partLabel = (id: string) => t('accounts.theme.part.' + id);

const one = (c: CSSStyleDeclaration) => c.color + c.backgroundColor + c.backgroundImage + c.borderTopColor + c.borderBottomColor + c.borderLeftColor + c.boxShadow + c.outlineColor + c.fill + c.stroke + c.textDecorationColor;
const look = (e: Element) => one(getComputedStyle(e)) + one(getComputedStyle(e, '::before')) + one(getComputedStyle(e, '::after'));
const TEST = 'rgb(1, 254, 3)';

// Swap the colour (and the shades made from it) for a test value, see what changed, put it back before anything paints.
function probe(root: HTMLElement, els: Element[], key: string): Element[] {
	root.classList.add('tmini-probe');
	const before = els.map(look);
	const own = SCHEMA.palette as readonly string[];
	const names = [...root.style].filter((n) => n === '--' + key || (n.startsWith('--' + key + '-') && !own.includes(n.slice(2))));
	const was = names.map((n) => root.style.getPropertyValue(n));
	const raw = root.style.getPropertyValue('--' + key).trim();
	names.forEach((n, i) => root.style.setProperty(n, n === '--' + key || !raw ? TEST : was[i].split(raw).join(TEST)));
	const hit = els.filter((e, i) => look(e) !== before[i]);
	names.forEach((n, i) => root.style.setProperty(n, was[i]));
	void getComputedStyle(root).color;
	root.classList.remove('tmini-probe');
	return hit;
}
// Only the outermost of a run of changed elements gets the ring, so text inside a lit button isn't ringed again.
const outer = (hit: Element[], root: Element) => {
	const set = new Set(hit);
	return hit.filter((e) => e !== root && !(e.parentElement && set.has(e.parentElement) && e.parentElement !== root));
};
// Only parts a person can see count: not hidden, not see-through.
const seen = (e: Element) => (e as HTMLElement).checkVisibility?.({ visibilityProperty: true, opacityProperty: true } as CheckVisibilityOptions) ?? true;
// Where a colour reads best, when it is used in several places.
const LIKES: Record<string, RegExp> = { 'surface-1': /tile|card/, ok: /pill/, fail: /pill/, wait: /pill/, info: /pill/, text: /heading|tile|card/ };
const wholePage = (r: Rect) => /^(background|snow|particles|page)$/.test(r.label);

/** Rings the parts of the stage that use key and returns up to three of them, the best one first. An empty key clears. */
export function spotIn(stage: HTMLElement, key: string): SpotResult {
	stage.querySelectorAll('.tmini-hl').forEach((e) => e.classList.remove('tmini-hl'));
	stage.classList.toggle('tmini-dim', !!key);
	if (!key) return { spots: [], none: false };
	const sr = stage.getBoundingClientRect(), k = sr.width / 1280;
	const inFrame = (e: Element) => { const r = e.getBoundingClientRect(); return r.right > sr.left + 1 && r.left < sr.right - 1 && r.bottom > sr.top + 1 && r.top < sr.bottom - 1; };
	const hit = probe(stage, [stage, ...stage.querySelectorAll<HTMLElement>('*')], key).filter((e) => e === stage || (seen(e) && inFrame(e)));
	outer(hit, stage).forEach((e) => e.classList.add('tmini-hl'));
	const rs: (Rect & { a: number })[] = [];
	// Tiny parts (status dots, 1px lines) get a frame of at least 48 x 32 so the close-up still has something to show.
	const MINW = 48, MINH = 32;
	for (const e of hit) {
		if (e === stage) continue;
		const r = e.getBoundingClientRect();
		if (!r.width || !r.height) continue;
		let x = Math.max(0, (r.left - sr.left) / k), y = Math.max(0, (r.top - sr.top) / k);
		let w = Math.min(1280, (r.right - sr.left) / k) - x, h = Math.min(720, (r.bottom - sr.top) / k) - y;
		if (w <= 0 || h <= 0) continue;
		const a = w * h;
		if (w < MINW) { x = Math.max(0, x - (MINW - w) / 2); w = MINW; }
		if (h < MINH) { y = Math.max(0, y - (MINH - h) / 2); h = MINH; }
		rs.push({ x, y, w, h, a, label: partId(e) });
	}
	// The main spot: the biggest part that isn't the whole page (the page colour goes to the page); then up to two more of a different kind.
	rs.sort((p, q) => q.a - p.a);
	const likes = LIKES[key];
	const fits = rs.filter((r) => r.a < 1280 * 720 * 0.5 && !wholePage(r));
	const pref = key === 'bg' ? rs.filter(wholePage) : [...fits.filter((r) => likes?.test(r.label)), ...fits.filter((r) => !likes?.test(r.label))];
	const ordered = [...pref, ...rs.filter((r) => !pref.includes(r))];
	const kinds = new Set<string>(), picked: Rect[] = [];
	for (const r of ordered) if (!kinds.has(r.label)) { kinds.add(r.label); picked.push(r); }
	for (const r of ordered) if (picked.length < 3 && !picked.includes(r)) picked.push(r);
	if (key === 'bg' && picked[0]) picked[0] = { ...picked[0], x: 0, y: 0, w: 1280, h: 720, label: 'page' };
	return { spots: picked, none: !hit.length };
}

/** The close-up transform: the page drawn W wide inside a W x H box, magnified to fit the part (1.2x to 3x), centred on it. */
export function zoomTo(W: number, H: number, pw: number, f: Rect | null): string {
	if (!f || !W || !pw) return 'none';
	const m = Math.max(1.2, Math.min(3, Math.min(W / ((f.w * pw) / 1280), H / ((f.h * pw) / 1280)) / 1.15));
	const z = (m * pw) / W, s = W / 1280;
	return `translate(${W / 2 - (f.x + f.w / 2) * s * z}px, ${H / 2 - (f.y + f.h / 2) * s * z}px) scale(${z})`;
}
