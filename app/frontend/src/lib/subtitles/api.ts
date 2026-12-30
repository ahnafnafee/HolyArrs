import { episodeCode } from '../core/episodes.ts';
import { appLocale, lang, t } from '#lib/core/i18n/i18n.svelte.ts';

export type HI = 'normal' | 'hi' | 'either';

export interface Want {
	language: string;
	hearing_impaired: HI;
	forced: boolean;
	// When nothing is found, translate one from this language with the owner's translator.
	translate_from?: string;
	// Search only for files without, or only with, audio in this language. Left out: always.
	audio?: 'missing' | 'present';
}

export interface Language {
	code: string;
	name: string;
}

export interface SubtitleSettings {
	languages: Want[];
	/** Null means shows use `languages` too. */
	show_languages: Want[] | null;
	search_movies: boolean;
	search_shows: boolean;
	pass_mark_movie: number;
	pass_mark_episode: number;
	use_built_in: boolean;
	ignore_picture_tracks: boolean;
	hi_suffix: 'hi' | 'cc' | 'sdh';
	search_hours: number;
	better: boolean;
	better_hours: number;
	better_days: number;
	batch: number;
	adaptive: boolean;
	sync_from_fps: number;
	sync_to_fps: number;
	sync_step_ms: number;
	// Cleanup steps per language; "*" is every other language.
	clean: Record<string, CleanSteps>;
}

// The cleanup steps run on every subtitle HolyArrs saves.
export interface CleanSteps {
	ads: boolean;
	hi: boolean;
	tags: boolean;
	emoji: boolean;
	ocr: boolean;
	caps: boolean;
	spacing: boolean;
	overlap: boolean;
}

export interface SiteLimits {
	gap_ms: number;
	per_window: number;
	window_seconds: number;
	downloads_per_day: number;
}

export interface SiteView {
	ID: number;
	name: string;
	kind: string;
	url: string;
	state: 'enabled' | 'paused' | 'disabled';
	pause_reason: string | null;
	paused_until: string | null;
	// What the site answered to the call that paused it; missing when it said nothing.
	pause_said?: string | null;
	failures: number;
	limits: SiteLimits;
	downloads_today: number;
	allow_local_network: boolean;
	priority: number;
	machine_made?: boolean;
	has_account: boolean;
}

export interface SiteKind {
	kind: string;
	name: string;
	default_url?: string;
	movies: boolean;
	shows: boolean;
	needs_account: boolean;
	account?: ('username' | 'password' | 'api_key')[];
	note?: string;
	default_off?: boolean;
	later?: boolean;
}

export interface ScorePart {
	name: string;
	points: number;
	matched: boolean;
	// Scores saved by older versions have no state.
	state?: 'match' | 'mismatch' | 'unknown';
}

export interface SubtitleRow {
	ID: number;
	file_id: number;
	language: string;
	forced: boolean;
	hearing_impaired: boolean;
	place: 'built_in' | 'beside' | 'wish';
	codec?: string;
	relative_path?: string;
	site?: string;
	site_key?: string;
	score?: number;
	score_parts: ScorePart[];
	origin: 'found' | 'fetched' | 'by_hand';
	state: 'present' | 'replaced' | 'gone' | 'wanted' | 'none_good_enough';
	saved_at?: string;
	tries: number;
	next_try_at?: string;
	sync: Record<string, unknown>;
	// What made it when a person did not: a translation, whole or partial, a site's machine-made file, or a plugin site's file written from the audio.
	made?: 'translated' | 'translated_partial' | 'ai_translated' | 'machine_translated' | 'transcribed';
	// A built-in track stored as pictures, which cannot be translated.
	picture?: boolean;
	track_index?: number;
}

export interface Translator {
	kind: '' | 'openai' | 'lingarr';
	url: string;
	model: string;
	has_key: boolean;
	built_in_auto: boolean;
}

export interface TranslatorForm extends Translator {
	key: string;
	clear_key: boolean;
}

export interface Resolved {
	languages: Want[];
	from: 'episode' | 'version' | 'title' | 'default' | string;
}

