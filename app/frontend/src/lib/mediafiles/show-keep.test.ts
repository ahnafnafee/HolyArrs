import { readFileSync } from 'node:fs';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { SeasonSummary, TitleView } from '../core/types.ts';

const put = vi.fn(async (..._a: unknown[]) => ({}));
const get = vi.fn(async (..._a: unknown[]) => ({ episodes: [{ id: 31, keep_up_to_date: true }, { id: 32, keep_up_to_date: false }, { id: 33, keep_up_to_date: true }] }));
vi.mock('#lib/core/api.ts', () => ({ api: { put: (...a: unknown[]) => put(...a), get: (...a: unknown[]) => get(...a) } }));
const { keepWholeShow, nextShowKeep, restoreTicks, snapshotTicks, ticksKey, ticksMoved } = await import('./show-keep.ts');

const se = (number: number, keep: boolean, kept: number, episodes = 10): SeasonSummary => ({ number, name: '', keep_up_to_date: keep, kept, episodes, aired: episodes, in_library: 0, missing: 0, not_out_yet: 0, better_wanted: 0 });
const show = (keep: boolean, seasons: SeasonSummary[]): TitleView =>
	({ id: 7, kind: 'show', name: 'S', keep_up_to_date: keep, slots: [], versions: [], artwork: [], show: { seasons, episodes: 0, missing: 0, not_out_yet: 0, in_library: 0, better_wanted: 0, status: 'running', details_source: '', episode_order: '', new_seasons: '' } }) as unknown as TitleView;
const calls = () => put.mock.calls.map((c) => [c[0], c[1]]);

beforeEach(() => {
	put.mockClear();
	get.mockClear();
});

describe('the show switch', () => {
	it('Fully kept ticks every season after the specials and keeps new seasons', async () => {
		await keepWholeShow(show(false, [se(0, false, 0), se(1, false, 0), se(2, true, 4), se(3, true, 10)]), true);
		expect(calls()).toEqual([
			['/titles/7', { keep_up_to_date: true, new_seasons: 'all', season_choice: 'all' }],
			['/titles/7/seasons/1', { keep_up_to_date: true }],
			['/titles/7/seasons/2', { keep_up_to_date: true }]
		]);
	});
	it('Not kept unticks every season, the specials too, then switches off', async () => {
		await keepWholeShow(show(true, [se(0, true, 3), se(1, true, 10), se(2, false, 0)]), false);
		expect(calls()).toEqual([
			['/titles/7/seasons/0', { keep_up_to_date: false }],
			['/titles/7/seasons/1', { keep_up_to_date: false }],
			['/titles/7', { keep_up_to_date: false, new_seasons: 'none', season_choice: 'none' }]
		]);
	});
	it('goes to Fully kept from Not or Partly kept, and to Not kept from Fully kept', () => {
		expect(nextShowKeep(show(false, [se(1, false, 0)]))).toBe(true);
		expect(nextShowKeep(show(true, [se(1, true, 4)]))).toBe(true);
		expect(nextShowKeep(show(true, [se(1, true, 10)]))).toBe(false);
	});
});

describe('loaded episode ticks', () => {
	it('notice a change to the same show, not the first load or another show', () => {
		const before = ticksKey(show(false, [se(1, false, 0), se(2, false, 0)]));
		const after = ticksKey(show(true, [se(1, true, 10), se(2, true, 10)]));
		expect(ticksMoved(after, before)).toBe(true);
		expect(ticksMoved(before, before)).toBe(false);
		expect(ticksMoved(after, '')).toBe(false);
		const other = ticksKey({ ...show(true, [se(1, true, 10)]), id: 8 } as TitleView);
		expect(ticksMoved(other, after)).toBe(false);
		// One episode ticked changes it too.
		expect(ticksMoved(ticksKey(show(true, [se(1, true, 3)])), ticksKey(show(true, [se(1, true, 2)])))).toBe(true);
	});
});

