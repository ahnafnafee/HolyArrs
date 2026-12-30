import { dayMarks, addDays, rangeChunks, titlesFromAddress, itemDot, oneMovieDate, movieFacts, movieFactsFromEntries, followsOk, followerNames, withFollow, startFollows, readFollows, saveFollows, type MovieFacts, byDay, monthGrid, monthRange, shiftMonth, ymd, weekStart, readView, saveView, startView, viewFromAddress, entryArt, bannerArt, startMovieDate, saveMovieDate, movieDay, canSearch, searchBody, missingToSearch, type BannerEntry } from './calendar.ts';
import { describe, expect, it } from 'vitest';
import type { CalendarEntry } from '../core/types.ts';

const e = (title_id: number, kind: CalendarEntry['kind'], date: string): CalendarEntry => ({ title_id, name: `Movie ${title_id}`, kind, date });

describe('calendar', () => {
	it('lays out whole weeks, Monday first', () => {
		// October 2026 starts on a Thursday and has 31 days.
		const r = monthRange(2026, 9);
		expect(r.from).toBe('2026-09-28');
		expect(r.to).toBe('2026-11-02');
		expect(r.weeks).toBe(5);
		const g = monthGrid(2026, 9, [e(1, 'cinema', '2026-10-13T00:00:00Z'), e(2, 'digital', '2026-10-13T00:00:00Z'), e(3, 'physical', '2026-11-01T00:00:00Z')], '2026-10-13');
		expect(g).toHaveLength(5);
		expect(g.every((w) => w.length === 7)).toBe(true);
		expect(g[0][0]).toMatchObject({ day: '2026-09-28', inMonth: false });
		const d13 = g.flat().find((d) => d.day === '2026-10-13')!;
		expect(d13.today).toBe(true);
		expect(d13.items.map((x) => x.kind)).toEqual(['cinema', 'digital']);
		expect(g[4][6]).toMatchObject({ day: '2026-11-01', inMonth: false });
		expect(g[4][6].items).toHaveLength(1);
	});

	it('groups the list by day', () => {
		const days = byDay([e(1, 'cinema', '2026-10-13T00:00:00Z'), e(2, 'digital', '2026-10-13T00:00:00Z'), e(3, 'physical', '2026-10-20T00:00:00Z')]);
		expect(days.map((d) => [d.day, d.items.length])).toEqual([
			['2026-10-13', 2],
			['2026-10-20', 1]
		]);
	});

	it('moves between months across years', () => {
		expect(shiftMonth(2026, 11, 1)).toEqual({ year: 2027, month: 0 });
		expect(shiftMonth(2026, 0, -1)).toEqual({ year: 2025, month: 11 });
		expect(ymd(new Date(2026, 0, 5))).toBe('2026-01-05');
	});

	it('preserves order for dense days without quadratic spreads', () => {
		const entries = Array.from({ length: 2000 }, (_, i) => e(i + 1, 'cinema', '2026-10-13T00:00:00Z'));
		const g = monthGrid(2026, 9, entries, '2026-10-13');
		const d13 = g.flat().find((d) => d.day === '2026-10-13')!;
		expect(d13.items).toHaveLength(2000);
		expect(d13.items[0].title_id).toBe(1);
		expect(d13.items[1999].title_id).toBe(2000);
	});
});

describe('calendar week', () => {
	it('starts weeks on Monday', () => {
		const s = weekStart(new Date(2026, 9, 18)); // A Sunday.
		expect(ymd(s)).toBe('2026-10-12');
	});

	it('opens on Cards, the address first, then the session pick; old layout links still land', () => {
		expect(startView(null, null)).toBe('cards');
		expect(startView(null, 'list')).toBe('list');
		expect(startView('cards', 'list')).toBe('cards');
		expect(viewFromAddress('2')).toBe('cards');
		expect(viewFromAddress('5')).toBe('cards');
		expect(viewFromAddress('now')).toBe('list');
		expect(viewFromAddress('week')).toBeNull();
	});

	it('opens on the view and follows saved to the account before what this tab picked', () => {
		const m = new Map([['holyarrs.calendar-view', 'cards'], ['holyarrs.calendar-follows', 'library']]);
		const store = { getItem: (k: string) => m.get(k) ?? null };
		expect(readView(store, 'list')).toBe('list');
		expect(readView(store, 'junk')).toBe('cards');
		expect(readFollows(store, 'everyone')).toBe('everyone');
		expect(readFollows(store, 7)).toBe('library');
	});

	it('remembers the view, and survives storage that throws', () => {
		const m = new Map<string, string>();
		const store = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
		expect(readView(store)).toBeNull();
		saveView('list', store);
		expect(readView(store)).toBe('list');
		const broken = { getItem: () => { throw new Error('no'); }, setItem: () => { throw new Error('no'); } };
		expect(readView(broken)).toBeNull();
		expect(() => saveView('cards', broken)).not.toThrow();
	});
});