export interface WishRow {
	ID: number;
	title_id: number;
	version_id?: number;
	item_id?: number;
	languages: Want[];
}

export interface SubtitleFile {
	file_id: number;
	item_id: number;
	version_id: number;
	version_label?: string;
	relative_path: string;
	wish: Resolved;
	subtitles: SubtitleRow[];
}

export interface TitleSubtitles {
	wishes: WishRow[];
	files: SubtitleFile[];
}

export interface Candidate {
	site: string;
	key: string;
	language: string;
	hearing_impaired: boolean;
	forced: boolean;
	release_names?: string[];
	title?: string;
	year?: number;
	season?: number;
	episode?: number;
	uploader?: string;
	trusted?: boolean;
	downloads?: number;
	format?: string;
	machine_made?: 'ai_translated' | 'machine_translated' | 'transcribed';
	score: { total: number; parts: ScorePart[]; refused?: string };
}

export interface Outcome {
	want: Want;
	result: string;
	path?: string;
	score?: number;
	site?: string;
	reason?: string;
	choices?: Candidate[];
	covered?: { place: string; picture?: boolean }[];
}

export interface Choices {
	file_id: number;
	outcomes: Outcome[];
	sites_asked: string[];
}

export interface MissingRow {
	file_id: number;
	item_id: number;
	title_id: number;
	title: string;
	kind: 'movie' | 'episode';
	season?: number;
	episode?: number;
	language: string;
	forced: boolean;
	hearing_impaired: boolean;
	state: 'wanted' | 'none_good_enough';
	tries: number;
	next_try_at?: string;
}

export interface MissingTitle {
	id: number;
	name: string;
	kind: string;
	count: number;
	year?: number;
}

export interface SiteForm {
	kind: string;
	name: string;
	url: string;
	priority: number;
	allow_local_network: boolean;
	enabled: boolean;
	limits: SiteLimits;
	username: string;
	password: string;
	api_key: string;
	machine_made: boolean;
}

// These word lists use getters, so each line follows the language picked when it is read.
export const hiWords: Record<HI, string> = {
	get normal() { return t('subtitles.hi.normal'); },
	get hi() { return t('subtitles.hi.only'); },
	get either() { return t('subtitles.hi.either'); }
};

export const pauseWords: Record<string, string> = {
	get down() { return t('subtitles.pause.down'); },
	get rate_limited() { return t('subtitles.pause.rateLimited'); },
	get refused() { return t('subtitles.pause.refused'); },
	get download_limit() { return t('subtitles.pause.downloadLimit'); },
	get login_refused() { return t('subtitles.pause.loginRefused'); },
	get blocked() { return t('subtitles.pause.blocked'); },
	get unreadable() { return t('subtitles.pause.unreadable'); }
};

export const accountWords: Record<string, string> = {
	get username() { return t('subtitles.account.username'); },
	get password() { return t('subtitles.account.passwordLabel'); },
	get api_key() { return t('subtitles.account.apiKeyLabel'); }
};

export const partWords: Record<string, string> = {
	get name() { return t('subtitles.part.name'); },
	get year() { return t('subtitles.part.year'); },
	get season() { return t('subtitles.part.season'); },
	get episode() { return t('subtitles.part.episode'); },
	get group() { return t('subtitles.part.group'); },
	get source() { return t('subtitles.part.source'); },
	get resolution() { return t('subtitles.part.resolution'); },
	get codec() { return t('subtitles.part.codec'); },
	get audio() { return t('subtitles.part.audio'); },
	get edition() { return t('subtitles.part.edition'); },
	get as_wished() { return t('subtitles.part.asWished'); },
	get trusted() { return t('subtitles.part.trusted'); },
	get sync() { return t('subtitles.part.sync'); }
};

// Codes Intl does not read as they are ("zh-yue" is Cantonese).
const intlCode: Record<string, string> = { 'zh-yue': 'yue' };

