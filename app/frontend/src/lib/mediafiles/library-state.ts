// Works out the one state a Library title shows: its label, tone, icon and sort rank.

import type { SeasonSummary, ShowInfo, TitleView } from '../core/types.ts';
import type { StatusKind } from '#lib/ui/StatusPill.svelte';
import type { IconName } from '#lib/ui/Icon.svelte';
import { serverWords } from '../core/i18n/server-words.ts';
import { date } from '../core/format.ts';
import { t as tr } from '../core/i18n/i18n.svelte.ts';

export type LibStateKey =
	| 'failed' | 'needs_decision' | 'stalled' | 'missing_file' | 'missing' | 'better_wanted' | 'paused' | 'downloading' | 'queued'
	| 'approved' | 'waiting_approval' | 'not_out_yet' | 'not_kept' | 'specials_only' | 'declined' | 'in_library' | 'up_to_date' | 'ended';

export type LibTone = 'ok' | 'info' | 'wait' | 'fail' | 'idle';

export interface LibState {
	key: LibStateKey;
	label: string;
	detail?: string;
	tone: LibTone;
	icon: IconName;
	pill: StatusKind;
	percent?: number;
	// In library with only part of what is out (a show missing aired episodes): the dot is half full.
	half?: boolean;
	rank: number;
}

// Most urgent first; rank is the position here.
const order: LibStateKey[] = [
	'failed', 'needs_decision', 'stalled', 'missing_file', 'missing', 'better_wanted', 'paused', 'downloading', 'queued',
	'approved', 'waiting_approval', 'not_out_yet', 'not_kept', 'specials_only', 'declined', 'in_library', 'up_to_date', 'ended'
];

// Tone, icon and pill for each state.
const look: Record<LibStateKey, [LibTone, IconName, StatusKind]> = {
	failed: ['fail', 'alert', 'failed'],
	needs_decision: ['fail', 'alert', 'failed'],
	stalled: ['fail', 'clock', 'downloading'],
	missing_file: ['fail', 'alert', 'missing'],
	missing: ['wait', 'partOwned', 'missing'],
	better_wanted: ['wait', 'sparkle', 'in_library'],
	paused: ['idle', 'pause', 'downloading'],
	downloading: ['info', 'download', 'downloading'],
	queued: ['info', 'clock', 'downloading'],
	approved: ['idle', 'waiting', 'approved'],
	waiting_approval: ['idle', 'waiting', 'requested'],
	not_out_yet: ['idle', 'calendarDay', 'coming_soon'],
	not_kept: ['idle', 'x', 'turned_down'],
	specials_only: ['ok', 'owned', 'in_library'],
	declined: ['idle', 'declined', 'turned_down'],
	in_library: ['ok', 'owned', 'in_library'],
	up_to_date: ['ok', 'owned', 'in_library'],
	ended: ['ok', 'owned', 'in_library']
};

// Shows and artists count their children; movies read their own slots.
export function libraryState(t: TitleView, now = Date.now()): LibState | null {
	if (t.kind === 'show' || t.kind === 'artist') return groupState(t, now);
	return movieState(t, now);
}

// A show's keep, as the server looks for episodes: only when the show, the season and the episode are all on
// (#1431). A season is fully kept when it is on with every episode (or no episodes yet), partly when only some are.
// The show is Not kept while its own switch is off, whatever is still ticked; Fully kept when every season after the
// specials is; Partly kept when some are, or when it only waits for seasons to come.
type SeasonTicks = Pick<SeasonSummary, 'number' | 'keep_up_to_date' | 'kept' | 'dropped'> & { episodes?: number };

export function seasonLook(x: SeasonTicks): KeepLook {
	if (!x.keep_up_to_date) return 'off';
	const kept = x.kept ?? 0;
	if (x.episodes === undefined || x.episodes === 0) return 'on';
	return kept >= x.episodes ? 'on' : kept > 0 ? 'part' : 'off';
}

function showLook(t: TitleView): KeepLook {
	if (!t.keep_up_to_date) return 'off';
	const seasons = (t.show?.seasons ?? []).filter((x) => !x.dropped);
	if (seasons.filter((x) => x.number > 0).every((x) => seasonLook(x) === 'on')) return 'on';
	return seasons.some((x) => seasonLook(x) !== 'off') || t.show?.new_seasons === 'all' ? 'part' : 'off';
}

// A show with some of it ticked but not all.
export function partlyKept(t: TitleView): boolean {
	return t.kind === 'show' && showLook(t) === 'part';
}