describe('calendar artwork', () => {
	it('uses the still, then the backdrop, then the poster', () => {
		expect(entryArt({ ...e(1, 'episode', '2026-10-20'), still: 's.jpg', backdrop: 'b.jpg', poster: 'p.jpg' })).toBe('s.jpg');
		expect(entryArt({ ...e(1, 'episode', '2026-10-20'), backdrop: 'b.jpg', poster: 'p.jpg' })).toBe('b.jpg');
		expect(entryArt({ ...e(1, 'digital', '2026-10-20'), still: '', poster: 'p.jpg' })).toBe('p.jpg');
		expect(entryArt(e(1, 'digital', '2026-10-20'))).toBeNull();
	});
});

describe('status and filters', () => {
	const ep = (date: string, state?: string): CalendarEntry => ({ title_id: 1, name: 'X', kind: 'episode', date, air_day: date, timed: false, state });
	it('picks a status dot and filters', () => {
		expect(itemDot(ep('2026-10-20', 'in_library'), '2026-10-21')).toBe('have');
		expect(itemDot(ep('2026-10-20'), '2026-10-21')).toBe('missing');
		expect(itemDot(ep('2026-10-22'), '2026-10-21')).toBe('upcoming');
	});
	it('says when a date is on its way or stuck (#404)', () => {
		for (const s of ['searching', 'chosen', 'downloading', 'importing', 'held']) expect(itemDot(ep('2026-10-20', s), '2026-10-21')).toBe('getting');
		for (const s of ['failed', 'stalled', 'needs_a_decision', 'rejected']) expect(itemDot(ep('2026-10-22', s), '2026-10-21')).toBe('problem');
		expect(itemDot(ep('2026-10-20', 'wanted'), '2026-10-21')).toBe('missing');
		expect(itemDot(ep('2026-10-22', 'not_out_yet'), '2026-10-21')).toBe('upcoming');
		// Another Version downloading counts; one in the Library is enough to have it.
		expect(itemDot({ ...ep('2026-10-20', 'wanted'), versions: [{ label: 'A', state: 'wanted' }, { label: 'B', state: 'downloading' }] }, '2026-10-21')).toBe('getting');
		expect(itemDot({ ...ep('2026-10-20', 'failed'), versions: [{ label: 'A', state: 'failed' }, { label: 'B', state: 'in_library' }] }, '2026-10-21')).toBe('have');
		// A copy kept while a better one is wanted is still in the Library.
		expect(itemDot(ep('2026-10-20', 'better_wanted'), '2026-10-21')).toBe('have');
		// A movie with an odd or unknown state still falls back by its day.
		expect(itemDot({ title_id: 2, name: 'M', kind: 'digital', date: '2026-10-20', state: 'something_new' }, '2026-10-21')).toBe('missing');
	});
	it('picks the missing dates in view for one search (#404)', () => {
		const m = (kind: string, date: string, state?: string) => ({ title_id: 5, name: 'M', kind, date, state }) as CalendarEntry;
		const list = [ep('2026-10-20'), ep('2026-10-20'), ep('2026-10-22'), ep('2026-10-19', 'downloading'), ep('2026-10-19', 'failed'), ep('2026-10-19', 'in_library'), m('digital', '2026-10-18'), m('physical', '2026-10-19'), m('digital', '2026-10-18', 'better_wanted')];
		const got = missingToSearch(list, '2026-10-21');
		expect(got.map((e) => e.kind)).toEqual(['episode', 'digital']);
		expect(missingToSearch([], '2026-10-21')).toEqual([]);
	});
	it('reads a Library date not kept up to date apart from missing, and leaves it out of the one search (#1088)', () => {
		const off = (date: string, state?: string, kind = 'episode') => ({ ...ep(date, state), kind, keep_up_to_date: false }) as CalendarEntry;
		expect(itemDot(off('2026-10-20', 'wanted'), '2026-10-21')).toBe('notkept');
		expect(itemDot(off('2026-10-22', 'not_out_yet'), '2026-10-21')).toBe('notkept');
		expect(itemDot(off('2026-10-20', 'missing', 'album'), '2026-10-21')).toBe('notkept');
		expect(itemDot(off('2026-10-20', 'wanted', 'digital'), '2026-10-21')).toBe('notkept');
		// What it has, what is on its way and what is stuck still say so.
		expect(itemDot(off('2026-10-20', 'in_library'), '2026-10-21')).toBe('have');
		expect(itemDot(off('2026-10-20', 'downloading'), '2026-10-21')).toBe('getting');
		expect(itemDot(off('2026-10-20', 'failed'), '2026-10-21')).toBe('problem');
		// Kept, or a followed show not in the Library yet (no title id, no flag), stays missing.
		expect(itemDot({ ...ep('2026-10-20', 'wanted'), keep_up_to_date: true }, '2026-10-21')).toBe('missing');
		expect(itemDot({ name: 'W', kind: 'episode', date: '2026-10-20', keep_up_to_date: false } as CalendarEntry, '2026-10-21')).toBe('missing');
		expect(missingToSearch([off('2026-10-20', 'wanted'), { ...ep('2026-10-20', 'wanted'), item_id: 2, keep_up_to_date: true }], '2026-10-21').map((e) => e.keep_up_to_date)).toEqual([true]);
		// One date can still be searched by hand, as in the old apps.
		expect(canSearch(off('2026-10-20', 'wanted'), '2026-10-21')).toBe(true);
	});
	it('searches one date from the window', () => {
		expect(canSearch(ep('2026-10-22'), '2026-10-21')).toBe(true);
		expect(canSearch(ep('2026-10-20', 'in_library'), '2026-10-21')).toBe(false);
		expect(searchBody({ kind: 'episode', item_id: 7 })).toEqual({ item_id: 7 });
		expect(searchBody({ kind: 'album', part_id: 9 })).toEqual({ album_id: 9 });
		expect(searchBody({ kind: 'digital' })).toEqual({});
	});
});

