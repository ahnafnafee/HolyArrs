import { describe, expect, it } from 'vitest';
import { isProblem, keepLook, keepWords, libraryState, partlyKept, seasonLook } from './library-state.ts';
import type { TitleView, SlotView, ShowInfo } from '../core/types.ts';

const now = Date.parse('2026-10-21T00:00:00Z');
const slot = (state: string, extra: Partial<SlotView> = {}): SlotView => ({ id: 1, version: 'HD', version_id: 1, state, state_label: state, ...extra });
const dl = (state: string, progress = 0.4) => ({ id: 1, state, label: state, text: '', progress, speed: 0, active: ['queued', 'downloading', 'stalled', 'paused', 'sent'].includes(state) });
const movie = (slots: SlotView[], extra: Partial<TitleView> = {}): TitleView =>
	({ id: 1, kind: 'movie', name: 'M', ids: null, keep_up_to_date: true, why_added: '', release_gate: '', gate_delay_days: 0, stage: '', gate_open: true, gate_reason: '', artwork: [], versions: [], slots, ...extra }) as TitleView;
const show = (s: Partial<ShowInfo>, extra: Partial<TitleView> = {}): TitleView =>
	movie([], { kind: 'show', show: { details_source: '', episode_order: '', new_seasons: '', status: 'running', seasons: [], episodes: 10, missing: 0, not_out_yet: 0, in_library: 10, better_wanted: 0, ...s }, ...extra });
const label = (t: TitleView) => libraryState(t, now)?.label;

describe('libraryState: movies', () => {
	it('tells queued, paused and stalled apart from downloading', () => {
		expect(label(movie([slot('downloading', { download: dl('downloading', 0.63) })]))).toBe('Downloading · 63%');
		expect(label(movie([slot('downloading', { download: dl('queued') })]))).toBe('Queued');
		expect(label(movie([slot('downloading', { download: dl('paused', 0.48) })]))).toBe('Paused · 48%');
		expect(label(movie([slot('stalled', { download: dl('stalled', 0.31) })]))).toBe('Stalled · 31%');
	});
	it('names a needed decision, a missing file and a copy below good enough', () => {
		expect(label(movie([slot('needs_a_decision')]))).toBe('Decision needed — no reason recorded; open the title for details');
		expect(label(movie([slot('in_library', { file: { RelativePath: 'a', Size: 1, AddedAt: '', State: 'missing' } })]))).toBe('Missing file');
		expect(label(movie([slot('better_wanted', { file: { RelativePath: 'a', Size: 1, AddedAt: '', Quality: { resolution: 720 } } })]))).toBe('Below good enough');
	});
	it('says In library or Missing whether kept up to date or not, with asks and not out yet', () => {
		// Not kept and nothing there: Missing (the quality is the Quality column's); still the quiet not_kept state, not a problem.
		const fourK = { pick_rules_name: '4K' };
		expect(label(movie([slot('wanted')], { keep_up_to_date: false }))).toBe('Missing');
		expect(label(movie([slot('wanted')], { keep_up_to_date: false, ...fourK }))).toBe('Missing');
		expect(libraryState(movie([slot('wanted')], { keep_up_to_date: false }), now)?.key).toBe('not_kept');
		expect(libraryState(movie([slot('wanted')], { keep_up_to_date: false }), now)?.icon).toBe('x');
		// A file there is In library, kept up to date or not.
		const file = { file: { RelativePath: 'a', Size: 1, AddedAt: '', Quality: { resolution: 2160 } } };
		expect(label(movie([slot('in_library', file)], { keep_up_to_date: false }))).toBe('In library');
		expect(label(movie([slot('wanted')], fourK))).toBe('Missing');
		expect(label(movie([slot('in_library', { file: { RelativePath: 'a', Size: 1, AddedAt: '', Quality: { resolution: 2160 } } })]))).toBe('In library');
		const ask = (state: string) => [{ state, title_id: 1 }] as unknown as TitleView['asks'];
		expect(label(movie([slot('wanted')], { asks: ask('approved') }))).toBe('Requested');
		expect(label(movie([slot('wanted')], { asks: ask('asked') }))).toBe('Waiting');
		expect(label(movie([slot('wanted')], { asks: ask('turned_down') }))).toBe('Declined');
		expect(label(movie([slot('not_out_yet')], { cinema_date: '2027-05-01T00:00:00Z' }))).toMatch(/^Upcoming · /);
		expect(label(movie([slot('wanted')]))).toBe('Missing');
	});
	it('ranks problems first', () => {
		const failed = libraryState(movie([slot('failed')]), now)!;
		const have = libraryState(movie([slot('in_library')]), now)!;
		expect(failed.rank).toBeLessThan(have.rank);
	});
});

