import { afterEach, describe, expect, it } from 'vitest';
import { createHomeAttention } from './home-attention.svelte.ts';
import { session } from '#lib/core/session.svelte.ts';
import { partsNow, type PartsAnswer } from '#lib/mediafiles/index.ts';

// Home with one Library folder and one working Downloader, no Source, set up and read.
function home(sources: { name: string; state: string }[] = [], asked: object = {}) {
	return createHomeAttention({
		checks: { checks: [] },
		health: { sources, downloaders: [{ name: 'SABnzbd', state: 'working' }] },
		settled: true,
		uncheckedParts: false,
		folders: [{ id: 1 }],
		owner: true,
		rows: [],
		admin: true,
		downloads: [],
		manager: true,
		uncheckedDl: false,
		uncheckedHealth: false,
		home: null,
		asks: [],
		toApprove: [],
		askCounts: null,
		waitingTotal: 0,
		...asked
	} as never);
}

function sourcesSwitch(on: boolean): PartsAnswer {
	return { parts: [{ part: 'sources', name: 'Sources', on, state: on ? 'running' : 'off' }], screens: {}, safe_mode: false };
}

afterEach(() => {
	session.s.handsOff = false;
	partsNow.answer = null;
});

describe('Home and the Sources part', () => {
	it('asks for a Source while Sources is on', () => {
		partsNow.answer = sourcesSwitch(true);
		const v = home();
		expect(v.steps.map((s) => s.href)).toContain('/settings/sources');
		expect(v.fixes.map((f) => f.key)).toContain('no-sources');
	});

	it('asks for no Source when Sources is off: no setup step, no warning, even for one that is failing', () => {
		partsNow.answer = sourcesSwitch(false);
		let v = home();
		expect(v.steps.map((s) => s.href)).not.toContain('/settings/sources');
		expect(v.nextStep.href).not.toBe('/settings/sources');
		expect(v.fixes.filter((f) => f.href === '/settings/sources')).toEqual([]);
		v = home([{ name: 'Lab', state: 'unreachable' }]);
		expect(v.fixes.filter((f) => f.href === '/settings/sources')).toEqual([]);
	});
});

describe('Home and hands-off mode', () => {
	it('asks for a Library folder normally', () => {
		expect(home().steps.map((s) => s.href)).toContain('/settings/library-folders');
	});
	it('asks for no Library folder in hands-off mode', () => {
		session.s.handsOff = true;
		const v = home();
		expect(v.steps.map((s) => s.href)).not.toContain('/settings/library-folders');
	});
});

describe('Home and the asks totals (#1619)', () => {
	const row = (id: number, state: string) => ({ id, state, mine: true });
	it('counts your asks from the server totals, not from the page of rows', () => {
		const v = home([], { asks: [row(1, 'approved')], askCounts: { pending: 4, processing: 366, done: 900, failed: 1, turned_down: 7 } });
		expect(v.mineOpen).toBe(370);
		expect(v.mineDeclined).toBe(7);
		expect(v.mineApproved).toBe(366);
	});
	it('counts every ask waiting for approval, past the rows read', () => {
		const v = home([], { toApprove: [row(1, 'asked')], waitingTotal: 640 });
		expect(v.waiting).toHaveLength(1);
		expect(v.waitingCount).toBe(640);
	});
	it('says nothing before the totals are read', () => {
		const v = home();
		expect([v.mineOpen, v.mineDeclined, v.waitingCount]).toEqual([0, 0, 0]);
	});
});

// #2234: the all-Indexers warnings name no Source, so the Sources tile still counts every working one.
describe('Home and the all-Indexers warnings', () => {
	it('does not count them as a failing Source', () => {
		const warn = (key: string) => ({ key, kind: 'source', subject: 'Indexers', state: 'warning', message: '', since: '' });
		const a = home([{ name: 'Nyaa', state: 'working' }, { name: 'YTS', state: 'working' }], { checks: { checks: [warn('sources:feed'), warn('sources:auto')] } });
		expect(a.srcs).toMatchObject({ total: 2, failing: 0 });
	});
});
