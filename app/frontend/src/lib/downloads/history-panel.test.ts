import { panelView, pathBits, shortPath, whenText, type PanelContext } from './history-panel.ts';
import { groupDownloads, type HistoryRow } from './history.ts';
import { afterEach, describe, expect, it } from 'vitest';
import { lang } from '#lib/core/i18n/i18n.svelte.ts';
import type { EventRecord } from '../core/types.ts';

let id = 0;
const now = new Date(2026, 10, 5, 22, 36);
const at = (d: number, h: number, m = 0) => new Date(2026, 10, d, h, m).toISOString();
const ev = (Kind: string, extra: Partial<EventRecord> = {}): EventRecord => ({ ID: ++id, At: at(5, 22), Kind, Summary: Kind, TitleID: null, ...extra });
const one = (e: EventRecord): HistoryRow => ({ key: `e${e.ID}`, head: e, events: [e], steps: [] });
const ctx: PanelContext = { now, titles: new Map([[1, { kind: 'show', artwork: ['p.jpg'] }], [2, { kind: 'movie', artwork: [] }], [3, { kind: 'artist', artwork: ['a.jpg'] }]]), people: new Map([[2, 'home'], [3, 'Maya'], [5, 'agent-check']]) };
const facts = (v: ReturnType<typeof panelView>) => v.facts.map((f) => [f.label, f.value]);
const root = 'D:\\media';

describe('when', () => {
	it('says the day and clock, relative only on the same day', () => {
		expect(whenText(at(5, 22, 0), now)).toEqual({ text: 'Today, 10:00 PM', ago: '36 min ago' });
		expect(whenText(at(5, 22, 36), now).ago).toBe('just now');
		expect(whenText(at(5, 17, 51), now).ago).toBe('4 h ago');
		expect(whenText(at(4, 16, 50), now)).toEqual({ text: 'Yesterday, 4:50 PM', ago: '' });
		expect(whenText(new Date(2026, 9, 21, 15, 5).toISOString(), now).text).toBe('Oct 21, 3:05 PM');
		expect(whenText(new Date(2025, 9, 21, 15, 5).toISOString(), now).text).toBe('Oct 21, 2025, 3:05 PM');
	});
});

describe('paths', () => {
	it('shows a path from the Library folder down', () => {
		expect(shortPath(`${root}\\movies\\Heat (1995)\\Heat (1995) 1080p WEB.mkv`, 'Heat')).toBe('movies\\Heat (1995)\\Heat (1995) 1080p WEB.mkv');
		expect(shortPath(`${root}\\movies\\_loose\\Heat.1995.1080p.WEB.mkv`, 'Heat')).toBe('_loose\\Heat.1995.1080p.WEB.mkv');
		expect(shortPath(`${root}\\music`)).toBe('music');
		expect(shortPath('Ted Lasso (2020)/Season 4/x.mkv', 'Ted Lasso')).toBe('Ted Lasso (2020)/Season 4/x.mkv');
		expect(pathBits('movies\\Heat (1995)\\Heat.mkv')).toEqual(['movies\\', 'Heat (1995)\\', 'Heat.mkv']);
		expect(pathBits('a/bbbbbbbbbb/cccccccccc/d.mkv', 20)).toEqual(['…/cccccccccc/', 'd.mkv']);
		expect(pathBits('a/' + 'x'.repeat(30) + '.mkv', 20)).toEqual(['…/' + 'x'.repeat(30) + '.mkv']);
	});
});

