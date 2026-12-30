import { describe, expect, it } from 'vitest';
import { awayFrom, canInstall, isView, stepList, stepOf, verdict, type InstallView } from './steps.ts';

const view = (over: Partial<InstallView> = {}): InstallView => ({ available: true, mode: 'ask', mode_locked: false, check_on: true, source: 'image', launch: {}, progress: { phase: 'idle' }, running: '1.4.16', ...over });
const run = { from: '1.4.16', to: '1.4.17', note: 'old', failed: 'before' };

describe('what an answer means for an update', () => {
	it.each([
		['a step that runs', { installing: true, progress: { phase: 'waiting' } }, 'on'],
		['a step only a running switch has', { progress: { phase: 'copying' } }, 'on'],
		['ready, but claimed already', { installing: true, ready: '1.4.17', progress: { phase: 'ready' } }, 'on'],
		['the new version answers', { running: '1.4.17' }, 'done'],
		['the new version answers, with a v', { running: 'v1.4.17' }, 'done'],
		['the same version, with a v', { running: 'v1.4.16', installing: true }, 'on'],
		['it stopped', { progress: { phase: 'failed', message: 'no room' } }, 'failed'],
		['the failure from before this press', { progress: { phase: 'failed', message: 'no room', at: 'before' } }, 'cut'],
		['the launcher went back', { launch: { rollback: '1.4.17 -> 1.4.16: it did not start properly', rollback_at: 'new', left: '1.4.17' } }, 'rolled-back'],
		['it went back from this one before, not now', { launch: { rollback: '1.4.17 -> 1.4.16: the owner chose to go back', rollback_at: 'old', left: '1.4.17' } }, 'cut'],
		['an older going back does not count', { launch: { rollback: 'x', rollback_at: 'new', left: '1.4.12' } }, 'cut'],
		['nobody can go back from it', { ready: '1.4.17', one_way: true, progress: { phase: 'ready' } }, 'one-way'],
		['restarted before it was done', {}, 'cut']
	] as [string, Partial<InstallView>, string][])('%s', (_name, over, is) => {
		expect(verdict(run, view(over)).is).toBe(is);
	});
});

describe('where Update is offered', () => {
	it.each([
		['Ask me', {}, true],
		['Off, picked in the app', { mode: 'off' }, true],
		['HOLYARRS_UPDATES=off', { mode: 'off', mode_locked: true }, false],
		['HOLYARRS_UPDATES=ask', { mode_locked: true }, true],
		['a build without the updater', { available: false }, false],
		['the check is off or offline', { check_on: false }, false],
		['this install went back from it', { launch: { left: '1.4.17' }, skipped: 'chosen' }, true]
	] as [string, Partial<InstallView>, boolean][])('%s', (_name, over, ok) => {
		expect(canInstall(view(over))).toBe(ok);
	});
});

it('knows its own answer from a page of a proxy', () => {
	expect(isView(view())).toBe(true);
	for (const x of [null, undefined, '', { error: '<html>' }, { running: '1.4.16' }]) expect(isView(x)).toBe(false);
});

describe('while the server is away', () => {
	it.each([
		[200, 'ok\n', ''],
		[503, 'database not answering\n', ''],
		[200, '<html>sign in</html>', 'gone'],
		[403, '<html>Checking your browser</html>', 'gone'],
		[404, '', 'gone'],
		[503, '<html>No server is available</html>', 'gone'],
		[200, '{"state":"starting"}\n', 'starting'],
		[200, '{"state":"updating"}\n', 'updating'],
		[503, '{"state":"failed"}\n', 'failed'],
		[0, '', 'gone'],
		[502, '<html>Bad Gateway</html>', 'gone']
	])('%i %s', (status, body, away) => {
		expect(awayFrom(status, body)).toBe(away);
	});
});

describe('the steps on the screen', () => {
	it('shows waiting and copying only once they came up, in order', () => {
		expect(stepList('downloading', ['downloading'], false).map((s) => `${s.id}:${s.is}`)).toEqual(['downloading:now', 'checking:todo', 'restarting:todo']);
		expect(stepList('copying', ['waiting', 'copying'], false).map((s) => `${s.id}:${s.is}`)).toEqual(['downloading:done', 'checking:done', 'waiting:done', 'copying:now', 'restarting:todo']);
		expect(stepList('data', ['restarting', 'data'], false).at(-1)).toEqual({ id: 'data', is: 'now' });
	});
	it('has no download on the way back', () => {
		expect(stepList('restarting', ['copying', 'restarting'], true).map((s) => s.id)).toEqual(['copying', 'restarting']);
	});
	it('reads the step from the phase, or from being away', () => {
		expect(stepOf('starting', '')).toBe('restarting');
		expect(stepOf('ready', '')).toBe('');
		expect(stepOf('', 'updating')).toBe('data');
		expect(stepOf('copying', 'gone')).toBe('restarting');
	});
});
