import { type SheetEpisode } from '#lib/shows/index.ts';
import { keepLook, partlyKept, standInFolder } from '#lib/mediafiles/index.ts';
import { editedName } from '#lib/downloads/index.ts';
import type { PickRulesView, SeasonSummary, TitleView } from '#lib/core/types.ts';
import { bytes } from '#lib/core/format.ts';
import { availableEpisodeSlot } from '#lib/core/episodes.ts';
import { t, appLocale } from '#lib/core/i18n/i18n.svelte.ts';

// "Yesterday", "Tomorrow", "Sat, Oct 31" this year, else the date with its year.
function dayDiff(iso: string, local: boolean): number {
	const d = new Date(iso);
	// A bare day (no time) is the same day everywhere; a full time is the viewer's own day.
	const bare = !local && /^\d{4}-\d{2}-\d{2}(T00:00:00(\.0+)?Z)?$/.test(iso);
	const day = Date.UTC(bare ? d.getUTCFullYear() : d.getFullYear(), bare ? d.getUTCMonth() : d.getMonth(), bare ? d.getUTCDate() : d.getDate());
	const now = new Date();
	return Math.round((day - Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())) / 864e5);
}

export function dayWords(iso: string, local = false): string {
	const d = new Date(iso);
	const bare = !local && /^\d{4}-\d{2}-\d{2}(T00:00:00(\.0+)?Z)?$/.test(iso);
	const y = bare ? d.getUTCFullYear() : d.getFullYear();
	const diff = dayDiff(iso, local);
	const now = new Date();
	if (diff === 0) return t('discover.titleLibraryWords.today');
	if (diff === -1) return t('discover.titleLibraryWords.yesterday');
	if (diff === 1) return t('discover.titleLibraryWords.tomorrow');
	const same = y === now.getFullYear();
	const zone = bare ? { timeZone: 'UTC' } : {};
	return d.toLocaleDateString(appLocale(), same ? { weekday: Math.abs(diff) < 7 ? 'short' : undefined, month: 'short', day: 'numeric', ...zone } : { month: 'short', day: 'numeric', year: 'numeric', ...zone });
}

// The day an episode row shows. While the air moment is still ahead, a show day already behind the viewer's today
// would read "Yesterday" next to "Not out yet", so the day of that same moment in the viewer's zone is shown.
export function airWords(day?: string, at?: string, now = Date.now()): string {
	const label = day || at;
	if (!label) return '';
	return at && Date.parse(at) > now && dayDiff(label, false) < 0 ? dayWords(at, true) : dayWords(label);
}

const epSources: Record<string, string> = { web_dl: 'WEB', webrip: 'WEB', bluray: 'BluRay', remux: 'Remux', hdtv: 'TV', dvd: 'DVD' };

// The quality of the file you have, as the status: "1080p WEB".
export function epQuality(e: SheetEpisode): string {
	const q = (availableEpisodeSlot(e.slots)?.file?.Quality ?? null) as { resolution?: number; source?: string } | null;
	return q ? [q.resolution ? `${q.resolution}p` : '', epSources[q.source ?? ''] ?? ''].filter(Boolean).join(' ') : '';
}

export function epFile(e: SheetEpisode): string {
	const f = availableEpisodeSlot(e.slots)?.file;
	return f?.Size ? bytes(f.Size as number) : '';
}

export const epTone = (st: string, hasFile = false) => (st === 'have' || st === 'imported' || st === 'in_library' || st === 'kept' || (hasFile && st !== 'downloading' && st !== 'importing' && st !== 'searching') ? 'have' : st === 'downloading' || st === 'importing' || st === 'searching' ? 'downloading' : st === 'failed' ? 'failed' : 'missing');

/** A season switched on does nothing while the show itself is off: the season list says to turn the show on. */
export const showOffHint = (showKept: boolean, seasons: { keep_up_to_date: boolean }[]) => !showKept && seasons.some((s) => s.keep_up_to_date);

/** "Get all missing" only while the show is on and a kept season still misses aired episodes; anything else queues nothing. */
export const getAllMissingShown = (manage: boolean, showKept: boolean, seasons: { keep_up_to_date: boolean; in_library: number; episodes: number; not_out_yet?: number }[]) =>
	manage && showKept && seasons.some((s) => s.keep_up_to_date && s.in_library < s.episodes - (s.not_out_yet ?? 0));

/** The words when a search queued nothing: an off show needs turning on, an on show had nothing to look for. */
export const nothingQueuedKey = (showKept: boolean) => (showKept ? 'shows.page.nothingToSearch' : 'discover.titleLibrary.turnShowOnHint');

/** A search answer with an empty job list started nothing; an answer without a list is taken as started. */
export const searchQueued = (res: unknown) => {
	const answer = res as { job_ids?: unknown; subtitle_searches?: number } | null | undefined;
	const ids = answer?.job_ids;
	return !!answer?.subtitle_searches || ids === undefined || (Array.isArray(ids) && ids.length > 0);
};

type SeasonCount = { number?: number; keep_up_to_date: boolean; in_library: number; episodes: number; not_out_yet?: number };
const missesAired = (s: SeasonCount) => s.number !== 0 && s.in_library < s.episodes - (s.not_out_yet ?? 0);

