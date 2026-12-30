import { afterEach, describe, expect, it, vi } from 'vitest';
import { lang } from '#lib/core/i18n/i18n.svelte.ts';
import {
	accountMissing,
	canUndoSync,
	fromWords,
	jobsDone,
	kindCovers,
	kindLabel,
	langChoices,
	langName,
	titleChoices,
	matchTitles,
	titleIndex,
	followOption,
	hasSearch,
	oncePer,
	optionTitle,
	missing,
	missingName,
	missingQuery,
	missingWords,
	offsetWords,
	ours,
	passes,
	present,
	scoreLines,
	siteBody,
	siteForm,
	siteState,
	sourceLabel,
	syncBody,
	wantLabel,
	wishLine,
	wishProblem,
	madeLabel,
	translateBody,
	translateSources,
	translatorBody,
	type SiteKind,
	type SiteView,
	type SubtitleRow
} from './api.ts';

const langs = [
	{ code: 'en', name: 'English' },
	{ code: 'es', name: 'Spanish' }
];
const when = (s: string) => `at ${s}`;

function row(p: Partial<SubtitleRow>): SubtitleRow {
	return { ID: 1, file_id: 1, language: 'en', forced: false, hearing_impaired: false, place: 'beside', score_parts: [], origin: 'fetched', state: 'present', tries: 0, sync: {}, ...p };
}

describe('wishes', () => {
	it('says a wish in words', () => {
		expect(wantLabel({ language: 'es', hearing_impaired: 'hi', forced: true }, langs)).toBe('Spanish, hearing-impaired only, forced only');
		expect(wantLabel({ language: 'en', hearing_impaired: 'normal', forced: false }, langs)).toBe('English');
		expect(wantLabel({ language: 'xx', hearing_impaired: 'either', forced: false }, langs)).toBe('xx, normal or hearing-impaired');
		expect(wantLabel({ language: 'es', hearing_impaired: 'normal', forced: false, audio: 'missing' }, langs)).toBe('Spanish, only without Spanish audio');
		expect(wantLabel({ language: 'en', hearing_impaired: 'normal', forced: true, audio: 'present' }, langs)).toBe('English, forced only, only with English audio');
		expect(wishLine([], langs)).toBe('None');
		expect(wishLine([{ language: 'en', hearing_impaired: 'normal', forced: false }, { language: 'es', hearing_impaired: 'normal', forced: false }], langs)).toBe('English · Spanish');
	});
	it('says where a wish comes from', () => {
		expect(fromWords('default', true)).toBe('the default languages');
		expect(fromWords('title', true)).toBe('set for this movie');
		expect(fromWords('title', false)).toBe('set for this show');
		expect(fromWords('episode', false)).toBe('set for this episode');
	});
	it('refuses a language twice unless once forced', () => {
		const en = { language: 'en', hearing_impaired: 'normal' as const, forced: false };
		expect(wishProblem([en])).toBe('');
		expect(wishProblem([en, { ...en, forced: true }])).toBe('');
		expect(wishProblem([en, en])).toMatch(/twice/);
		expect(wishProblem([{ ...en, language: '' }])).toMatch(/Pick a language/);
		expect(wishProblem(Array.from({ length: 11 }, (_, i) => ({ ...en, language: 'l' + i })))).toMatch(/10/);
	});
});