describe('panelView', () => {
	it('an episode out now: Added, the episode, Aired, When alone', () => {
		const v = panelView(one(ev('gate_opened', { TitleID: 1, title_name: "Grey's Anatomy", episode: 'S23E04 Love on the Brain', Actor: { kind: 'system' } })), ctx);
		expect([v.verb.word, v.title, v.meta, v.line]).toEqual(['Added', "Grey's Anatomy", 'S23 E04 · Love on the Brain', 'Aired']);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM']]);
		expect(v.art).toEqual({ src: 'p.jpg', name: "Grey's Anatomy", square: false });
	});
	it('a Library folder out of reach: the folder as title, the count, the folder', () => {
		const v = panelView(one(ev('library_folder_unreachable', { Summary: 'Library folder Music: 1347 of 1347 files are gone at once; is a drive or share not mounted? No file was marked missing', Actor: { kind: 'job', id: 1 }, Data: { gone: 1347, known: 1347, path: `${root}\\music`, reason: 'most files gone at once' } })), ctx);
		expect([v.verb.word, v.title, v.meta, v.line, v.art]).toEqual(['Failed', 'Music folder', '', 'All 1,347 files gone', null]);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['Folder', 'music']]);
		expect(v.facts[1]).toMatchObject({ mono: true, full: `${root}\\music` });
	});
	it('a sign-in: the person as title, no By', () => {
		const v = panelView(one(ev('signed_in', { Summary: 'agent-check signed in', Actor: { kind: 'user', id: 5 }, actor_name: 'agent-check', Data: { name: 'agent-check' } })), ctx);
		expect([v.verb.word, v.title, v.line]).toEqual(['System', 'agent-check', 'Signed in']);
		expect(facts(v).map((f) => f[0])).toEqual(['When']);
		expect(v.actions).toEqual([]);
	});
	it("a deleted person's sign-in: the title is marked", () => {
		const v = panelView(one(ev('signed_in', { Summary: 'maria signed in', Actor: { kind: 'user', id: 7 }, actor_name: 'maria⁣7', Data: { name: 'maria' } })), ctx);
		expect(v.title).toBe('⁣maria⁤');
		const w = panelView(one(ev('signed_in', { Summary: 'maria signed in', Actor: { kind: 'user', id: 9 }, actor_name: 'maria', Data: { name: 'maria' } })), ctx);
		expect(w.title).toBe('maria');
	});
	it('a download: the steps instead of a line, the download facts', () => {
		const [row] = groupDownloads([
			ev('download_sent', { TitleID: 1, title_name: 'Slow Horses', episode: 'S03E04 Uninvited Guests', DownloadID: 14, Actor: { kind: 'system' }, Data: { downloader: 'Stand-in', release: 'Slow.Horses.S03E04.1080p.WEB-DL', release_id: 14, save_path: `${root}\\downloads`, size_bytes: 8.1 * 1024 ** 3, source_name: 'Lab' } })
		]);
		const v = panelView(row, ctx);
		expect([v.verb.word, v.line]).toEqual(['Sent', '']);
		expect(v.steps.map((s) => s.state)).toEqual(['done', 'waiting', 'waiting']);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['Quality', '1080p'], ['Size', '8.1 GB'], ['Source', 'Lab'], ['Downloader', 'Stand-in'], ['Release', 'Slow.Horses.S03E04.1080p.WEB-DL']]);
		expect(v.find).toBe(true);
		expect(v.actions.map((a) => a.label)).toEqual(['Title page', 'Downloads']);
	});
	it('an import by hand: no meta for a movie, By, Quality and File', () => {
		const v = panelView(one(ev('import_done', { TitleID: 2, title_name: 'Heat', Actor: { kind: 'user', id: 2 }, actor_name: 'home', Data: { from: `${root}\\movies\\_loose\\Heat.1995.1080p.WEB.mkv`, paths: [{ from: `${root}\\movies\\_loose\\Heat.1995.1080p.WEB.mkv`, to: `${root}\\movies\\Heat (1995)\\Heat (1995) 1080p WEB.mkv` }] } })), ctx);
		expect([v.verb.word, v.meta, v.line]).toEqual(['Imported', '', '']);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['By', 'home'], ['Quality', '1080p'], ['File', 'movies\\Heat (1995)\\Heat (1995) 1080p WEB.mkv']]);
	});
	it('a failed import: the reason once, the release and where from', () => {
		const v = panelView(one(ev('import_failed', { TitleID: 2, title_name: 'Heat', Data: { paths: [{ from: `${root}\\movies\\_loose\\Heat.1995.1080p.WEB.mkv`, to: '' }], release: 'Heat.1995.1080p.WEB' } })), ctx);
		expect([v.verb.word, v.line]).toEqual(['Failed', 'Nothing could be placed']);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['Release', 'Heat.1995.1080p.WEB'], ['From', '_loose\\Heat.1995.1080p.WEB.mkv']]);
	});
	it('a decision: where it stopped, the reason without the import plan, an Import plan button', () => {
		const v = panelView(one(ev('needs_decision', { TitleID: 2, title_name: 'Arrival', SlotID: 9, Actor: { kind: 'system' }, Data: { reason: 'nothing could be placed; look at the import plan' } })), ctx);
		expect([v.verb.word, v.line]).toEqual(['Needs you', 'Nothing could be placed']);
		expect(v.steps.map((s) => [s.label, s.state])).toEqual([['Sent', 'done'], ['Downloaded', 'done'], ['Needs you', 'needs']]);
		expect(facts(v).map((f) => f[0])).toEqual(['When']);
		expect(v.actions.map((a) => a.label)).toEqual(['Import plan', 'Title page']);
	});
	it('a deletion: whether the files stayed, who did it', () => {
		const v = panelView(one(ev('title_removed', { TitleID: 2, title_name: 'Heat', Actor: { kind: 'user', id: 2 }, actor_name: 'home', Data: { delete_files: false } })), ctx);
		expect([v.verb.word, v.line]).toEqual(['Deleted', 'Files kept']);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['By', 'home']]);
	});
	it('a remove from the Downloader: files deleted, or kept and why', () => {
		expect(panelView(one(ev('download_removed', { DownloadID: 3, Data: { delete_files: true } })), ctx).line).toBe('Removed from downloader · files deleted');
		expect(panelView(one(ev('download_removed', { DownloadID: 3, Data: { delete_files: false, left: true } })), ctx).line).toBe('Left in the download app');
		expect(panelView(one(ev('download_removed', { DownloadID: 3, Data: { moved_out: true } })), ctx).line).toBe("Moved out of HolyArrs's category in the downloader");
		expect(panelView(one(ev('download_removed', { DownloadID: 3, Data: { outside: true } })), ctx).line).toBe('Removed outside HolyArrs');
		expect(panelView(one(ev('download_removed', { DownloadID: 3, Data: { delete_files: false, kept: 'qBittorrent did not say where they are' } })), ctx).line).toBe('Removed from downloader · files kept: qBittorrent did not say where they are');
	});
	it('a rename: the new name and the old one', () => {
		const v = panelView(one(ev('renamed', { TitleID: 2, title_name: 'Blade Runner', Actor: { kind: 'job', id: 1 }, Data: { from: 'Blade Runner (1982)/a 720p.mkv', to: 'Blade Runner (1982)/a.mkv' } })), ctx);
		expect([v.verb.word, v.line]).toEqual(['Renamed', '']);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['File', 'Blade Runner (1982)/a.mkv'], ['From', 'Blade Runner (1982)/a 720p.mkv']]);
	});
	it('a changed match: both names in full, also when they are the same as the title', () => {
		const v = panelView(one(ev('match_changed', { TitleID: 2, title_name: 'Blade Runner', Actor: { kind: 'user', id: 2 }, actor_name: 'home', Data: { from: 'Blade Runner (1982)', to: 'Blade Runner (2049)' } })), ctx);
		expect([v.verb.word, v.line]).toEqual(['Changed', 'Now matched to Blade Runner (2049), it was Blade Runner (1982)']);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['By', 'home']]);
	});
	it('an ask for a title not in the Library: no art, Artist, what was asked, By', () => {
		const v = panelView(one(ev('ask_made', { Summary: 'Maya asked for Tame Impala, every album', Actor: { kind: 'user', id: 3 }, actor_name: 'Maya', Data: { albums: 'every album', artist: 'mbid:x', ask_id: 11, asked_by: 'Maya' } })), ctx);
		expect([v.verb.word, v.title, v.meta, v.line, v.art]).toEqual(['Asked', 'Tame Impala', 'Artist', 'Every album', null]);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['By', 'Maya']]);
		expect(v.actions.map((a) => a.label)).toEqual(['Requests']);
	});
	it('an ask by a deleted person: By keeps the deleted mark', () => {
		const v = panelView(one(ev('ask_made', { Summary: 'maria asked for Tame Impala', Actor: { kind: 'user', id: 7 }, actor_name: 'maria⁣2', Data: { albums: 'every album', artist: 'mbid:x', ask_id: 12, asked_by: 'maria' } })), ctx);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['By', '⁣maria⁤']]);
	});
	it('an approval: By for a person, Automatic and no By for an automatic one', () => {
		const by = panelView(one(ev('ask_approved', { TitleID: 1, title_name: 'Ted Lasso', Actor: { kind: 'user', id: 2 }, actor_name: 'home', Data: { approved_by: 'home', auto: false, note: '' } })), ctx);
		expect([by.line, facts(by)]).toEqual(['', [['When', 'Today, 10:00 PM'], ['By', 'home']]]);
		const auto = panelView(one(ev('ask_approved', { TitleID: 1, title_name: 'Ted Lasso', Actor: { kind: 'system' }, Data: { auto: true } })), ctx);
		expect([auto.line, facts(auto).map((f) => f[0])]).toEqual(['Automatic', ['When']]);
	});
	it('a report: the kind and the words, By, Problems', () => {
		const v = panelView(one(ev('report_made', { TitleID: 3, title_name: 'Arctic Monkeys', Actor: { kind: 'user', id: 5 }, actor_name: 'agent-check', Data: { kind: 'sound', made_by: 'agent-check', note: 'This track skips for a second near the end.' } })), ctx);
		expect([v.verb.word, v.meta, v.line, v.long]).toEqual(['Reported', 'Artist', 'Sound · “This track skips for a second near the end.”', true]);
		expect(v.art?.square).toBe(true);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['By', 'agent-check']]);
		expect(v.actions.map((a) => a.label)).toEqual(['Title page', 'Problems']);
	});
	it('a saved subtitle: language and score, the site as Source, the file (#823)', () => {
		const v = panelView(one(ev('subtitle_saved', { TitleID: 2, title_name: 'The Matrix', Actor: { kind: 'job', id: 1 }, Data: { file_id: 4, language: 'en', path: 'The Matrix (1999)/The Matrix (1999).en.srt', score: 87, site: 'OpenSubtitles.com' } })), ctx);
		expect(v.line).toBe('en · Score 87');
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['Source', 'OpenSubtitles.com'], ['File', 'The Matrix (1999)/The Matrix (1999).en.srt']]);
	});
	it('a cleaned subtitle: what was removed, which steps ran and which were skipped (#823)', () => {
		const v = panelView(one(ev('subtitle_cleaned', { TitleID: 2, title_name: 'The Matrix', Actor: { kind: 'job', id: 1 }, Data: { language: 'en', path: 'The Matrix (1999)/The Matrix (1999).en.srt', ads: 2, changed: 14, removed: ['Subtitles by x', 'www.site.com'], steps: ['ads', 'tags', 'caps'], skipped: ['capitals: the file is not in capitals'] } })), ctx);
		expect(v.line).toBe('en · 2 ad lines removed, 14 lines tidied · Steps: Remove ad and credit lines, Remove formatting tags, Fix files written in all capitals · Skipped: capitals: the file is not in capitals');
		expect([v.long, v.full]).toEqual([true, true]);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['File', 'The Matrix (1999)/The Matrix (1999).en.srt']]);
		const bare = panelView(one(ev('subtitle_cleaned', { TitleID: 2, title_name: 'The Matrix', Data: { language: 'en' } })), ctx);
		expect(bare.line).toBe('en');
	});
	it('a synced subtitle: the shift, or each break with what it left out, and the frame rate', () => {
		const one1 = panelView(one(ev('subtitle_synced', { TitleID: 2, title_name: 'The Matrix', Data: { language: 'en', path: 'The Matrix (1999)/The Matrix (1999).en.srt', offset_ms: 1500, from_fps: 0, to_fps: 0 } })), ctx);
		expect(one1.line).toBe('en · 1.5 seconds later');
		const v = panelView(one(ev('subtitle_synced', { TitleID: 2, title_name: 'The Matrix', Data: { language: 'en', path: 'The Matrix (1999)/The Matrix (1999).en.srt', offset_ms: 500, from_fps: 25, to_fps: 23.976, breaks: [
			{ from_ms: 0, offset_ms: 500, dropped: 0, trimmed: 0 },
			{ from_ms: 754000, offset_ms: 4500, dropped: 0, trimmed: 0 },
			{ from_ms: 3970000, offset_ms: -1000, dropped: 2, trimmed: 1 },
		] } })), ctx);
		expect(v.line).toBe('en · 0.5 seconds later from 0:00 · 4.5 seconds later from 12:34 · 1 second earlier from 1:06:10 (2 lines left out, 1 line shortened) · 25 to 23.976 fps');
		expect([v.long, v.full]).toEqual([true, true]);
		expect(facts(v)).toContainEqual(['File', 'The Matrix (1999)/The Matrix (1999).en.srt']);
	});
	it('an undone Sync fix says so, then the fix it took back', () => {
		const v = panelView(one(ev('subtitle_sync_undone', { TitleID: 2, title_name: 'The Matrix', Data: { language: 'en', path: 'The Matrix (1999)/The Matrix (1999).en.srt', offset_ms: 1500, from_fps: 0, to_fps: 0 } })), ctx);
		expect(v.line).toBe('en · Sync fix undone · 1.5 seconds later');
		expect(facts(v)).toContainEqual(['File', 'The Matrix (1999)/The Matrix (1999).en.srt']);
		const b = panelView(one(ev('subtitle_sync_undone', { TitleID: 2, title_name: 'The Matrix', Data: { language: 'en', offset_ms: 500, breaks: [{ from_ms: 0, offset_ms: 500 }, { from_ms: 754000, offset_ms: 4500 }] } })), ctx);
		expect(b.line).toBe('en · Sync fix undone · 0.5 seconds later from 0:00 · 4.5 seconds later from 12:34');
	});
	it('a missing file: File missing, the file', () => {
		const v = panelView(one(ev('file_missing', { TitleID: 1, title_name: "Grey's Anatomy", episode: 'S23E04 Love on the Brain', Actor: { kind: 'job', id: 1 }, Data: { path: "Grey's Anatomy/Season 23/x.mkv" } })), ctx);
		expect([v.verb.word, v.line]).toEqual(['Failed', 'x · Missing']);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['File', "Grey's Anatomy/Season 23/x.mkv"]]);
	});
	it('a fixed report says Fixed first, By is who fixed it; a reopened one says Opened again', () => {
		const v = panelView(one(ev('report_fixed', { TitleID: 2, title_name: 'The Matrix', Actor: { kind: 'user', id: 2 }, actor_name: 'home', Data: { kind: 'subtitles', reply: 'Swapped in a subtitle file that stays in sync.', made_by: 'agent-check', fixed_by: 'home' } })), ctx);
		expect([v.verb.word, v.line]).toEqual(['Reported', 'Fixed · Subtitles · “Swapped in a subtitle file that stays in sync.”']);
		expect(facts(v)).toEqual([['When', 'Today, 10:00 PM'], ['By', 'home']]);
		const r = panelView(one(ev('report_reopened', { TitleID: 2, title_name: 'The Matrix', Actor: { kind: 'user', id: 5 }, actor_name: 'agent-check', Data: { kind: 'subtitles', reopened_by: 'agent-check' } })), ctx);
		expect(r.line).toBe('Opened again · Subtitles');
	});
	it('names Indexers and explains how to turn on feed monitoring in stored warnings', () => {
		const message = 'No turned-on Source watches its newest list, so new releases are found only by searches';
		for (const Summary of [message, `Sources: ${message}`]) {
			const v = panelView(one(ev('health_broken', { Summary, Data: { state: 'warning', subject: 'Sources' } })), ctx);
			expect(v.title).toBe('Indexers');
			expect(v.line).toMatch(/^No enabled Indexer.*Turn on RSS monitoring/);
		}
	});

	it('names Indexers for the automatic search warning, old and new wording, and by its check key', () => {
		const old = 'No turned-on Source is used for automatic search, so missing items are never searched for on their own';
		const now = 'No enabled Indexer is used for automatic searches, so missing titles are never searched for on their own. Turn on Automatic searches for at least one enabled Indexer.';
		for (const [Summary, subject] of [[old, 'Sources'], [`Sources: ${old}`, 'Sources'], [now, 'Indexers']]) {
			const v = panelView(one(ev('health_broken', { Summary, Data: { state: 'warning', subject, check: 'sources:auto' } })), ctx);
			expect(v.title).toBe('Indexers');
			expect(v.line).toMatch(/^No enabled Indexer.*Turn on Automatic searches/);
		}
	});

	it('a health problem: its subject as title, the rest as the line, no Why', () => {
		const v = panelView(one(ev('health_broken', { Summary: 'Downloader NZBGet (homelab test) does not answer: context deadline exceeded', Actor: { kind: 'system' }, Data: { kind: 'downloader', subject: 'NZBGet (homelab test)', state: 'error', message: 'Downloader NZBGet (homelab test) does not answer: context deadline exceeded' } })), ctx);
		expect([v.verb.word, v.title, v.line]).toEqual(['Failed', 'Downloader NZBGet (homelab test)', 'Does not answer: context deadline exceeded']);
		expect(facts(v).map((f) => f[0])).toEqual(['When']);
		const t = panelView(one(ev('health_broken', { Summary: 'Trailer lookups failing: update the reader', Actor: { kind: 'system' }, Data: { kind: 'trailers', subject: 'Trailer reader', state: 'error', message: 'Trailer lookups failing: update the reader' } })), ctx);
		expect([t.title, t.line, facts(t).map((f) => f[0])]).toEqual(['Trailer reader', 'Trailer lookups failing: update the reader', ['When']]);
		const yt = panelView(one(ev('health_broken', { Summary: 'YouTube asks to confirm', Actor: { kind: 'system' }, Data: { subject: 'Trailer reader, last good lookup 5 Nov 08:21 UTC', message: 'YouTube asks to confirm' } })), ctx);
		expect([yt.title, yt.line]).toEqual(['Trailer reader', 'YouTube asks to confirm']);
		// #1554: a newer release says which one is out; the version in brackets is the title already.
		const up = panelView(one(ev('health_broken', { Summary: 'HolyArrs 1.3.27 is out (this is 1.3.23)', Actor: { kind: 'system' }, Data: { check: 'update', kind: 'update', subject: 'HolyArrs 1.3.23', state: 'warning', message: 'HolyArrs 1.3.27 is out (this is 1.3.23)' } })), ctx);
		expect([up.title, up.line, up.verb.word]).toEqual(['HolyArrs 1.3.23', 'HolyArrs 1.3.27 is out', 'Warning']);
		// Another check keeps its bracket, which says what happened.
		const dl = panelView(one(ev('health_broken', { Summary: 'x', Actor: { kind: 'system' }, Data: { check: 'downloader:1', subject: 'NZBGet', state: 'warning', message: 'Downloader NZBGet does not answer (connection refused)' } })), ctx);
		expect(dl.line).toBe('Connection refused');
		const bare = panelView(one(ev('health_broken', { Summary: 'Something broke', Actor: { kind: 'system' }, Data: { message: 'Something broke' } })), ctx);
		expect([bare.title, bare.line, facts(bare).map((f) => f[0])]).toEqual(['Something broke', '', ['When']]);
	});
	it('set-aside files: a set-aside file says so, a clean-up names its subject', () => {
		const held = panelView(one(ev('file_held', { TitleID: 2, title_name: 'Heat', Actor: { kind: 'user', id: 2 }, actor_name: 'home', Summary: 'Moved Heat.mkv to the holding folder' })), ctx);
		expect([held.verb.word, held.line]).toEqual(['Deleted', 'File set aside']);
		const clean = panelView(one(ev('holding_cleaned', { Actor: { kind: 'job', id: 1 }, Summary: 'Emptied 2026-10-01 from the holding folder of Movies', Data: { day: '2026-10-01' } })), ctx);
		expect([clean.verb.word, clean.title, clean.line]).toEqual(['Deleted', 'Set-aside files', '']);
	});
	it('leaves the default Version out of the meta', () => {
		const v = panelView(one(ev('report_made', { TitleID: 2, title_name: 'Interstellar', version: 'Main', Actor: { kind: 'user', id: 5 }, actor_name: 'agent-check', Data: { kind: 'sound' } })), ctx);
		expect(v.meta).toBe('');
		const k = panelView(one(ev('report_made', { TitleID: 2, title_name: 'Interstellar', version: '4K', Actor: { kind: 'user', id: 5 }, actor_name: 'agent-check', Data: { kind: 'sound' } })), ctx);
		expect(k.meta).toBe('4K');
	});
	it('names the list a title was added from', () => {
		const named = panelView(one(ev('title_added', { TitleID: 2, title_name: 'Heat', Actor: { kind: 'system' }, Data: { why_added: 'list', list_name: 'Weekend picks' } })), ctx);
		expect(named.line).toBe('From the list Weekend picks');
		const plain = panelView(one(ev('title_added', { TitleID: 2, title_name: 'Heat', Actor: { kind: 'system' }, Data: { why_added: 'list' } })), ctx);
		expect(plain.line).toBe('From a list');
	});
	it('never names HolyArrs as a title or a person', () => {
		const v = panelView(one(ev('title_added', { TitleID: 2, title_name: 'Heat', Actor: { kind: 'system' }, Data: { why_added: 'by_hand' } })), ctx);
		expect(v.facts.some((f) => f.label === 'By')).toBe(false);
		const s = panelView(one(ev('health_broken', { Summary: 'YouTube asks to confirm', Actor: { kind: 'system' }, Data: { message: 'YouTube asks to confirm' } })), ctx);
		expect(s.title).not.toBe('HolyArrs');
	});
});

