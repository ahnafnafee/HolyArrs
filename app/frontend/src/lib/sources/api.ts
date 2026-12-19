import type { SourceHealth, SourceView } from './types.ts';
import type { Tone } from '../core/format.ts';
import { t } from '#lib/core/i18n/i18n.svelte.ts';

export interface SourceForm {
	name: string;
	format: 'torznab' | 'newznab' | 'rss' | 'site';
	// site is the built-in site a site Source reads.
	site: string;
	// site_user is the person's user id on a built-in site that asks for one beside the key.
	site_user: string;
	// site_login is how an IPTorrents Source signs in: user id + passkey, or a browser cookie.
	site_login: 'passkey' | 'cookie';
	// site_agent is the browser user agent sent with the cookie.
	site_agent: string;
	protocol: 'torrent' | 'usenet';
	url: string;
	api_key: string;
	feed: boolean;
	auto_search: boolean;
	hand_search: boolean;
	kinds: string[];
	min_seeders: number;
	freeleech_only: boolean;
	priority: number;
	searches_per_window: number;
	// grabs_per_window is kept as it came: the form has no field for it, and saving must not clear it.
	grabs_per_window: number;
	window_hours: number;
	gap_ms: number;
	timeout_s: number;
	// Seed goal: empty is unset. Times are hours, as on the Downloader.
	seed_ratio: number | '' | null;
	seed_hours: number | '' | null;
	pack_hours: number | '' | null;
	allow_local_network: boolean;
	proxy: string;
	proxy_password: string;
	proxy_allow_local_network: boolean;
	tags: string[];
	only_if_empty: boolean;
	// multi_languages: what MULTi means on this Source, as typed ("fr, en").
	multi_languages: string;
	// no_language_languages: the audio languages a release here carries when its name shows none, as typed ("uk").
	no_language_languages: string;
	downloader_id: number;
}

// Getters, so each line follows the language picked when it is read.
export const healthWords: Record<SourceHealth['state'], string> = {
	get working() { return t('sources.health.working'); },
	get unreachable() { return t('sources.health.unreachable'); },
	get auth_failed() { return t('sources.health.authFailed'); },
	get disabled() { return t('sources.health.disabled'); }
};

export const opWords: Record<string, string> = {
	get caps() { return t('sources.op.caps'); },
	get search() { return t('sources.op.search'); },
	get feed() { return t('sources.op.feed'); },
	get test() { return t('sources.op.test'); }
};

export function sourceTone(state: string): Tone {
	if (state === 'working') return 'ok';
	if (state === 'disabled') return 'idle';
	return 'fail';
}

export function ms(n: number | null | undefined): string {
	if (!n) return '—';
	if (n < 1000) return `${Math.round(n)} ms`;
	return `${(n / 1000).toFixed(1)} s`;
}

export function uses(s: Pick<SourceView, 'use_for' | 'only_if_empty'>): string {
	const out: string[] = [];
	if (s.use_for?.feed) out.push(t('sources.uses.feed'));
	if (s.use_for?.auto_search) out.push(t('sources.uses.auto'));
	if (s.use_for?.hand_search) out.push(t('sources.uses.hand'));
	if (s.only_if_empty && (s.use_for?.auto_search || s.use_for?.hand_search)) out.push(t('sources.uses.onlyIfEmpty'));
	return out.length ? out.join(' · ') : t('sources.uses.none');
}

export function emptyForm(): SourceForm {
	return {
		name: '',
		format: 'torznab',
		site: '',
		site_user: '',
		site_login: 'passkey',
		site_agent: '',
		protocol: 'torrent',
		url: '',
		api_key: '',
		feed: true,
		auto_search: true,
		hand_search: true,
		only_if_empty: false,
		kinds: ['movie', 'tv', 'music'],
		min_seeders: 1,
		freeleech_only: false,
		priority: 25,
		searches_per_window: 0,
		grabs_per_window: 0,
		window_hours: 1,
		gap_ms: 0,
		timeout_s: 30,
		seed_ratio: '',
		seed_hours: '',
		pack_hours: '',
		allow_local_network: false,
		proxy: '',
		proxy_password: '',
		proxy_allow_local_network: false,
		tags: [],
		multi_languages: '',
		no_language_languages: '',
		downloader_id: 0
	};
}