describe('present and missing subtitles', () => {
	it('names kind and source', () => {
		expect(kindLabel({ forced: true, hearing_impaired: true })).toBe('Forced');
		expect(kindLabel({ forced: false, hearing_impaired: true })).toBe('Hearing-impaired');
		expect(sourceLabel({ place: 'built_in', origin: 'found', codec: 'S_TEXT/UTF8' })).toBe('Inside the video (S_TEXT/UTF8)');
		expect(sourceLabel({ place: 'beside', origin: 'found' })).toBe('Found beside the video');
		expect(sourceLabel({ place: 'beside', origin: 'fetched', site: 'Lab' })).toBe('From Lab');
		expect(sourceLabel({ place: 'beside', origin: 'by_hand', site: 'Lab' })).toBe('Chosen by hand from Lab');
	});
	it('only offers fixes for files HolyArrs saved', () => {
		expect(ours(row({}))).toBe(true);
		expect(ours(row({ origin: 'found' }))).toBe(false);
		expect(ours(row({ place: 'built_in' }))).toBe(false);
		expect(ours(row({ state: 'replaced' }))).toBe(false);
	});
	it('splits present from missing', () => {
		const rows = [row({ ID: 1, language: 'es' }), row({ ID: 2, place: 'built_in', language: 'fr' }), row({ ID: 3, place: 'wish', state: 'wanted' }), row({ ID: 4, state: 'replaced' })];
		expect(present(rows).map((r) => r.ID)).toEqual([2, 1]);
		expect(missing(rows).map((r) => r.ID)).toEqual([3]);
	});
	it('says why a subtitle is still missing', () => {
		expect(missingWords({ state: 'wanted', tries: 0 }, when)).toBe('Not looked for yet');
		expect(missingWords({ state: 'wanted', tries: 2 }, when)).toBe('Not found yet (2 tries)');
		expect(missingWords({ state: 'none_good_enough', tries: 1, next_try_at: 'noon' }, when)).toBe('None over the Pass mark yet (1 try); next try at noon');
	});
	it('names missing rows and builds the list query', () => {
		expect(missingName({ title: 'Show', kind: 'episode', season: 1, episode: 2 })).toBe('Show S01E02');
		expect(missingName({ title: 'Movie', kind: 'movie' })).toBe('Movie');
		expect(missingQuery({ language: 'es', kind: 'movie', title: 3 }, 100, 0)).toBe('language=es&kind=movie&title=3&limit=100');
		expect(missingQuery({}, 50, 100)).toBe('limit=50&offset=100');
	});
});

describe('sites', () => {
	const acct: SiteKind = { kind: 'fake_account', name: 'Lab with account', movies: true, shows: true, needs_account: true, account: ['api_key'] };
	const open: SiteKind = { kind: 'fake', name: 'Lab', movies: true, shows: false, needs_account: false };
	it('says the state in plain words', () => {
		const base = { state: 'enabled' as const, pause_reason: null, paused_until: null, has_account: false };
		expect(siteState(base, acct, when).label).toBe('Needs your account');
		expect(siteState(base, open, when).label).toBe('On');
		expect(siteState({ ...base, state: 'disabled' }, open, when).text).toMatch(/Paused by you/);
		expect(siteState({ ...base, state: 'paused', pause_reason: 'rate_limited', paused_until: 'noon' }, open, when).text).toBe(
			'Resting until at noon: it asked HolyArrs to slow down. HolyArrs tries it again after that.'
		);
		expect(siteState({ ...base, state: 'paused', pause_reason: 'refused', paused_until: 'noon', pause_said: '403 Forbidden: You cannot consume this service' }, open, when).text).toBe(
			'Resting until at noon: it turned HolyArrs away for now. HolyArrs tries it again after that. The site said: 403 Forbidden: You cannot consume this service'
		);
		expect(kindCovers(open)).toBe('movies only');
	});
	it('needs the account details before a save, and keeps stored ones', () => {
		const f = siteForm(acct);
		expect(accountMissing(acct, f, false)).toEqual(['api_key']);
		expect(accountMissing(acct, f, true)).toEqual([]);
		expect(accountMissing(acct, { ...f, api_key: 'k' }, false)).toEqual([]);
		expect(accountMissing(open, f, false)).toEqual([]);
	});
	it('starts a default-off kind turned off, and needs every OpenSubtitles.com detail', () => {
		const pn: SiteKind = { kind: 'podnapisi', name: 'Podnapisi', movies: true, shows: true, needs_account: false, default_off: true };
		expect(siteForm(pn).enabled).toBe(false);
		expect(siteForm(open).enabled).toBe(true);
		const os: SiteKind = { kind: 'opensubtitles', name: 'OpenSubtitles.com', movies: true, shows: true, needs_account: true, account: ['api_key', 'username', 'password'] };
		expect(accountMissing(os, { ...siteForm(os), api_key: 'k' }, false)).toEqual(['username', 'password']);
	});
	it('starts a plugin site at plugin:// with its machine-made switch on', () => {
		const pl: SiteKind = { kind: 'plugin', name: 'Plugin', movies: true, shows: true, needs_account: false };
		expect(siteForm(pl)).toMatchObject({ url: 'plugin://', machine_made: true });
		expect(siteForm(open)).toMatchObject({ machine_made: false });
		expect(siteForm(pl, { url: 'plugin://ws', machine_made: false } as SiteView)).toMatchObject({ url: 'plugin://ws', machine_made: false });
	});
	it('sends account details only when typed', () => {
		const f = siteForm(open);
		expect(siteBody(f)).not.toHaveProperty('api_key');
		expect(siteBody({ ...f, api_key: 'k', priority: '3' as unknown as number })).toMatchObject({ api_key: 'k', priority: 3 });
	});
});