describe('the show page uses it', () => {
	const lib = readFileSync(new URL('../discover/TitleLibrary.svelte', import.meta.url), 'utf8');
	it('draws a season tickbox as on, a dash, or off, and ticks a whole season unless it is full', () => {
		expect(lib).toMatch(/<KeepTick look=\{seasonLook\(se\)\} label=\{t\('discover\.titleLibrary\.keepSeasonUpTo'/);
		expect(lib).toMatch(/onclick=\{\(\) => keepSeason\(o\.id, se\.number, seasonLook\(se\) !== 'on'\)\}/);
		expect(readFileSync(new URL('../ui/KeepTick.svelte', import.meta.url), 'utf8')).toMatch(/name=\{look === 'part' \? 'dash' : 'check'\}/);
	});
	it('reloads the episodes already shown when the ticks change (the main switch, the ⋯ menu)', () => {
		expect(lib).toMatch(/\$effect\(\(\) => \{ const now = ticksKey\(owned\), was = ticks; ticks = now; if \(owned && ticksMoved\(now, was\)\) for \(const n of Object\.keys\(sl\.eps\)\) void sl\.load\(owned\.id, Number\(n\)\); \}\);/);
	});
	it('leaves the switch to the server after a tick (shows/keep_ticks.go)', () => {
		expect(lib).not.toMatch(/followTicks/);
	});
	it('keeps the ⋯ menu and the Library bulk Keep as switches of the show alone, so no ticks change there', () => {
		expect(readFileSync(new URL('../discover/title-owned.svelte.ts', import.meta.url), 'utf8')).not.toMatch(/keepWholeShow/);
		expect(readFileSync(new URL('../../routes/library/+page.svelte', import.meta.url), 'utf8')).not.toMatch(/keepWholeShow/);
	});
});

describe('the three-position show switch', () => {
	const sw = readFileSync(new URL('./KeepSwitch.svelte', import.meta.url), 'utf8');
	const lib = readFileSync(new URL('../discover/TitleLibrary.svelte', import.meta.url), 'utf8');
	it('remembers a partly kept selection: whole seasons as ticks, a partly ticked season as its kept episodes', async () => {
		const snap = await snapshotTicks(show(true, [se(0, false, 0), se(1, true, 10), se(2, true, 2)]));
		expect(get.mock.calls).toEqual([['/titles/7/episodes?season=2']]);
		expect(snap.seasons).toEqual([{ number: 0, keep: false }, { number: 1, keep: true }, { number: 2, keep: true, episodes: [31, 33] }]);
	});
	it('puts it back from Not kept: the show on, whole seasons, then partly kept ones episode by episode', async () => {
		await restoreTicks(show(false, [se(1, false, 0), se(2, false, 0)]), { newSeasons: 'none', seasons: [{ number: 1, keep: true }, { number: 2, keep: true, episodes: [31, 33] }] });
		expect(calls()).toEqual([
			['/titles/7', { keep_up_to_date: true, new_seasons: 'none' }],
			['/titles/7/seasons/1', { keep_up_to_date: true }],
			['/episodes/31', { keep_up_to_date: true }],
			['/episodes/33', { keep_up_to_date: true }]
		]);
	});
	it('puts it back from Fully kept: partly kept seasons unticked then ticked by episode, seasons that were off last', async () => {
		await restoreTicks(show(true, [se(1, true, 10), se(2, true, 10), se(3, true, 10)]), { newSeasons: 'none', seasons: [{ number: 1, keep: true }, { number: 2, keep: true, episodes: [31] }, { number: 3, keep: false }] });
		expect(calls()).toEqual([
			['/titles/7', { keep_up_to_date: true, new_seasons: 'none' }],
			['/titles/7/seasons/2', { keep_up_to_date: false }],
			['/episodes/31', { keep_up_to_date: true }],
			['/titles/7/seasons/3', { keep_up_to_date: false }]
		]);
	});
	it('goes Not · Partly · Fully, and Partly kept is only open to go back to a remembered selection', () => {
		expect(sw).toMatch(/\{ v: 'off'[\s\S]*\{ v: 'part'[\s\S]*\{ v: 'on'/);
		expect(sw).toMatch(/const open = \(v: KeepLook\) => v !== 'part' \|\| !!snap \|\| look === 'part';/);
		expect(sw).toMatch(/title=\{open\(s\.v\) \? s\.label : tr\('mediafiles\.keep\.partHint'\)\}/);
	});
	it('remembers only when leaving Partly kept, and forgets on a tick by hand', () => {
		expect(sw).toMatch(/if \(look === 'part'\) snap = await snapshotTicks\(t\);/);
		expect(sw).toMatch(/if \(snap && !working && now !== mine\) snap = null;/);
	});
	it('asks before leaving the page or the Library tab while it remembers', () => {
		expect(sw).toMatch(/guardTab\(leave\);/);
		expect(sw).toMatch(/beforeNavigate\(\(nav\) => \{\s*if \(!snap\) return;\s*nav\.cancel\(\);/);
		expect(sw).toMatch(/if \(said === null\) return false;[\s\S]*?if \(said === false\) \{\s*await pick\('part'\);\s*return false;\s*\}/);
		expect(sw).toMatch(/leaveRestore'\), center: true \}/);
		expect(readFileSync(new URL('../discover/title-owned.svelte.ts', import.meta.url), 'utf8')).toMatch(/ownTab !== 'overview' && v === 'overview' \? leaveLibrary : null/);
	});
	it('is the Library tab switch for movies and shows alike', () => {
		expect(lib).toMatch(/<SettingRow [^>]*>\s*<KeepSwitch t=\{o\} [\s\S]*?guardTab=\{own\.guardTab\} toggle=\{\(\) => own\.ownRun\('keep'\)\} \/><\/SettingRow>/);
		expect(lib).not.toMatch(/lib-switch/);
	});
	it('gives a movie two positions, Not kept and Fully kept, that switch keep on or off', () => {
		expect(sw).toMatch(/\.\.\.\(show \? \[\{ v: 'part' as const/);
		expect(sw).toMatch(/if \(!show\) \{\s*await toggle\?\.\(\);\s*return;\s*\}/);
		expect(sw).toMatch(/grid-template-columns: repeat\(var\(--n\), 34px\)/);
	});
});

describe('the Library list titles', () => {
	const list = readFileSync(new URL('./LibraryList.svelte', import.meta.url), 'utf8');
	it('Rows and Banners titles get no underline or name tip on hover (the whole row lights up)', () => {
		expect(list).not.toMatch(/\.(lt|name) a:hover/);
		expect(list.match(/<a href=\{openLink\(t\)\} tabindex="-1" dir="auto">\{t\.name\}<\/a>/g)?.length).toBe(2);
	});
});