export function formFrom(s: SourceView): SourceForm {
	const f = emptyForm();
	return {
		...f,
		name: s.name,
		format: s.format === 'bridge' ? 'torznab' : s.format,
		site: s.site ?? '',
		site_user: s.site_user ?? '',
		site_login: s.site_login === 'cookie' ? 'cookie' : 'passkey',
		site_agent: s.site_agent ?? '',
		protocol: s.protocol,
		url: s.url,
		api_key: s.api_key,
		feed: s.use_for?.feed ?? false,
		auto_search: s.use_for?.auto_search ?? false,
		hand_search: s.use_for?.hand_search ?? false,
		only_if_empty: s.only_if_empty ?? false,
		kinds: s.kinds ?? [],
		min_seeders: s.min_seeders ?? 0,
		freeleech_only: s.limits?.freeleech_only ?? false,
		priority: s.priority,
		searches_per_window: s.limits?.searches_per_window ?? 0,
		grabs_per_window: s.limits?.grabs_per_window ?? 0,
		window_hours: s.limits?.window_seconds ? s.limits.window_seconds / 3600 : 1,
		gap_ms: s.limits?.gap_ms ?? 0,
		timeout_s: s.limits?.timeout_ms ? s.limits.timeout_ms / 1000 : 30,
		seed_ratio: s.limits?.seed_goal?.ratio ?? '',
		seed_hours: hoursOf(s.limits?.seed_goal?.minutes),
		pack_hours: hoursOf(s.limits?.seed_goal?.pack_minutes),
		allow_local_network: s.allow_local_network,
		proxy: s.proxy,
		proxy_password: s.proxy_password,
		proxy_allow_local_network: s.proxy_allow_local_network,
		tags: [...(s.tags ?? [])],
		multi_languages: (s.multi_languages ?? []).join(', '),
		no_language_languages: (s.no_language_languages ?? []).join(', '),
		downloader_id: s.downloader_id ?? 0
	};
}

// The built-in sites a Source can read directly, with their polite limits.
// key says the site asks for a key (IPTorrents: the passkey), user that it
// also asks for the person's user id there.
// Names are the sites' own names, so they are not translated.
export const builtInSites = [
	{ id: 'knaben', user: false, name: 'Knaben', url: 'https://api.knaben.org', key: false, kinds: ['movie', 'tv', 'music'], gap_ms: 2000, per_hour: 100, timeout_s: 20 },
	{ id: 'torrentscsv', user: false, name: 'TorrentsCSV', url: 'https://torrents-csv.com', key: false, kinds: ['movie', 'tv', 'music'], gap_ms: 2000, per_hour: 100, timeout_s: 20 },
	{ id: 'subsplease', user: false, name: 'SubsPlease', url: 'https://subsplease.org', key: false, kinds: ['tv'], gap_ms: 2000, per_hour: 100, timeout_s: 20 },
	{ id: 'nyaa', user: false, name: 'Nyaa', url: 'https://nyaa.si', key: false, kinds: ['movie', 'tv'], gap_ms: 5000, per_hour: 200, timeout_s: 20 },
	{ id: 'yts', user: false, name: 'YTS', url: 'https://movies-api.accel.li', key: false, kinds: ['movie'], gap_ms: 2500, per_hour: 100, timeout_s: 20 },
	{ id: 'acgrip', user: false, name: 'ACG.RIP', url: 'https://acg.rip', key: false, kinds: ['movie', 'tv'], gap_ms: 3000, per_hour: 100, timeout_s: 20 },
	{ id: 'eztv', user: false, name: 'EZTV', url: 'https://eztvx.to', key: false, kinds: ['tv'], gap_ms: 3000, per_hour: 100, timeout_s: 20 },
	{ id: 'internetarchive', user: false, name: 'Internet Archive', url: 'https://archive.org', key: false, kinds: ['movie', 'tv', 'music'], gap_ms: 3000, per_hour: 100, timeout_s: 20 },
	{ id: 'mikan', user: false, name: 'Mikan', url: 'https://mikanani.me', key: false, kinds: ['movie', 'tv'], gap_ms: 3000, per_hour: 100, timeout_s: 20 },
	{ id: 'torrentday', user: false, cookie: true, name: 'TorrentDay', url: 'https://www.torrentday.com', key: true, kinds: ['movie', 'tv', 'music'], gap_ms: 3000, per_hour: 60, timeout_s: 30 },
	{ id: 'torrentleech', user: false, cookie: true, name: 'TorrentLeech', url: 'https://www.torrentleech.org', key: true, kinds: ['movie', 'tv', 'music'], gap_ms: 4500, per_hour: 60, timeout_s: 30 },
	{ id: 'unit3d', user: false, name: 'UNIT3D', url: '', key: true, kinds: ['movie', 'tv'], gap_ms: 2500, per_hour: 100, timeout_s: 30 },
	{ id: 'iptorrents', user: true, name: 'IPTorrents', url: 'https://iptorrents.com', key: true, kinds: ['movie', 'tv', 'music'], gap_ms: 3000, per_hour: 60, timeout_s: 30 },
	{ id: 'thepiratebay', user: false, name: 'The Pirate Bay', url: 'https://apibay.org', key: false, kinds: ['movie', 'tv', 'music'], gap_ms: 2000, per_hour: 100, timeout_s: 20 },
	{ id: 'limetorrents', user: false, name: 'LimeTorrents', url: 'https://www.limetorrents.lol', key: false, kinds: ['movie', 'tv', 'music'], gap_ms: 2000, per_hour: 100, timeout_s: 20 },
	{ id: 'tokyotoshokan', user: false, name: 'Tokyo Toshokan', url: 'https://www.tokyotosho.info', key: false, kinds: ['movie', 'tv'], gap_ms: 2000, per_hour: 100, timeout_s: 20 },
	{ id: 'bangumimoe', user: false, name: 'Bangumi Moe', url: 'https://bangumi.moe', key: false, kinds: ['movie', 'tv'], gap_ms: 2000, per_hour: 100, timeout_s: 20 },
	{ id: 'torrentdownload', user: false, name: 'TorrentDownload', url: 'https://www.torrentdownload.info', key: false, kinds: ['movie', 'tv', 'music'], gap_ms: 2000, per_hour: 100, timeout_s: 20 },
	{ id: '1337x', user: false, name: '1337x', url: 'https://1337x.to', key: false, kinds: ['movie', 'tv', 'music'], gap_ms: 2000, per_hour: 100, timeout_s: 20 },
	{ id: 'torrent9', user: false, name: 'Torrent9', url: 'https://www7.torrent9.to', key: false, kinds: ['movie', 'tv'], gap_ms: 2000, per_hour: 100, timeout_s: 20 },
	{ id: 'bigfangroup', user: false, name: 'BigFANGroup', url: 'https://bigfangroup.org', key: false, kinds: ['movie', 'tv', 'music'], gap_ms: 2000, per_hour: 100, timeout_s: 20 }
] as const;