describe('one date per movie', () => {
	const mv = (id: number, kind: CalendarEntry['kind'], day: string): CalendarEntry => ({ title_id: id, name: `Movie ${id}`, kind, date: `${day}T00:00:00Z` });
	it('keeps the home date (the earlier of digital and disc), else the cinema date', () => {
		const out = oneMovieDate([mv(1, 'cinema', '2026-11-01'), mv(1, 'digital', '2026-12-01'), mv(1, 'physical', '2026-12-20'), mv(2, 'cinema', '2026-11-05')]);
		expect(out.map((x) => [x.title_id, x.kind])).toEqual([
			[1, 'digital'],
			[2, 'cinema']
		]);
		expect(oneMovieDate([mv(3, 'digital', '2026-12-01'), mv(3, 'physical', '2026-12-01')])).toHaveLength(1);
	});
	it('lets the title decide when its home date is outside the days loaded, and marks a movie in the Library', () => {
		const facts = new Map<number, MovieFacts>([[1, { cinema: '2026-11-01', digital: '2027-01-10', have: false }], [2, { cinema: '2026-11-05', have: true }]]);
		const out = oneMovieDate([mv(1, 'cinema', '2026-11-01'), mv(2, 'cinema', '2026-11-05'), { title_id: 9, name: 'Show', kind: 'episode', date: '2026-11-02', air_day: '2026-11-02' }], facts);
		expect(out.map((x) => x.title_id)).toEqual([2, 9]);
		expect(out[0].state).toBe('in_library');
		expect(itemDot(out[0], '2026-11-10')).toBe('have');
		expect(movieFacts({ cinema_date: '2026-11-01T00:00:00Z', slots: [{ state: 'in_library' } as never] })).toMatchObject({ cinema: '2026-11-01', have: true });
	});
	it('builds movieFacts from calendar entries and marks versions in the Library', () => {
		const entries: CalendarEntry[] = [
			{ ...mv(1, 'cinema', '2026-11-01'), cinema_date: '2026-11-01T00:00:00Z', digital_date: '2027-01-10T00:00:00Z', state: 'missing' },
			{ ...mv(2, 'cinema', '2026-11-05'), cinema_date: '2026-11-05T00:00:00Z', physical_date: '2026-12-20T00:00:00Z', versions: [{ label: '4K', state: 'better_wanted' }] },
			{ ...mv(2, 'physical', '2026-12-20'), cinema_date: '2026-11-05T00:00:00Z', physical_date: '2026-12-20T00:00:00Z', versions: [{ label: '4K', state: 'better_wanted' }] },
			{ title_id: 9, name: 'Show', kind: 'episode', date: '2026-11-02', air_day: '2026-11-02', state: 'in_library' }
		];
		const facts = movieFactsFromEntries(entries);
		expect(facts.has(9)).toBe(false);
		expect(facts.get(1)).toEqual({ cinema: '2026-11-01', digital: '2027-01-10', physical: undefined, have: false });
		expect(facts.get(2)).toEqual({ cinema: '2026-11-05', digital: undefined, physical: '2026-12-20', have: true });
		const shown = oneMovieDate(entries, facts);
		expect(shown.map((x) => [x.title_id, x.kind])).toEqual([[2, 'physical'], [9, 'episode']]);
		expect(shown[0].state).toBe('in_library');
	});
	it('shows only the picked date, leaving off a movie without it', () => {
		const list = [mv(1, 'cinema', '2026-11-01'), mv(1, 'digital', '2026-12-01'), mv(1, 'physical', '2026-12-20'), mv(2, 'cinema', '2026-11-05')];
		const kinds = (pick: 'cinema' | 'digital' | 'physical') => oneMovieDate(list, new Map(), pick).map((x) => [x.title_id, x.kind]);
		expect(kinds('physical')).toEqual([[1, 'physical']]);
		expect(kinds('digital')).toEqual([[1, 'digital']]);
		expect(kinds('cinema')).toEqual([[1, 'cinema'], [2, 'cinema']]);
		const facts: MovieFacts = { cinema: '2026-11-01', physical: '2026-12-20', have: false };
		expect([movieDay(facts), movieDay(facts, 'cinema'), movieDay(facts, 'digital')]).toEqual(['2026-12-20', '2026-11-01', undefined]);
	});
	it('does not call a movie missing on its cinema day while its home release is ahead', () => {
		const inCinemas: CalendarEntry = { ...mv(1, 'cinema', '2026-11-01'), home_date: '2027-01-05T00:00:00Z' };
		expect(itemDot(inCinemas, '2026-12-01')).toBe('upcoming');
		expect(itemDot(inCinemas, '2027-02-01')).toBe('missing');
	});
	it('takes the movie date from the address, then the account, then the tab, else the home release', () => {
		const m = new Map<string, string>();
		const store = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
		expect(startMovieDate(null, store, undefined)).toBe('home');
		saveMovieDate('digital', store);
		expect(startMovieDate('nonsense', store, undefined)).toBe('digital');
		expect(startMovieDate(null, store, 'cinema')).toBe('cinema');
		expect(startMovieDate('physical', store, 'cinema')).toBe('physical');
	});
});