/** The words to show when a title's search started nothing, '' when a search or an import started. Only a show gets a hint:
 * an off show needs turning on, and an on show whose missing episodes are all in off seasons needs those seasons on (specials left out). */
export const emptySearchKey = (res: unknown, title?: { kind: string; keep_up_to_date?: boolean; show?: { seasons?: SeasonCount[] } }) => {
	if (searchQueued(res) || (res as { imports_again?: number }).imports_again) return '';
	if (title?.kind !== 'show' || !title.keep_up_to_date) return nothingQueuedKey(title?.kind !== 'show' || !!title.keep_up_to_date);
	const seasons = title.show?.seasons ?? [];
	return seasons.some((s) => !s.keep_up_to_date && missesAired(s)) && !seasons.some((s) => s.keep_up_to_date && missesAired(s))
		? 'discover.titleLibrary.turnSeasonsOnHint'
		: 'shows.page.nothingToSearch';
};

// Up to six language codes from a file's media info (a list or a slash-separated string).
export const fileLangs = (v: unknown) => (Array.isArray(v) ? v : typeof v === 'string' && v ? v.split(/[\/,]/) : []).map((s) => String(s).trim().toUpperCase()).filter(Boolean).slice(0, 6);
// The day a file was added: month and day this year, else with its year.
export const addedOn = (iso?: string) => { if (!iso) return ''; const d = new Date(iso); return d.toLocaleDateString(appLocale(), { month: 'short', day: 'numeric', ...(d.getFullYear() !== new Date().getFullYear() ? { year: 'numeric' } : {}) }); };
// The last two parts of a folder path, to tell same-named library folders apart.
export const pathEnd = (p: string) => p.split(/[\\/]+/).filter(Boolean).slice(-2).join('/');

// Ready-made quality sets sit in the control (4K stays for second versions); every other set is in the Custom menu.
export const qOrder = ['Lite', 'Standard', 'Best'];
export const qHints = (): Record<string, string> => ({ Lite: t('discover.titleLibrary.hintLite'), Standard: t('discover.titleLibrary.hintStandard'), Best: t('discover.titleLibrary.hintBest'), '4K': t('discover.titleLibrary.hint4k') });

// A wish list's languages as short codes, each once.
export const subsCodes = (ws: { language: string }[]) => [...new Set(ws.map((w) => w.language.toUpperCase()))].join(', ');

// Get the missing episodes looks for every Version, so it stays on while any of them misses one.
export const anyMissing = (se: SeasonSummary) => se.missing > 0 || Object.values(se.by_version ?? {}).some((c) => c.missing > 0);

// A Library show's status as HolyArrs keeps it (running, ended, announced); one it does not know as sent.
function libraryStatus(s: string): string {
	const k = ({ running: 'returning', ended: 'ended', announced: 'planned' } as Record<string, string>)[s.toLowerCase()];
	return k ? t(`discover.titlePage.status.${k}`) : s.replace(/^./, (c) => c.toUpperCase());
}

// Folder (none for the stand-in folder of a hands-off title), size, quality, keep, status, network and language.
export function titleFacts(o: TitleView, set?: PickRulesView) {
	const folderName = standInFolder(o.folder_path) ? '' : (String(o.folder_path ?? '').split(/[\\/]/).filter(Boolean).pop() ?? '');
	const lang = o.original_language ? new Intl.DisplayNames(undefined, { type: 'language' }).of(o.original_language) : '';
	const out: { k: string; icon: 'folder' | 'archive' | 'star' | 'check' | 'x' | 'play' | 'tv' | 'globe'; v: string; title?: string }[] = [];
	if (folderName) out.push({ k: 'folder', icon: 'folder', v: folderName, title: o.folder_path ?? '' });
	if (o.size_bytes) out.push({ k: 'size', icon: 'archive', v: bytes(o.size_bytes) });
	if (o.pick_rules_name) out.push({ k: 'rules', icon: 'star', v: set ? editedName(set) : o.pick_rules_name });
	const part = partlyKept(o), on = keepLook(o) === 'on';
	out.push({ k: 'keep', icon: on || part ? 'check' : 'x', v: on ? t('discover.titleLibrary.keptUpToDate') : part ? t('mediafiles.keep.part') : t('discover.titleLibrary.notKeptUpToDate') });
	if (o.show?.status) out.push({ k: 'status', icon: 'play', v: libraryStatus(o.show.status) });
	if (o.show?.network) out.push({ k: 'net', icon: 'tv', v: o.show.network });
	if (lang) out.push({ k: 'lang', icon: 'globe', v: lang, title: `${t('discover.titlePage.originalLanguage')}: ${lang}` });
	return out;
}

/** The season's finale: its highest episode number, leaving out dropped episodes and ones outside the chosen order; 0 for specials or a one-episode season. */
export function finaleEpisode(season: number, eps: Pick<SheetEpisode, 'episode' | 'dropped' | 'outside_order'>[]): number {
	const nums = eps.filter((x) => !x.dropped && !x.outside_order).map((x) => x.episode);
	return season > 0 && nums.length > 1 ? Math.max(...nums) : 0;
}