// The built-in sites offered first to someone setting up Sources: open to
// anyone, no bot check, and between them covering movies, shows, music and anime.
const suggested = ['knaben', 'thepiratebay', 'yts', 'eztv', 'nyaa', 'subsplease'];
// Sites mostly for anime, and the language a site's releases are mostly in when it is not English.
const animeSites = ['subsplease', 'nyaa', 'acgrip', 'mikan', 'tokyotoshokan', 'bangumimoe'];
const siteLanguage: Record<string, string> = { torrent9: 'fr', bigfangroup: 'ru', acgrip: 'zh', mikan: 'zh', bangumimoe: 'zh' };

// cookieSite says whether a built-in site signs in only with the browser cookie.
export function cookieSite(id: string): boolean {
	const s = builtInSites.find((x) => x.id === id);
	return !!(s as { cookie?: boolean } | undefined)?.cookie;
}

export type SiteChoice = (typeof builtInSites)[number] & { anime: boolean; language: string; suggested: boolean };
export type SiteFilter = 'all' | 'movie' | 'tv' | 'music' | 'anime';

// fold keeps letters and digits only, so "ThePirateBay" and "The Pirate Bay (Prowlarr)" meet.
const fold = (s: string) => s.toLowerCase().replace(/[^\p{L}\p{N}]/gu, '');

// allSites is every built-in site, the suggested ones first.
export function allSites(): SiteChoice[] {
	return builtInSites
		.map((s) => ({ ...s, anime: animeSites.includes(s.id), language: siteLanguage[s.id] ?? '', suggested: suggested.includes(s.id) }))
		.sort((x, y) => (x.suggested === y.suggested ? 0 : x.suggested ? -1 : 1) || suggested.indexOf(x.id) - suggested.indexOf(y.id));
}

// siteTaken finds the Source a built-in site was already added as.
// A site that came in through Jackett or Prowlarr is an ordinary feed, so it is
// also known by its name. Any number of UNIT3D trackers can be added.
export function siteTaken<T extends { site?: string; name: string }>(s: Pick<SiteChoice, 'id' | 'name'>, have: readonly T[]): T | undefined {
	return s.id === 'unit3d' ? undefined : have.find((h) => h.site === s.id || fold(h.name).startsWith(fold(s.name)));
}

// siteChoices is every built-in site not added yet.
export function siteChoices(have: readonly { site?: string; name: string }[]): SiteChoice[] {
	return allSites().filter((s) => !siteTaken(s, have));
}

// siteFits says whether a site belongs under a media filter; anime sites stay out of Movies and TV shows.
export function siteFits(s: Pick<SiteChoice, 'kinds' | 'anime'>, f: SiteFilter): boolean {
	if (f === 'all') return true;
	if (f === 'anime') return s.anime;
	return !s.anime && (s.kinds as readonly string[]).includes(f);
}