describe('a removal waiting on a Downloader that is down', () => {
	it('the panel says the event’s own sentence and is not titled Removed', () => {
		const v = panelView(one(ev('download_not_removed', { TitleID: 2, title_name: 'Heat', DownloadID: 4, Actor: { kind: 'user', id: 3 }, actor_name: 'Maya', Summary: 'qBit is not answering right now; HolyArrs tries again on the next sync' })), ctx);
		expect(v.line).toBe('qBit is not answering right now; HolyArrs tries again on the next sync');
		expect(v.verb.word).not.toMatch(/Removed|Deleted/);
	});
});

describe('a failed search', () => {
	it('shows why in the details, Source by Source', () => {
		const summary = "no Source takes this title's tags: Mazepa: its tags (mazepa) are not on this title; Toloka: its tags (toloka) are not on this title";
		const sources = [{ id: 2, name: 'Mazepa', why: 'its tags (mazepa) are not on this title' }, { id: 5, name: 'Toloka', why: 'its tags (toloka) are not on this title' }];
		const v = panelView(one(ev('search_failed', { TitleID: 2, title_name: 'The Grinch', Summary: summary, Data: { sources } })), ctx);
		expect(v.line).toBe('Search failed');
		const why = v.facts.find((f) => f.label === 'Why')?.value ?? '';
		expect(why).toContain('Mazepa');
		expect(why).toContain('Toloka');
	});
});

