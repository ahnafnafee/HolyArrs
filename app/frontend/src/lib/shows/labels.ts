// Labels, choices and status text for shows, seasons and episodes.
import type { EpisodeSlot, EpisodeView, SeasonSummary, ShowInfo, VersionView } from '../core/types.ts';
import { date } from '../core/format.ts';
import { t } from '../core/i18n/i18n.svelte.ts';
import { availableEpisodeSlot, episodeCode } from '../core/episodes.ts';
import { allEpisodes, staleWhileImporting } from '#lib/mediafiles/index.ts';

export { episodeCode };

type SeasonLike = { number: number; aired?: number; episodes?: number; not_out_yet?: number; next_air_date?: string; next_air_day?: string; year?: number };

// Slot states where a manual search makes sense.
const searchStates = ['wanted', 'better_wanted', 'failed', 'rejected', 'stalled', 'not_out_yet', 'held', 'needs_a_decision'];

// Choices are [value, name, help text]. The name and help read their words when used, so they follow the language.
function choice(value: string, name: string, help: string): [string, string, string] {
	const row = [value, '', ''] as [string, string, string];
	Object.defineProperty(row, 1, { get: () => t(name), enumerable: true });
	Object.defineProperty(row, 2, { get: () => t(help), enumerable: true });
	return row;
}

export const seasonChoices: [string, string, string][] = [
	choice('all', 'shows.seasonChoice.all', 'shows.seasonChoice.allHelp'),
	choice('future', 'shows.seasonChoice.future', 'shows.seasonChoice.futureHelp'),
	choice('latest', 'shows.seasonChoice.latest', 'shows.seasonChoice.latestHelp'),
	choice('pilot', 'shows.seasonChoice.pilot', 'shows.seasonChoice.pilotHelp'),
	choice('none', 'shows.seasonChoice.none', 'shows.seasonChoice.noneHelp')
];

export const episodeOrders: [string, string, string][] = [
	choice('aired', 'shows.episodeOrder.aired', 'shows.episodeOrder.airedHelp'),
	choice('daily', 'shows.episodeOrder.daily', 'shows.episodeOrder.dailyHelp'),
	choice('absolute', 'shows.episodeOrder.absolute', 'shows.episodeOrder.absoluteHelp')
];

export const detailsSources: [string, string][] = [
	['tmdb', 'TMDB'],
	['tvmaze', 'TVMaze'],
	['tvdb', 'TheTVDB']
];

export function label(list: [string, string, ...string[]][], v: string | undefined): string {
	return list.find(([k]) => k === v)?.[1] ?? v ?? '';
}

// Matches the wording the server uses for the same list.
export function seasonWords(seasons: number[] | undefined): string {
	const s = seasons ?? [];
	if (s.length === 0) return t('shows.seasonWords.whole');
	if (s.length === 1) return t('shows.seasonWords.one', { n: s[0] });
	return t('shows.seasonWords.many', { list: s.slice(0, -1).join(', '), last: s[s.length - 1] });
}

export function seasonName(n: number): string {
	return n === 0 ? t('shows.season.specials') : t('shows.season.named', { n });
}

/** A season's own name, or the picked language's "Season N" when TMDB's name is only that in English. */
export function shownSeasonName(n: number, name?: string): string {
	return !name || /^(Season \d+|Specials)$/.test(name) ? seasonName(n) : name;
}

export function episodeLabel(e: Pick<EpisodeView, 'season' | 'episode' | 'absolute' | 'air_day'>, order: string): string {
	if (order === 'daily' && e.air_day) return `${e.air_day} (${episodeCode(e.season, e.episode)})`;
	if (order === 'absolute' && e.absolute) return `${e.absolute} (${episodeCode(e.season, e.episode)})`;
	return episodeCode(e.season, e.episode);
}

export function seasonLine(s: SeasonSummary): string {
	const parts = [t('shows.season.inLibrary', { in: s.in_library, aired: s.aired })];
	if (s.missing) parts.push(t('shows.season.missing', { n: s.missing }));
	if (s.file_missing) parts.push(`${t('mediafiles.state.missingFile')}: ${s.file_missing}`);
	if (s.not_out_yet) parts.push(t('shows.season.notOutYet', { n: s.not_out_yet }));
	if (s.next_air_date) parts.push(t('shows.season.next', { date: date(s.next_air_day || s.next_air_date) }));
	return parts.join(' · ');
}