describe('follows', () => {
	const ep = (id: number, extra: Partial<CalendarEntry> = {}): CalendarEntry => ({ title_id: id, name: 'X', kind: 'episode', date: '2026-10-20', air_day: '2026-10-20', ...extra });
	const mineE = ep(1, { following: true, followers: [{ id: 1, name: 'luis', me: true }] });
	const anaE = ep(2, { followers: [{ id: 2, name: 'Ana' }] });
	const hiddenE = ep(3, { followers_hidden: 2 });
	const noneE = ep(4, { keep_up_to_date: true });
	it('shows what I follow, what anyone follows, the whole Library, or what it keeps up to date', () => {
		expect([mineE, anaE, hiddenE, noneE].filter((e) => followsOk(e, 'mine')).map((e) => e.title_id)).toEqual([1]);
		expect([mineE, anaE, hiddenE, noneE].filter((e) => followsOk(e, 'everyone')).map((e) => e.title_id)).toEqual([1, 2, 3]);
		expect([mineE, anaE, hiddenE, noneE].filter((e) => followsOk(e, 'library')).map((e) => e.title_id)).toEqual([1, 2, 3, 4]);
		expect([mineE, anaE, hiddenE, noneE].filter((e) => followsOk(e, 'kept')).map((e) => e.title_id)).toEqual([4]);
	});
	it('says who follows', () => {
		expect(followerNames(mineE)).toBe('You');
		expect(followerNames(hiddenE)).toBe('2 people');
		expect(followerNames(ep(5, { followers: [{ id: 1, name: 'luis', me: true }, { id: 2, name: 'Ana' }], followers_hidden: 1 }))).toBe('You, Ana and 1 other');
		expect(followerNames(noneE)).toBe('');
	});
	it('follows and unfollows in place', () => {
		const on = withFollow(anaE, true, { name: 'luis' });
		expect(on.following).toBe(true);
		expect(on.followers?.map((p) => p.name)).toEqual(['Ana', 'luis']);
		const off = withFollow(on, false, { name: 'luis' });
		expect(off.following).toBe(false);
		expect(off.followers?.map((p) => p.name)).toEqual(['Ana']);
	});
	it('opens on My follows, else the Whole Library, and keeps the pick for the session', () => {
		expect(startFollows(null, 3, 2)).toBe('mine');
		expect(startFollows(null, 0, 2)).toBe('library');
		expect(startFollows('everyone', 3, 2)).toBe('everyone');
		expect(startFollows('everyone', 3, 1)).toBe('mine');
		expect(startFollows('library', 3, 1)).toBe('library');
		const m = new Map<string, string>();
		const store = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
		expect(readFollows(store)).toBeNull();
		saveFollows('everyone', store);
		expect(readFollows(store)).toBe('everyone');
		const broken = { getItem: () => { throw new Error('no'); }, setItem: () => { throw new Error('no'); } };
		expect(readFollows(broken)).toBeNull();
		expect(() => saveFollows('mine', broken)).not.toThrow();
	});
});