describe('a pick that passed over the folder tags', () => {
	it('says so in the details', () => {
		const note = "No Source this search can use has this folder's tags, so Sources without tags were asked too.";
		const pick = ev('release_chosen', { TitleID: 2, title_name: 'Dune', Summary: 'Chose Dune.2021.1080p.WEB out of 3 Releases', Data: { sources_note: note } });
		expect(panelView(one(pick), ctx).line).toContain(note);
		const sent = ev('download_sent', { TitleID: 2, title_name: 'Dune', Data: { release: 'Dune.2021.1080p.WEB' } });
		expect(panelView({ key: 'd1', head: sent, events: [sent, pick], steps: [{ key: 'sent', label: 'Sent', state: 'done' }] }, ctx).line).toContain(note);
		expect(panelView(one(ev('release_chosen', { TitleID: 2, title_name: 'Dune', Summary: 'Chose Dune.2021.1080p.WEB out of 3 Releases' })), ctx).line).not.toContain('Source');
	});
});

describe('media server failures', () => {
	const view = (Data: Record<string, unknown>) => panelView(one(ev('media_server_failed', { Data })), ctx);

	it('shows only the submitted Silo folder and suggests checking paths', () => {
		const v = view({ media_server_kind: 'silo', http_status: 400, folder: '/mnt/tv/B', paths: ['/mnt/tv/A', '/mnt/tv/B/Deleted'], error_code: 'malformed_request', error: 'the server answered 400' });
		expect(v.title).toBe('Silo rejected the folder scan (HTTP 400)');
		expect(v.line).toContain('path pair');
		expect(facts(v).slice(1)).toEqual([['Folder', '/mnt/tv/B'], ['Why', 'malformed_request']]);
	});

	it('keeps an old HTTP answer without guessing a server or a failed path', () => {
		const v = view({ error: 'the server answered 400', paths: ['/a', '/b'] });
		expect(v.title).toBe('The media server answered with HTTP 400');
		expect(v.line).toBe('');
		expect(facts(v)).toHaveLength(1);
	});

	it('keeps connection failures and sign-in advice distinct', () => {
		expect(view({ error: 'Certificate not trusted. Use the name on its certificate, or http:// if it has none.' }).title).toMatch(/^Could not reach the media server · Certificate not trusted/);
		expect(view({ error: 'No answer in time. Check the address, and that no firewall is in the way.' }).title).toMatch(/^Could not reach the media server · No answer in time/);
		const v = view({ media_server_kind: 'silo', http_status: 403, error: 'Key or password refused. Check them, then test again.' });
		expect(v.title).toContain('HTTP 403 · Key or password refused');
		expect(v.line).toBe('');
	});

	it('keeps safe music server advice and drops raw Kodi messages', () => {
		const error = "the music server's user may not start a library scan; give it the admin role";
		expect(view({ error }).title).toContain('give it the admin role');
		expect(view({ error: 'Kodi refused the call: https://secret@host' }).title).toBe('Kodi refused the call');
	});

	it('keeps a plugin server\'s own words, but none with an address', () => {
		expect(view({ error: 'the library is locked' }).title).toBe('Could not update the media server · the library is locked');
		expect(view({ error: 'Get http://user:pw@host failed' }).title).toBe('Could not update the media server');
		expect(view({ error: 'It speaks https, not http. Start the address with https://.' }).title).toMatch(/^Could not reach the media server/);
	});

	it('does not call an absent scan endpoint a folder rejection', () => {
		expect(view({ media_server_kind: 'silo', http_status: 404 }).title).toBe('The media server answered with HTTP 404');
	});

	it('never repeats arbitrary response text, codes or URLs in the details', () => {
		const v = view({ media_server_kind: 'silo', error: '<html>secret</html>', folder: 'https://secret@host/tv', error_code: 'sa_secret' });
		expect(JSON.stringify(v)).not.toContain('secret');
	});
});

describe('another language (#2637)', () => {
	const start = { value: lang.value, words: lang.words };
	afterEach(() => {
		lang.value = start.value;
		lang.words = start.words;
	});

	it('names what a health row is about in the picked language, and leaves English and other names alone', () => {
		const view = (subject: string, message: string) => panelView(one(ev('health_broken', { Summary: message, Actor: { kind: 'system' }, Data: { state: 'warning', subject, message } })), ctx);
		const title = (subject: string, message: string) => view(subject, message).title;
		const all = () => [title('Nyaa', 'Source Nyaa: HolyArrs could not reach it.'), title('NZBGet', 'Downloader NZBGet does not answer'), title('Trailer reader', 'YouTube asks to confirm')];
		expect(all()).toEqual(['Source Nyaa', 'Downloader NZBGet', 'Trailer reader']);
		lang.value = 'es';
		lang.words = { 'server.health.does-not-answer': 'no responde' };
		expect(all()).toEqual(['Nyaa', 'NZBGet', 'Trailer reader']);
		expect(view('NZBGet', 'Downloader NZBGet does not answer').line).toBe('No responde');
	});
});