describe('scores, sync and progress', () => {
	it('lists what matched first', () => {
		const lines = scoreLines([
			{ name: 'group', points: 0, matched: false },
			{ name: 'name', points: 34, matched: true }
		]);
		expect(lines).toEqual([
			{ text: '+34 name matches', matched: true },
			{ text: 'release group does not match', matched: false }
		]);
		expect(
			scoreLines([
				{ name: 'hash', points: 0, matched: true, state: 'match' },
				{ name: 'group', points: 0, matched: false, state: 'unknown' },
				{ name: 'sync', points: 3, matched: false, state: 'unknown' }
			]).map((l) => l.text)
		).toEqual(['made for this exact video file', 'release group unknown', '+3 frame rate unknown']);
		expect(passes(70, 70)).toBe(true);
		expect(passes(69, 70)).toBe(false);
	});
	it('builds a Sync fix', () => {
		expect(syncBody(1500, { on: false, from: 25, to: 23.976 })).toEqual({ offset_ms: 1500 });
		expect(syncBody(0, { on: true, from: 25, to: 23.976 })).toEqual({ from_fps: 25, to_fps: 23.976 });
		expect(syncBody(0, { on: true, from: 25, to: 25 })).toEqual({});
		expect(offsetWords(-500)).toBe('0.5 seconds earlier');
		expect(offsetWords(1000)).toBe('1 second later');
		expect(offsetWords(0)).toBe('No shift');
	});
	it('counts ended Jobs', () => {
		expect(jobsDone([1, 2, 3], { 1: 'done', 2: 'running', 3: 'failed' })).toBe(2);
	});
});

describe('translation', () => {
	const row = (o: Partial<SubtitleRow>): SubtitleRow => ({ ID: 1, file_id: 1, language: 'en', forced: false, hearing_impaired: false, place: 'beside', score_parts: [], origin: 'found', state: 'present', tries: 0, sync: {}, ...o });
	it('names what made a subtitle', () => {
		expect(madeLabel(undefined)).toBe('');
		expect(madeLabel('ai_translated')).not.toBe('');
		expect(madeLabel('transcribed')).not.toBe('');
		expect(madeLabel('transcribed')).not.toBe(madeLabel('machine_translated'));
	});
	it('offers text subtitles in other languages only', () => {
		const rows = [
			row({ ID: 1, relative_path: 'a.en.srt' }),
			row({ ID: 2, place: 'built_in', track_index: 3 }),
			row({ ID: 3, place: 'built_in', track_index: 4, picture: true }),
			row({ ID: 4, language: 'pt-br', relative_path: 'a.pt-BR.srt' }),
			row({ ID: 5, place: 'wish', state: 'wanted' })
		];
		expect(translateSources(rows, 'pt-br').map((r) => r.ID)).toEqual([2, 1]);
	});
	it('builds the translate request', () => {
		expect(translateBody({ language: 'pt-br', forced: false }, row({ relative_path: 'a.en.srt' }))).toEqual({ language: 'pt-br', from: 'en', source: 'beside', path: 'a.en.srt' });
		expect(translateBody({ language: 'pt-br', forced: true }, row({ place: 'built_in', track_index: 2 }))).toEqual({ language: 'pt-br', from: 'en', forced: true, source: 'built_in', track: 2 });
	});
	it('keeps the stored key unless one is typed or cleared', () => {
		const f = { kind: 'openai' as const, url: ' http://x/v1 ', model: 'm', has_key: true, built_in_auto: false, key: '', clear_key: false };
		expect(translatorBody(f)).toEqual({ kind: 'openai', url: 'http://x/v1', model: 'm', built_in_auto: false });
		expect(translatorBody({ ...f, key: 'k' }).key).toBe('k');
		expect(translatorBody({ ...f, clear_key: true }).clear_key).toBe(true);
		expect(translatorBody({ ...f, kind: 'lingarr' }).model).toBe('');
	});
	it('sends the machine-made switch with a site', () => {
		const k: SiteKind = { kind: 'opensubtitles', name: 'OpenSubtitles', movies: true, shows: true, needs_account: false };
		expect(siteBody({ ...siteForm(k), machine_made: true }).machine_made).toBe(true);
	});
});