/** A subtitle language's name in the app's language; English keeps the server's own name. */
export function langName(code: string, langs: Language[]): string {
	const server = langs.find((l) => l.code === code)?.name ?? code;
	if (lang.value === 'en' || !code) return server;
	try {
		const c = intlCode[code.toLowerCase()] ?? code;
		const name = new Intl.DisplayNames([appLocale() ?? 'en'], { type: 'language' }).of(c);
		return name && name.toLowerCase() !== c.toLowerCase() ? name : server;
	} catch {
		return server;
	}
}

/** The languages of a list to pick from, by their names in the app's language; English keeps the server's order. */
export function langChoices(langs: Language[]): Language[] {
	if (lang.value === 'en') return langs;
	return langs.map((l) => ({ code: l.code, name: langName(l.code, langs) })).sort((a, b) => a.name.localeCompare(b.name, appLocale()));
}

/** Titles to filter by, by the names shown; English keeps the server's order. */
export function titleChoices<T extends { name: string }>(titles: T[]): T[] {
	return lang.value === 'en' ? titles : titles.toSorted((a, b) => a.name.localeCompare(b.name, appLocale()));
}

// The title filter lists at most this many matches, so a page never holds every title.
export const TITLE_MATCHES = 50;

// Case, accents and punctuation aside, with & read as "and": "paperkite" finds
// Paper-Kite, "adas" finds Ada's Garden and "salt and stone" finds Salt & Stone.
const fold = (s: string) =>
	s
		.normalize('NFD')
		.replace(/\p{M}/gu, '')
		.toLowerCase()
		.replace(/&/g, ' and ')
		.replace(/[\p{P}\p{S}]/gu, '');

// The filter's titles in choice order, each with its folded name and year, as
// the options show them. Built once per list or language, so a keystroke only
// compares strings.
export type TitleIndex<T> = { title: T; key: string }[];
export function titleIndex<T extends { name: string; year?: number }>(titles: T[]): TitleIndex<T> {
	return titleChoices(titles).map((title) => ({ title, key: fold(title.year ? `${title.name} ${title.year}` : title.name) }));
}

// Titles whose name or year holds every typed word, folded as above (so the
// year's brackets do not count), in choice order; more says some were left out past max.
export function matchTitles<T>(index: TitleIndex<T>, q: string, max = TITLE_MATCHES): { shown: T[]; more: boolean } {
	const words = fold(q).split(/\s+/).filter(Boolean);
	const shown: T[] = [];
	for (const { title, key } of index) {
		if (!words.every((w) => key.includes(w))) continue;
		if (shown.length === max) return { shown, more: true };
		shown.push(title);
	}
	return { shown, more: false };
}

// soon runs run once, wait ms after the first call; calls while it waits join
// that run instead of putting it off, so a steady stream of calls still gets a
// run every wait.
export function oncePer(run: () => void, wait: number): { soon: () => void; stop: () => void } {
	let timer: ReturnType<typeof setTimeout> | undefined;
	return {
		soon() {
			if (timer !== undefined) return;
			timer = setTimeout(() => {
				timer = undefined;
				run();
			}, wait);
		},
		stop() {
			clearTimeout(timer);
			timer = undefined;
		}
	};
}

// Whether typed text holds anything to search for once folded: punctuation
// alone matches every title, so it picks none.
export function hasSearch(q: string): boolean {
	return fold(q).trim() !== '';
}

// The filter's options are All of them (0) and then the matches. When the
// matches change under the arrow keys, the place follows its title, and
// clears when that title has left the list.
export function followOption(active: number, before: { id: number }[], after: { id: number }[]): number {
	if (active <= 0) return active;
	const id = before[active - 1]?.id;
	const at = id === undefined ? -1 : after.findIndex((t) => t.id === id);
	return at < 0 ? -1 : at + 1;
}

// The title id at an option, 0 for All of them; undefined past the end.
export function optionTitle(active: number, shown: { id: number }[]): number | undefined {
	if (active < 0) return undefined;
	return active === 0 ? 0 : shown[active - 1]?.id;
}