export function showProgress(s: ShowInfo | undefined): string {
	if (!s) return '';
	const line = t('shows.progressListed', { in: s.in_library, total: allEpisodes(s) });
	return s.file_missing ? `${line} · ${t('mediafiles.state.missingFile')}: ${s.file_missing}` : line;
}

export function mainSlot(e: EpisodeView) {
	return e.slots[0];
}

// Explains why an episode is or is not kept, from the broadest switch to the narrowest.
export function episodeWhy(e: EpisodeView, seasonKept: boolean, showKept: boolean): string {
	const s = availableEpisodeSlot(e.slots);
	if (s && (s.state === 'in_library' || s.state === 'better_wanted')) return s.reason ?? '';
	if (!showKept) return t('shows.keepOff.show');
	if (!seasonKept) return t('shows.keepOff.season');
	if (!e.keep_up_to_date) return t('shows.keepOff.episode');
	if (s?.state === 'not_out_yet') return e.air_date ? t('shows.why.missingOnAir', { date: date(e.air_date) }) : t('shows.why.noAirDate');
	// Notes like "aired ..." repeat the date already shown beside the episode; the card's reason is not shown while its import runs again.
	if (s?.reason && !/^airs? |^aired /.test(s.reason) && !staleWhileImporting(s)) return s.reason;
	return '';
}

// Whether one Version wants the episode: its own choice when it made one, else the episode's and the Version's switches (SlotKept on the server).
export function slotKept(e: EpisodeView, s: EpisodeSlot, versions: VersionView[]): boolean {
	if (s.keep_up_to_date !== undefined) return s.keep_up_to_date;
	return e.keep_up_to_date && (versions.find((v) => v.id === s.version_id)?.keep_up_to_date ?? true);
}

export function searchWord(state: string | undefined): string {
	if (!state || !searchStates.includes(state)) return '';
	return state === 'better_wanted' ? t('shows.search.better') : t('shows.search.now');
}

export function seasonLooking(eps: EpisodeView[]): number {
	return eps.filter((e) => ['wanted', 'better_wanted', 'failed', 'rejected', 'stalled'].includes(availableEpisodeSlot(e.slots)?.state ?? '')).length;
}

// Skips specials and seasons with nothing aired or coming.
export function newestSeason(seasons: SeasonLike[]): number | undefined {
	const regular = seasons.filter((s) => s.number > 0).sort((a, b) => b.number - a.number);
	const live = regular.find((s) => (s.aired ?? s.episodes ?? 0) > 0 || (s.not_out_yet ?? 0) > 0 || !!s.next_air_date);
	return (live ?? regular[0] ?? seasons[0])?.number;
}

// Without episode counts, a season from this year or last counts as new.
export function newSeason(seasons: SeasonLike[], now = new Date()): number | undefined {
	const n = newestSeason(seasons);
	const s = seasons.find((x) => x.number === n);
	if (!s || s.number <= 0) return undefined;
	if ((s.not_out_yet ?? 0) > 0 || s.next_air_date) return s.number;
	if (s.aired === undefined && s.year && s.year >= now.getFullYear() - 1) return s.number;
	return undefined;
}

export function keepOffNote(seasonKept: boolean, showKept: boolean): string {
	if (!showKept) return t('shows.keepOff.show');
	if (!seasonKept) return t('shows.keepOff.season');
	return '';
}

// packWindowValue is the episodes-ahead number the server takes: 0 is off,
// otherwise a whole number from 1 to 10. A blank field while typing counts as 1.
export function packWindowValue(n: number): number {
	if (Number.isNaN(n)) return 1;
	if (n <= 0) return 0;
	return Math.min(10, Math.max(1, Math.round(n)));
}

// Why a found episode is still waiting: no Downloader has taken the Release yet, or it is held (a delay, an indexer's pick limit).
export function chosenWhy(s: { state: string; reason?: string } | undefined): string {
	return (s?.state === 'chosen' || s?.state === 'held') && s.reason ? s.reason : '';
}