describe('canUndoSync', () => {
	it('offers Undo only while a Sync fix noted where the text from before waits', () => {
		expect(canUndoSync({ sync: { from_subtitle_id: 4, offset_ms: 1500, original: '.holyarrs-replaced/2026-12-04/The Lantern (2010)/x.en.srt' } })).toBe(true);
		expect(canUndoSync({ sync: { from_subtitle_id: 4, offset_ms: 1500 } })).toBe(false); // synced before Undo existed
		expect(canUndoSync({ sync: { original: '' } })).toBe(false);
		expect(canUndoSync({ sync: { original: 7 } })).toBe(false);
		expect(canUndoSync({ sync: null as unknown as Record<string, unknown> })).toBe(false);
	});
});

describe('langName', () => {
	const start = lang.value;
	afterEach(() => void (lang.value = start));
	const langs = [{ code: 'fr', name: 'French' }, { code: 'zh-yue', name: 'Chinese (Cantonese)' }, { code: 'xx', name: 'Odd one' }];
	it('keeps the server name in English and names it in the picked language (#2053)', () => {
		expect(langName('zh-yue', langs)).toBe('Chinese (Cantonese)');
		lang.value = 'es';
		expect(langs.map((l) => langName(l.code, langs))).toEqual(['francés', 'cantonés', 'Odd one']);
		expect(langName('', langs)).toBe('');
	});
	it('sorts the pickers by the names shown (#2053)', () => {
		const some = [{ code: 'en', name: 'English' }, { code: 'fr', name: 'French' }, { code: 'de', name: 'German' }];
		const titles = [{ name: 'Zorro' }, { name: 'Ángel' }, { name: 'Bambi' }];
		expect(langChoices(some)).toEqual(some);
		expect(titleChoices(titles)).toEqual(titles);
		lang.value = 'es';
		expect(langChoices(some).map((l) => l.name)).toEqual(['alemán', 'francés', 'inglés']);
		expect(titleChoices(titles).map((x) => x.name)).toEqual(['Ángel', 'Bambi', 'Zorro']);
	});
	it('the title filter sorts and folds the names once, not on every keystroke', () => {
		lang.value = 'es';
		const titles = Array.from({ length: 200 }, (_, i) => ({ name: `Película ${200 - i}` }));
		const idx = titleIndex(titles);
		const normalize = vi.spyOn(String.prototype, 'normalize');
		const compare = vi.spyOn(String.prototype, 'localeCompare');
		for (const q of ['p', 'pe', 'pel', 'película 1']) matchTitles(idx, q);
		expect(compare).not.toHaveBeenCalled();
		expect(normalize).toHaveBeenCalledTimes(4);
		normalize.mockRestore();
		compare.mockRestore();
	});
	it('the title filter reads the title at an arrow-key place', () => {
		const shown = [{ id: 7 }, { id: 9 }];
		expect(optionTitle(0, shown)).toBe(0);
		expect(optionTitle(2, shown)).toBe(9);
		expect(optionTitle(5, shown)).toBeUndefined();
		expect(optionTitle(-1, shown)).toBeUndefined();
	});
	it('the arrow-key place follows its title when a refresh changes the list', () => {
		const before = [{ id: 3 }, { id: 5 }, { id: 7 }, { id: 9 }];
		// An earlier title left: the place moves up with the title it was on.
		expect(followOption(3, before, [{ id: 3 }, { id: 7 }, { id: 9 }])).toBe(2);
		// A title came in ahead of it: the place moves down.
		expect(followOption(2, before, [{ id: 1 }, { id: 3 }, { id: 5 }])).toBe(3);
		// Its own title left: the place clears, and Enter falls back to what was typed.
		expect(followOption(4, before, [{ id: 3 }, { id: 5 }])).toBe(-1);
		// All of them and no place stay as they are.
		expect(followOption(0, before, [])).toBe(0);
		expect(followOption(-1, before, [{ id: 3 }])).toBe(-1);
	});
	it('punctuation alone is nothing to search for', () => {
		expect(hasSearch('?')).toBe(false);
		expect(hasSearch(' - ')).toBe(false);
		expect(hasSearch('')).toBe(false);
		expect(hasSearch('&')).toBe(true);
		expect(hasSearch('é')).toBe(true);
		expect(hasSearch('2015')).toBe(true);
	});
	it('the title filter matches every typed word and lists only the first matches', () => {
		const titles = [{ name: 'Ángel Falls' }, { name: 'The Angel' }, { name: 'Bambi' }, { name: 'Fallen Angels' }];
		const idx = titleIndex(titles);
		expect(matchTitles(idx, '').shown.map((x) => x.name)).toEqual(titles.map((x) => x.name));
		expect(matchTitles(idx, 'ANGEL').shown.map((x) => x.name)).toEqual(['Ángel Falls', 'The Angel', 'Fallen Angels']);
		expect(matchTitles(idx, 'fall angel').shown.map((x) => x.name)).toEqual(['Ángel Falls', 'Fallen Angels']);
		expect(matchTitles(idx, 'zebra')).toEqual({ shown: [], more: false });
		const many = Array.from({ length: 120 }, (_, i) => ({ name: `Film ${i}` }));
		const first = matchTitles(titleIndex(many), 'film');
		expect(first.shown).toHaveLength(50);
		expect(first.more).toBe(true);
		expect(matchTitles(titleIndex(many), 'film 11')).toEqual({ shown: [{ name: 'Film 11' }, ...many.slice(110, 120)], more: false });
	});
	it('the title filter tells same-named titles apart by the year the options show', () => {
		const titles = [
			{ name: 'Dune', year: 1984 },
			{ name: 'Dune', year: 2021 },
			{ name: 'Dune Drifters' }
		];
		const idx = titleIndex(titles);
		expect(matchTitles(idx, 'dune').shown).toEqual(titles);
		expect(matchTitles(idx, 'dune 2021').shown).toEqual([titles[1]]);
		expect(matchTitles(idx, 'Dune (2021)').shown).toEqual([titles[1]]);
		expect(matchTitles(idx, '(1984)').shown).toEqual([titles[0]]);
	});
	it('the title filter matches past punctuation and reads & as and', () => {
		const titles = [{ name: 'Paper-Kite' }, { name: "Ada's Garden" }, { name: 'Salt & Stone' }, { name: 'Andes' }];
		const idx = titleIndex(titles);
		const names = (q: string) => matchTitles(idx, q).shown.map((x) => x.name);
		expect(names('paperkite')).toEqual(['Paper-Kite']);
		expect(names('paper kite')).toEqual(['Paper-Kite']);
		expect(names('adas')).toEqual(["Ada's Garden"]);
		expect(names("ada's")).toEqual(["Ada's Garden"]);
		expect(names('salt and stone')).toEqual(['Salt & Stone']);
		expect(names('salt & stone')).toEqual(['Salt & Stone']);
	});
	it('the title filter re-reads its list once per wait, however many changes come in', () => {
		vi.useFakeTimers();
		const run = vi.fn();
		const later = oncePer(run, 30_000);
		later.soon();
		for (let s = 0; s < 25; s += 5) {
			vi.advanceTimersByTime(5_000);
			later.soon();
		}
		expect(run).not.toHaveBeenCalled();
		vi.advanceTimersByTime(5_000);
		expect(run).toHaveBeenCalledTimes(1);
		later.soon();
		vi.advanceTimersByTime(30_000);
		expect(run).toHaveBeenCalledTimes(2);
		later.soon();
		later.stop();
		vi.advanceTimersByTime(30_000);
		expect(run).toHaveBeenCalledTimes(2);
		vi.useRealTimers();
	});
});