export function wantLabel(w: Want, langs: Language[]): string {
	const parts = [langName(w.language, langs)];
	if (w.hearing_impaired === 'hi') parts.push(t('subtitles.want.hiOnly'));
	if (w.hearing_impaired === 'either') parts.push(t('subtitles.want.either'));
	if (w.forced) parts.push(t('subtitles.want.forcedOnly'));
	if (w.audio === 'missing') parts.push(t('subtitles.want.audioMissing', { name: parts[0] }));
	if (w.audio === 'present') parts.push(t('subtitles.want.audioPresent', { name: parts[0] }));
	return parts.join(', ');
}

export function wishLine(ws: Want[], langs: Language[]): string {
	return ws.length ? ws.map((w) => wantLabel(w, langs)).join(' · ') : t('subtitles.want.none');
}

export function fromWords(from: string, movie: boolean): string {
	switch (from) {
		case 'episode':
			return t('subtitles.from.episode');
		case 'version':
			return t('subtitles.from.version');
		case 'title':
			return movie ? t('subtitles.from.movie') : t('subtitles.from.show');
		case 'off':
			return movie ? t('subtitles.from.offMovies') : t('subtitles.from.offShows');
		default:
			return t('subtitles.from.default');
	}
}

export function wishProblem(ws: Want[]): string {
	if (ws.length > 10) return t('subtitles.problem.tooMany');
	const seen = new Set<string>();
	for (const w of ws) {
		if (!w.language) return t('subtitles.problem.pick');
		const k = `${w.language}|${w.forced}`;
		if (seen.has(k)) return t('subtitles.problem.twice');
		seen.add(k);
	}
	return '';
}

export function kindLabel(s: Pick<SubtitleRow, 'hearing_impaired' | 'forced'>): string {
	if (s.forced) return t('subtitles.kind.forced');
	if (s.hearing_impaired) return t('subtitles.kind.hi');
	return t('subtitles.kind.normal');
}

export function sourceLabel(s: Pick<SubtitleRow, 'place' | 'origin' | 'site' | 'codec'>): string {
	if (s.place === 'built_in') return s.codec ? t('subtitles.source.insideCodec', { codec: s.codec }) : t('subtitles.source.inside');
	if (s.origin === 'found') return t('subtitles.source.found');
	if (s.origin === 'by_hand') return s.site ? t('subtitles.source.handFrom', { site: s.site }) : t('subtitles.source.hand');
	return s.site ? t('subtitles.source.from', { site: s.site }) : t('subtitles.source.saved');
}

export function ours(s: Pick<SubtitleRow, 'place' | 'origin' | 'state'>): boolean {
	return s.place === 'beside' && s.state === 'present' && (s.origin === 'fetched' || s.origin === 'by_hand');
}

// An SRT another app left beside the video, such as Bazarr's: Clean works on it only when the owner asks.
export function foundSrt(s: Pick<SubtitleRow, 'place' | 'origin' | 'state' | 'relative_path'>): boolean {
	return s.place === 'beside' && s.state === 'present' && s.origin === 'found' && !!s.relative_path?.toLowerCase().endsWith('.srt');
}

export function present(rows: SubtitleRow[]): SubtitleRow[] {
	const order = { built_in: 0, beside: 1, wish: 2 };
	return rows.filter((r) => r.state === 'present').sort((a, b) => order[a.place] - order[b.place] || a.language.localeCompare(b.language));
}

export function missing(rows: SubtitleRow[]): SubtitleRow[] {
	return rows.filter((r) => r.place === 'wish' && (r.state === 'wanted' || r.state === 'none_good_enough'));
}

export function missingWords(r: Pick<SubtitleRow, 'state' | 'tries'> & { next_try_at?: string }, when: (s: string) => string): string {
	if (r.state === 'none_good_enough') {
		const next = r.next_try_at ? t('subtitles.missing.next', { when: when(r.next_try_at) }) : '';
		return t(r.tries === 1 ? 'subtitles.missing.noneGood.one' : 'subtitles.missing.noneGood.other', { count: r.tries }) + next;
	}
	return r.tries ? t(r.tries === 1 ? 'subtitles.missing.notFound.one' : 'subtitles.missing.notFound.other', { count: r.tries }) : t('subtitles.missing.notLooked');
}