describe('libraryState: shows', () => {
	const approved = { asks: [{ state: 'approved', title_id: 1 }] as TitleView['asks'] };
	it('shows approval without implying a search or ownership before release', () => {
		const upcoming = show({ in_library: 0, not_out_yet: 10, next_air_date: '2027-05-01' }, approved);
		const state = libraryState(upcoming, now);
		expect(state).toMatchObject({ key: 'approved', label: 'Requested', tone: 'idle' });
		expect(isProblem(state)).toBe(false);
		expect(libraryState(movie([slot('not_out_yet')], approved), now)).toMatchObject({ key: 'approved', label: 'Requested', tone: 'idle' });
	});
	it('counts only copies below good enough and keeps the more urgent states first', () => {
		const owned = { episodes: 30, in_library: 30 };
		const below = { ...owned, better_wanted: 17 };
		const state = libraryState(show(below, approved), now);
		expect(state).toMatchObject({ key: 'better_wanted', label: '17 · Below good enough', tone: 'wait', pill: 'in_library' });
		expect(isProblem(state)).toBe(true);
		expect(label(show({ ...below, in_library: 29, missing: 1 }, approved))).toBe('Missing · 1');
		expect(label(show({ ...below, downloading: 2 }, approved))).toBe('Downloading · 2');
		expect(libraryState(show(owned, approved), now)).toMatchObject({ key: 'in_library', label: 'In library · 30/30', tone: 'ok' });
	});
	it('shows episodes downloading and a show switched off with nothing there', () => {
		expect(label(show({ downloading: 2, missing: 3 }))).toBe('Downloading · 2');
		expect(label(show({ missing: 0, in_library: 0, not_out_yet: 37 }, { keep_up_to_date: false }))).toBe('Missing');
	});
	// what is ticked is what is kept; the switch is on with every season after the specials full.
	const se = (n: number, keep: boolean, kept = 0, aired = 10) => ({ number: n, name: '', keep_up_to_date: keep, kept, episodes: 10, aired, in_library: 0, missing: 0, not_out_yet: 0, better_wanted: 0 });
	const off = { keep_up_to_date: false };
	it('counts every episode of the show, the dot half only while an aired one is not there (#1990)', () => {
		const ongoing = (have: number) => show({ in_library: have, seasons: [se(1, true, 10, 6)].map((x) => ({ ...x, in_library: have })) });
		expect(label(ongoing(6))).toBe('In library · 6/10');
		expect(libraryState(ongoing(6), now)?.half).toBeUndefined();
		expect(libraryState(ongoing(4), now)).toMatchObject({ label: 'In library · 4/10', half: true });
	});
	it('counts a show with nothing aired yet by its listed episodes', () => {
		expect(libraryState(show({ in_library: 1, seasons: [se(1, true, 0, 0)] }), now)).toMatchObject({ label: 'In library · 1/10' });
	});
	it('reads kept from the ticks', () => {
		expect(keepLook(show({ seasons: [se(1, true, 10), se(2, true, 10)] }))).toBe('on');
		expect(keepLook(show({ seasons: [se(0, false), se(1, true, 10)] }))).toBe('on');
		expect(keepLook(show({ seasons: [se(1, true, 10), se(2, true, 4)] }))).toBe('part');
		expect(keepLook(show({ seasons: [se(1, true, 10), se(2, false)] }))).toBe('part');
		expect(keepLook(show({ seasons: [se(1, false), se(2, false)] }))).toBe('off');
		// The switch on with nothing ticked keeps nothing.
		expect(keepLook(show({ seasons: [se(1, false)] }))).toBe('off');
		// A show switched off keeps nothing, whatever is still ticked (the server looks for nothing in it).
		expect(keepLook(show({ seasons: [se(1, true, 10)] }, off))).toBe('off');
		expect(keepLook(show({ seasons: [se(1, false, 1)] }, off))).toBe('off');
		// A leftover tick in a season that is off keeps nothing either.
		expect(seasonLook({ number: 1, keep_up_to_date: false, kept: 3, episodes: 10 })).toBe('off');
		// A show that only waits for new seasons is partly kept.
		expect(keepLook({ ...show({ seasons: [se(1, false)] }), show: { ...show({ seasons: [se(1, false)] }).show!, new_seasons: 'all' } } as TitleView)).toBe('part');
		expect(keepWords({ ...show({ seasons: [se(1, false)] }), show: { ...show({ seasons: [se(1, false)] }).show!, new_seasons: 'all' } } as TitleView)).toBe('Partly kept up to date');
		expect(partlyKept(show({ seasons: [se(1, true, 3)] }))).toBe(true);
		expect(partlyKept(show({ seasons: [se(1, true, 10)] }))).toBe(false);
		expect(seasonLook({ number: 3, keep_up_to_date: true, kept: 0, episodes: 0 })).toBe('on');
		expect(seasonLook({ number: 3, keep_up_to_date: true, kept: 0 })).toBe('on');
	});
	it('says In library with episodes there out of those out, half full while some are missing', () => {
		const st = (t: TitleView) => libraryState(t, now);
		expect(st(show({ in_library: 10, seasons: [se(1, true, 10), se(2, true, 10)] }))).toMatchObject({ key: 'in_library', label: 'In library · 10/20', half: true });
		expect(st(show({ in_library: 20, seasons: [se(1, true, 10), se(2, true, 10)] }))?.half).toBeUndefined();
		expect(label(show({ in_library: 20, status: 'ended', seasons: [se(1, true, 10), se(2, true, 10)] }))).toBe('In library · 20/20');
		// Unaired episodes are counted; specials only when kept.
		expect(label(show({ in_library: 3, seasons: [se(0, false, 0, 5), se(1, true, 10, 3)] }))).toBe('In library · 3/10');
		// Not kept with some episodes there, or a few ticked.
		expect(label(show({ in_library: 1, seasons: [se(1, false)] }, off))).toBe('In library · 1/10');
		expect(label(show({ in_library: 1, seasons: [se(1, false, 1)] }, off))).toBe('In library · 1/10');
		// Switched off with nothing there: Missing, and the bell says not kept.
		const none = show({ in_library: 0, seasons: [se(1, true, 10), se(2, false)] }, off);
		expect([label(none), keepLook(none)]).toEqual(['Missing', 'off']);
		expect(label(show({ missing: 28, in_library: 18 }))).toBe('Missing · 28');
		expect(label(show({}))).toBe('In library · 10/10');
	});
});