// Episodes out so far; specials count only when kept up to date.
export function airedEpisodes(s: ShowInfo): number {
	if (!s.seasons?.length) return Math.max(0, s.episodes - s.not_out_yet);
	return s.seasons.reduce((n, x) => n + (x.number > 0 || x.keep_up_to_date ? x.aired : 0), 0);
}

// Every episode the show page lists, aired or not, by the same specials rule.
export function allEpisodes(s: ShowInfo): number {
	if (!s.seasons?.length) return s.episodes;
	return s.seasons.reduce((n, x) => n + (x.number > 0 || x.keep_up_to_date ? x.episodes : 0), 0);
}

// The quality a title is kept at (its quality profile), named on the kept bell. The status leaves it out: the
// Quality column says it.
export const wantedQuality = (t: Pick<TitleView, 'pick_rules_name'>): string | undefined => t.pick_rules_name || undefined;

// Not kept up to date and nothing there: the status says Missing, as for a kept title, but it keeps the quiet not_kept
// state, so it is no problem to fix and sorts with the other titles that are switched off. Whether a title is kept is
// the bell's to say (keepLook), not the status's.
const notKept = () => make('not_kept', tr('mediafiles.state.missing'));

// The kept bell: on (kept up to date), part (a show with some of it ticked) or off.
export type KeepLook = 'on' | 'part' | 'off';

export function keepLook(t: TitleView): KeepLook {
	if (t.kind === 'show') return showLook(t);
	return t.keep_up_to_date ? 'on' : 'off';
}

// The bell's words: Kept up to date · 4K, Not kept up to date · 4K, or Partly kept up to date.
export function keepWords(t: TitleView): string {
	const look = keepLook(t);
	if (look === 'part') return tr('mediafiles.keep.part');
	const q = wantedQuality(t);
	if (look === 'on') return q ? tr('mediafiles.keep.onQ', { q }) : tr('mediafiles.poster.kept');
	return q ? tr('mediafiles.keep.offQ', { q }) : tr('mediafiles.poster.notKept');
}

// Anything ranked at or above Below good enough needs attention.
export function isProblem(s: LibState | null): boolean {
	return !!s && s.rank <= order.indexOf('better_wanted');
}

function make(key: LibStateKey, label: string, percent?: number): LibState {
	const [tone, icon, pill] = look[key];
	return { key, label, tone, icon, pill, rank: order.indexOf(key), ...(percent !== undefined ? { percent } : {}) };
}

// Clamps progress to 0 to 100 percent.
const pct = (p: number | undefined) => Math.round(Math.min(Math.max(p ?? 0, 0), 1) * 100);

// Picks the strongest request on this title: approved, then asked, then turned down.
function askOf(t: TitleView): 'asked' | 'approved' | 'turned_down' | null {
	const states = (t.asks ?? []).filter((a) => a.title_id === undefined || a.title_id === t.id).map((a) => a.state);
	if (states.includes('approved')) return 'approved';
	if (states.includes('asked')) return 'asked';
	if (states.includes('turned_down')) return 'turned_down';
	return null;
}

// Maps a request answer to a state when nothing is owned yet.
function askState(ask: ReturnType<typeof askOf>): LibState | null {
	if (ask === 'approved') return make('approved', tr('ui.titleStatus.approved'));
	if (ask === 'asked') return make('waiting_approval', tr('mediafiles.state.waiting'));
	if (ask === 'turned_down') return make('declined', tr('mediafiles.state.declined'));
	return null;
}

// Checks in order of urgency, so a failure beats a download beats owned.
function movieState(t: TitleView, now: number): LibState {
	const slots = t.slots ?? [];
	const st = (s: string) => slots.some((x) => x.state === s);
	const issue = issueState(slots);
	if (issue) return issue;
	const dl = slots.find((s) => s.download?.active || ['chosen', 'downloading', 'stalled', 'importing'].includes(s.state));
	if (dl) {
		const d = dl.download;
		const p = pct(d?.progress);
		if (dl.state === 'stalled' || d?.state === 'stalled') return make('stalled', tr('mediafiles.state.stalled', { p }), p);
		if (d?.state === 'paused') return make('paused', tr('mediafiles.state.paused', { p }), p);
		if (d?.state === 'queued' || d?.state === 'sent' || dl.state === 'chosen') return make('queued', tr('mediafiles.state.queued'));
		if (dl.state === 'importing') return make('downloading', tr('mediafiles.state.importing'), 100);
		return make('downloading', tr('mediafiles.state.downloadingPct', { p }), p);
	}
	if (slots.some((s) => s.file?.State === 'missing')) return make('missing_file', tr('mediafiles.state.missingFile'));
	if (st('better_wanted')) return make('better_wanted', tr('shows.list.belowGoodEnough'));
	const has = slots.some((s) => s.state === 'in_library' || s.state === 'no_hardlink' || !!s.file);
	// A file there is In library, kept up to date or not; the quality is the Quality column's to show.
	if (has) return make('in_library', tr('mediafiles.state.inLibrary'));
	if (!t.keep_up_to_date) return notKept();
	const ask = askState(askOf(t));
	if (ask) return ask;
	if (st('not_out_yet') || st('waiting')) {
		const d = t.digital_date ?? t.physical_date ?? t.cinema_date;
		return make('not_out_yet', d && Date.parse(d) > now ? tr('mediafiles.state.upcomingOn', { date: date(d) }) : tr('mediafiles.state.upcoming'));
	}
	return make('missing', tr('mediafiles.state.missing'));
}