// pickSite fills a new form with a built-in site's address and limits.
export function pickSite(f: SourceForm, id: string): void {
	const s = builtInSites.find((x) => x.id === id);
	if (!s) return;
	const before = builtInSites.find((x) => x.id === f.site);
	f.site = s.id;
	f.protocol = 'torrent';
	f.url = s.url;
	if (!f.name.trim() || f.name === before?.name) f.name = s.name;
	f.kinds = [...s.kinds];
	f.gap_ms = s.gap_ms;
	f.searches_per_window = s.per_hour;
	f.window_hours = 1;
	f.timeout_s = s.timeout_s;
}

// freeleechKnown says the Source marks freeleech torrents: a torrent Torznab feed or a UNIT3D tracker.
export function freeleechKnown(f: Pick<SourceForm, 'format' | 'protocol' | 'site'>): boolean {
	return (f.format === 'torznab' && f.protocol === 'torrent') || (f.format === 'site' && f.site === 'unit3d');
}

// An rss Source only feeds.
// codeList reads typed language codes ("fr, en") into a list.
function codeList(v: string): string[] {
	return v
		.split(/[\s,;]+/)
		.map((c) => c.trim().toLowerCase())
		.filter(Boolean);
}

export function formBody(f: SourceForm): Record<string, unknown> {
	const rss = f.format === 'rss';
	return {
		name: f.name.trim(),
		format: f.format,
		...(f.format === 'site' ? { site: f.site } : {}),
		...(f.format === 'site' && builtInSites.find((x) => x.id === f.site)?.user
			? f.site_login === 'cookie'
				? { site_login: 'cookie', site_agent: f.site_agent.trim() }
				: { site_login: 'passkey', site_user: f.site_user.trim() }
			: f.format === 'site' && cookieSite(f.site)
				? { site_agent: f.site_agent.trim() }
				: {}),
		protocol: f.format === 'site' ? 'torrent' : f.protocol,
		url: f.url.trim(),
		api_key: f.api_key,
		use_for: { feed: f.feed, auto_search: rss ? false : f.auto_search, hand_search: rss ? false : f.hand_search },
		only_if_empty: rss ? false : f.only_if_empty,
		kinds: f.kinds,
		min_seeders: f.protocol === 'torrent' ? Number(f.min_seeders) || 0 : 0,
		priority: Number(f.priority) || 25,
		limits: {
			searches_per_window: Number(f.searches_per_window) || 0,
			...(f.grabs_per_window > 0 ? { grabs_per_window: f.grabs_per_window } : {}),
			window_seconds: Math.round((Number(f.window_hours) || 0) * 3600),
			gap_ms: Number(f.gap_ms) || 0,
			timeout_ms: Math.round((Number(f.timeout_s) || 0) * 1000),
			...(freeleechKnown(f) && f.freeleech_only ? { freeleech_only: true } : {}),
			seed_goal: f.protocol === 'torrent' || f.format === 'site' ? seedGoalOf(f) : {}
		},
		allow_local_network: f.allow_local_network,
		proxy: f.proxy.trim(),
		proxy_password: f.proxy_password,
		proxy_allow_local_network: f.proxy_allow_local_network,
		tags: f.tags,
		multi_languages: codeList(f.multi_languages),
		no_language_languages: codeList(f.no_language_languages),
		downloader_id: Number(f.downloader_id) || 0
	};
}

// sendToChoices lists the Downloaders a Source of this kind may send to, and
// says when the chosen one is gone (removed), so grabs now go to any.
export function sendToChoices(
	all: { id: number; name: string; protocol: string }[],
	protocol: string,
	chosen: number
): { choices: { id: number; name: string }[]; missing: boolean } {
	const choices = all.filter((d) => d.protocol === protocol).map((d) => ({ id: d.id, name: d.name }));
	return { choices, missing: chosen > 0 && !choices.some((d) => d.id === chosen) };
}

export function barHeight(n: number, most: number): number {
	if (!most || n <= 0) return 0;
	return Math.max(4, Math.round((n / most) * 100));
}

// hoursOf shows stored minutes as hours; '' when unset.
function hoursOf(min: number | undefined): number | '' {
	return min ? Math.round((min / 60) * 100) / 100 : '';
}

type SeedGoal = { ratio?: number; minutes?: number; pack_minutes?: number };

// seedGoalOf is the form's seed goal; an empty one clears the stored goal.
export function seedGoalOf(f: Pick<SourceForm, 'seed_ratio' | 'seed_hours' | 'pack_hours'>): SeedGoal {
	const out: SeedGoal = {};
	const set = (v: number | '' | null) => v != null && v !== '' && Number(v) > 0;
	if (set(f.seed_ratio)) out.ratio = Number(f.seed_ratio);
	if (set(f.seed_hours)) out.minutes = Math.max(1, Math.round(Number(f.seed_hours) * 60));
	if (set(f.pack_hours)) out.pack_minutes = Math.max(1, Math.round(Number(f.pack_hours) * 60));
	return out;
}