export function fileName(p: string | undefined): string {
	if (!p) return '';
	const i = p.lastIndexOf('/');
	return i < 0 ? p : p.slice(i + 1);
}

export function missingName(r: Pick<MissingRow, 'title' | 'kind' | 'season' | 'episode'>): string {
	if (r.kind === 'episode' && r.season !== undefined && r.episode !== undefined) return `${r.title} ${episodeCode(r.season, r.episode)}`;
	return r.title;
}

export function missingQuery(f: { language?: string; kind?: string; title?: number }, limit: number, offset: number): string {
	const q = new URLSearchParams();
	if (f.language) q.set('language', f.language);
	if (f.kind) q.set('kind', f.kind);
	if (f.title) q.set('title', String(f.title));
	q.set('limit', String(limit));
	if (offset) q.set('offset', String(offset));
	return q.toString();
}

export function siteState(s: Pick<SiteView, 'state' | 'pause_reason' | 'paused_until' | 'pause_said' | 'has_account'>, k: SiteKind | undefined, when: (s: string) => string): { label: string; text: string; tone: 'ok' | 'wait' | 'fail' | 'idle' } {
	if (k?.needs_account && !s.has_account) return { label: t('subtitles.site.needsAccount'), text: t('subtitles.site.needsAccountText'), tone: 'fail' };
	if (s.state === 'disabled') return { label: t('subtitles.site.paused'), text: t('subtitles.site.pausedText'), tone: 'idle' };
	if (s.state === 'paused') {
		const why = (s.pause_reason && pauseWords[s.pause_reason]) || t('subtitles.pause.failed');
		let text = s.paused_until ? t('subtitles.site.restingUntil', { when: when(s.paused_until), why }) : t('subtitles.site.restingText', { why });
		if (s.pause_said) text += ' ' + t('subtitles.site.siteSaid', { said: s.pause_said });
		return { label: t('subtitles.site.resting'), text, tone: 'wait' };
	}
	return { label: t('subtitles.site.on'), text: t('subtitles.site.onText'), tone: 'ok' };
}

export function kindCovers(k: Pick<SiteKind, 'movies' | 'shows'>): string {
	if (k.movies && k.shows) return t('subtitles.covers.both');
	return k.movies ? t('subtitles.covers.movies') : t('subtitles.covers.shows');
}

export function siteForm(k: SiteKind, s?: SiteView): SiteForm {
	return {
		kind: k.kind,
		name: s?.name ?? k.name,
		// A plugin site is reached as plugin:// and the plugin's id.
		url: s?.url ?? k.default_url ?? (k.kind === 'plugin' ? 'plugin://' : 'http://'),
		priority: s?.priority ?? 25,
		allow_local_network: s?.allow_local_network ?? false,
		enabled: s ? s.state !== 'disabled' : !k.default_off,
		limits: s ? { ...s.limits } : { gap_ms: 1000, per_window: 60, window_seconds: 3600, downloads_per_day: 0 },
		username: '',
		password: '',
		api_key: '',
		// All a plugin site offers is machine-made, so it starts with the switch on.
		machine_made: s?.machine_made ?? k.kind === 'plugin'
	};
}

export function siteBody(f: SiteForm): Record<string, unknown> {
	const b: Record<string, unknown> = {
		kind: f.kind,
		name: f.name.trim(),
		url: f.url.trim(),
		priority: Number(f.priority),
		allow_local_network: f.allow_local_network,
		enabled: f.enabled,
		machine_made: f.machine_made,
		limits: {
			gap_ms: Number(f.limits.gap_ms),
			per_window: Number(f.limits.per_window),
			window_seconds: Number(f.limits.window_seconds),
			downloads_per_day: Number(f.limits.downloads_per_day)
		}
	};
	for (const k of ['username', 'password', 'api_key'] as const) if (f[k]) b[k] = f[k];
	return b;
}