describe('calendar range', () => {
	it('moves by days across months', () => {
		expect(ymd(addDays(new Date(2026, 9, 27), -30))).toBe('2026-09-27');
		expect(ymd(addDays(new Date(2026, 11, 31), 1))).toBe('2027-01-01');
	});
	it('splits a long query into pieces the server takes', () => {
		expect(rangeChunks('2026-10-01', '2026-10-08')).toEqual([{ from: '2026-10-01', to: '2026-10-08' }]);
		const c = rangeChunks('2025-10-27', '2026-12-08');
		expect(c).toHaveLength(2);
		expect(c[0].from).toBe('2025-10-27');
		expect(c[0].to).toBe(c[1].from);
		expect(c[1].to).toBe('2026-12-08');
		expect(rangeChunks('2026-10-01', '2026-10-01')).toEqual([]);
	});
	it('reads the titles in the address, old and new words', () => {
		expect(titlesFromAddress('shows')).toBe('shows');
		expect(titlesFromAddress('all')).toBe('all');
		expect(titlesFromAddress('everything')).toBe('all');
		expect(titlesFromAddress(null)).toBe('all');
	});
});

describe('bannerArt', () => {
	it('uses the textless banner and logo, then the backdrop and still', () => {
		const ep: BannerEntry = { title_id: 1, name: 'X', kind: 'episode', date: '2026-10-20', banner: 'b', logo: 'l', backdrop: 'd', still: 's' };
		expect(bannerArt(ep)).toEqual({ images: ['b', 'd', 's'], logo: 'l' });
		expect(bannerArt({ ...ep, banner: undefined, logo: undefined })).toEqual({ images: ['d', 's'], logo: null });
	});
	it('music: the artist wide picture, else the cover', () => {
		expect(bannerArt({ title_id: 2, name: 'A', kind: 'album', date: '2026-10-20', banner: 'w', poster: 'c', still: 's' }).images).toEqual(['w', 'c']);
	});
});

describe('dayMarks', () => {
	it('gives each kind of date on a day one dot, in a fixed order', () => {
		const day = (...kinds: CalendarEntry['kind'][]) => kinds.map((kind) => ({ kind }));
		expect(dayMarks(day('album', 'physical', 'episode', 'cinema', 'episode', 'digital'))).toEqual(['cinema', 'digital', 'physical', 'episode', 'album']);
		expect(dayMarks(day('digital', 'digital'))).toEqual(['digital']);
		expect(dayMarks([])).toEqual([]);
	});
});