describe('library issue explanations', () => {
 it('shows recorded causes, ignores stale healthy reasons, and deduplicates issues', () => {
  const s = libraryState(movie([slot('needs_a_decision', { reason: 'Downloaded file not found' }), slot('needs_a_decision', { reason: 'Downloaded file not found' }), slot('in_library', { reason: 'Old failure' })]), now);
  expect(s?.label).toBe('Downloaded file not found');
  expect(s?.key).toBe('needs_decision');
 });
 it('retains distinct causes and failure priority', () => {
  const s = libraryState(movie([slot('needs_a_decision', { reason: 'Choose an episode' }), slot('failed', { reason: 'Downloader unavailable' })]), now);
  expect(s?.label).toBe('Choose an episode; Downloader unavailable');
  expect(s?.key).toBe('failed');
 });
 it('shows TV issues ahead of active downloads', () => {
  const s = libraryState(show({ failed: 1, downloading: 2, issues: [{state: 'needs_a_decision', reason: 'Episode file cannot be matched'}] }), now);
  expect(s?.label).toBe('Episode file cannot be matched');
  expect(s?.key).toBe('needs_decision');
 });
 it('does not invent a cause when the server has none', () => {
  expect(label(movie([slot('failed', {reason:'  '})]))).toContain('no reason recorded');
 });
});

it('summarizes missing download paths while preserving the repair instructions', () => {
 const reason = "HolyArrs can't find the downloaded file where the Downloader says it is; check the path pair in Settings > Downloaders and that the download folder is mounted, then import again";
 const s = libraryState(movie([slot('needs_a_decision', { reason })]), now);
 expect(s?.label).toBe('Downloaded file not found');
 expect(s?.detail).toBe(reason);
});

describe('the kept bell', () => {
	const fourK = { pick_rules_name: '4K', versions: [{ label: 'Main' }] as unknown as TitleView['versions'] };
	it('is on, off or part, apart from the status', () => {
		expect(keepLook(movie([slot('wanted')]))).toBe('on');
		expect(keepLook(movie([slot('wanted')], { keep_up_to_date: false }))).toBe('off');
	});
	it('names the quality profile, not the Version', () => {
		expect(keepWords(movie([slot('wanted')], fourK))).toBe('Kept up to date · 4K');
		expect(keepWords(movie([slot('wanted')], { keep_up_to_date: false, ...fourK }))).toBe('Not kept up to date · 4K');
		expect(keepWords(movie([slot('wanted')]))).toBe('Kept up to date');
		expect(keepWords(movie([slot('wanted')], { keep_up_to_date: false }))).toBe('Not kept up to date');
	});
});