export function accountMissing(k: SiteKind, f: SiteForm, hasAccount: boolean): string[] {
	if (!k.needs_account) return [];
	const typed = (k.account ?? []).filter((a) => f[a]);
	if (hasAccount && typed.length === 0) return [];
	return (k.account ?? []).filter((a) => !f[a]);
}

export function scoreLines(parts: ScorePart[]): { text: string; matched: boolean }[] {
	const line = (p: ScorePart) => {
		if (p.name === 'hash') return t('subtitles.score.hash');
		const part = partWords[p.name] ?? p.name;
		if (p.matched) return t('subtitles.score.matches', { points: p.points, part });
		if (p.state !== 'unknown') return t('subtitles.score.noMatch', { part });
		return p.points ? t('subtitles.score.unknownPoints', { points: p.points, part }) : t('subtitles.score.unknown', { part });
	};
	const out = parts.map((p) => ({ text: line(p), matched: p.matched }));
	return out.sort((a, b) => Number(b.matched) - Number(a.matched));
}
export function passes(score: number, passMark: number): boolean {
	return score >= passMark;
}

export function syncBody(offsetMs: number, fps: { on: boolean; from: number; to: number }): { offset_ms?: number; from_fps?: number; to_fps?: number } {
	const b: { offset_ms?: number; from_fps?: number; to_fps?: number } = {};
	if (offsetMs) b.offset_ms = Math.round(offsetMs);
	if (fps.on && fps.from && fps.to && fps.from !== fps.to) {
		b.from_fps = Number(fps.from);
		b.to_fps = Number(fps.to);
	}
	return b;
}

// A Sync fix can be undone while the text from before waits in the holding folder; the server checks it is still there.
export function canUndoSync(s: Pick<SubtitleRow, 'sync'>): boolean {
	const o = s.sync?.original;
	return typeof o === 'string' && o !== '';
}

export function offsetWords(ms: number): string {
	if (!ms) return t('subtitles.offset.none');
	const s = Math.abs(ms) / 1000;
	return t(`subtitles.offset.${ms > 0 ? 'later' : 'earlier'}.${s === 1 ? 'one' : 'other'}`, { s });
}

export function jobsDone(ids: number[], states: Record<number, string>): number {
	return ids.filter((id) => ['done', 'failed', 'cancelled'].includes(states[id] ?? '')).length;
}

// What made a subtitle when no person did, or '' for a person's file.
export function madeLabel(made: SubtitleRow['made']): string {
	switch (made) {
		case 'translated':
			return t('subtitles.made.translated');
		case 'translated_partial':
			return t('subtitles.made.partial');
		case 'ai_translated':
			return t('subtitles.made.ai');
		case 'machine_translated':
			return t('subtitles.made.machine');
		case 'transcribed':
			return t('subtitles.made.transcribed');
	}
	return '';
}

// The subtitles a missing language can be translated from: text files beside
// the video and text tracks inside it, in another language.
export function translateSources(rows: SubtitleRow[], language: string): SubtitleRow[] {
	return present(rows).filter(
		(r) => r.language !== language && !r.picture && ((r.place === 'beside' && !!r.relative_path) || (r.place === 'built_in' && r.track_index !== undefined && r.track_index !== null))
	);
}

export function translateBody(m: Pick<SubtitleRow, 'language' | 'forced'>, src: SubtitleRow): Record<string, unknown> {
	const b: Record<string, unknown> = { language: m.language, from: src.language };
	if (m.forced) b.forced = true;
	if (src.place === 'built_in') {
		b.source = 'built_in';
		b.track = src.track_index;
	} else {
		b.source = 'beside';
		b.path = src.relative_path;
	}
	return b;
}

// Only the fields the translator keeps; a typed key is sent, an empty one keeps the stored key.
export function translatorBody(f: TranslatorForm): Record<string, unknown> {
	const b: Record<string, unknown> = { kind: f.kind, url: f.url.trim(), model: f.kind === 'openai' ? f.model.trim() : '', built_in_auto: f.built_in_auto };
	if (f.key.trim()) b.key = f.key.trim();
	else if (f.clear_key) b.clear_key = true;
	return b;
}