// Same idea as movieState, using the show or artist counts.
function groupState(t: TitleView, now: number): LibState | null {
	const show = t.kind === 'show';
	const s = show ? t.show : t.artist;
	if (!s) return askState(askOf(t));
	const issue = issueState(t.show?.issues ?? []);
	if (issue) return issue;
	const dl = s.downloading ?? 0;
	const failed = s.failed ?? 0;
	if (failed > 0) return make('failed', tr('mediafiles.state.failedN', { n: failed }));
	if (dl > 0) return make('downloading', tr('mediafiles.state.downloadingN', { n: dl }));
	if (s.file_missing) return make('missing_file', tr('mediafiles.state.missingFile'));
	// A show is kept when anything in it is ticked (keepLook); an artist by its own switch.
	const kept = show ? keepLook(t) !== 'off' : t.keep_up_to_date;
	if (!s.in_library && !s.missing && !s.not_out_yet && !s.better_wanted && !askOf(t)) return kept ? null : notKept();
	if (s.in_library === 0 && s.missing === 0) {
		const ask = askState(askOf(t));
		if (ask) return ask;
	}
	if (!kept && s.missing === 0) return s.in_library > 0 ? inLibrary(t) : notKept();
	if (s.missing > 0) return make('missing', tr('mediafiles.state.missingN', { n: s.missing }));
	if (s.better_wanted > 0) return make('better_wanted', `${s.better_wanted} · ${tr('shows.list.belowGoodEnough')}`);
	if (s.in_library === 0) {
		const next = show ? t.show?.next_air_date : t.artist?.next_release;
		if (s.not_out_yet > 0 || next) return make('not_out_yet', next && Date.parse(next) > now ? tr('mediafiles.state.upcomingOn', { date: date(next) }) : tr('mediafiles.state.upcoming'));
		const ask = askState(askOf(t));
		if (ask) return ask;
		return make('missing', tr('mediafiles.state.missing'));
	}
	return inLibrary(t);
}

// Whatever a show or artist has in the library is In library; a show also says how many episodes of
// its episodes (In library · 10/20, counted as the show page counts them), with a half dot while an aired one is not there. Whether it is finished is the
// Ended column's to say, and whether it is kept the bell's.
function inLibrary(t: TitleView): LibState {
	const st = make('in_library', tr('mediafiles.state.inLibrary'));
	if (t.kind !== 'show' || !t.show) return st;
	const have = t.show.in_library, out = airedEpisodes(t.show), all = allEpisodes(t.show);
	if (all <= 0) return st;
	return { ...st, label: tr('mediafiles.state.inLibraryOf', { have, total: all }), ...(have < out ? { half: true } : {}) };
}

// Keep the existing urgency ordering, but show the recorded causes instead
// of replacing all decisions with the same uninformative label.
function issueState(slots: { state: string; reason?: string }[]): LibState | null {
 const issues = slots.filter((s) => s.state === 'failed' || s.state === 'needs_a_decision');
 if (!issues.length) return null;
 const failed = issues.some((s) => s.state === 'failed');
 const labels = [...new Set(issues.map((s) => s.reason?.trim()
  ? serverWords(s.reason.trim())
  : tr(s.state === 'failed' ? 'mediafiles.state.failureReasonMissing' : 'mediafiles.state.decisionReasonMissing')))];
 const summaries = issues.map((s) => s.reason?.startsWith("HolyArrs can't find the downloaded file where the Downloader says it is;")
  ? tr('mediafiles.state.downloadedFileMissing')
  : s.reason?.trim() ? serverWords(s.reason.trim()) : tr(s.state === 'failed' ? 'mediafiles.state.failureReasonMissing' : 'mediafiles.state.decisionReasonMissing'));
 return { ...make(failed ? 'failed' : 'needs_decision', [...new Set(summaries)].join('; ')), detail: labels.join('\n') };
}
