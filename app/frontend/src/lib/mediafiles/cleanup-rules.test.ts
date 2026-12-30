import { describe, expect, it } from 'vitest';
import { daysUntil, draftOf, draftReady, emptyDraft, mayTurnOn, ruleBody, type CleanupRule } from './cleanup-rules.ts';

const saved: CleanupRule = {
	id: 3,
	name: 'Old movies',
	kind: 'movie',
	library_folder_id: 2,
	conditions: { last_watched_days: 60, asked_by: [7] },
	grace_days: 7,
	never_add: true,
	plex_label: false,
	state: 'on',
	previewed_at: '2026-12-01T10:00:00Z'
};

describe('ruleBody', () => {
	it.each([
		{ name: 'finished by everyone is the default', edit: {}, want: { finished_by: { people: [], days: 30 } } },
		{ name: 'empty numbers leave conditions off', edit: { finished: false, lastWatched: null, addedUnwatched: null }, want: {} },
		{ name: 'every condition at once', edit: { finished: false, lastWatched: 0, addedUnwatched: 90, askedBy: [4], collection: ' Ask for deletion ' }, want: { last_watched_days: 0, added_unwatched_days: 90, asked_by: [4], in_collection: 'Ask for deletion' } }
	])('$name', ({ edit, want }) => {
		expect(ruleBody({ ...emptyDraft(), name: ' x ', ...edit }).conditions).toEqual(want);
	});

	it('round-trips a saved rule', () => {
		const body = ruleBody(draftOf(saved));
		expect(body).toEqual({ name: 'Old movies', kind: 'movie', library_folder_id: 2, conditions: saved.conditions, grace_days: 7, never_add: true, plex_label: false, state: 'on' });
	});

	it('keeps an episode rule one when it is paused', () => {
		const ep: CleanupRule = { ...saved, kind: 'show', applies_to: 'episodes', never_add: false, conditions: { keep_newest: 5 } };
		const body = ruleBody({ ...draftOf(ep), state: 'off' });
		expect(body).toMatchObject({ applies_to: 'episodes', conditions: { keep_newest: 5 }, state: 'off' });
	});
});

describe('draftReady', () => {
	it.each([
		{ name: 'no name', edit: { name: '  ' }, want: false },
		{ name: 'no condition', edit: { name: 'a', finished: false }, want: false },
		{ name: 'the finished days box emptied', edit: { name: 'a', finishedDays: null as unknown as number }, want: false },
		{ name: 'an emptied box of a condition that is off', edit: { name: 'a', finished: false, finishedDays: null as unknown as number, lastWatched: 30 }, want: true },
		{ name: '0 days typed on purpose', edit: { name: 'a', finishedDays: 0 }, want: true },
		{ name: 'ready', edit: { name: 'a' }, want: true }
	])('$name', ({ edit, want }) => {
		expect(draftReady({ ...emptyDraft(), ...edit })).toBe(want);
	});
});

describe('mayTurnOn', () => {
	const now = Date.parse('2026-12-01T12:00:00Z');
	it.each([
		{ name: 'never previewed', at: null, want: false },
		{ name: 'previewed two hours ago', at: '2026-12-01T10:00:00Z', want: true },
		{ name: 'previewed two days ago', at: '2026-11-29T10:00:00Z', want: false }
	])('$name', ({ at, want }) => {
		expect(mayTurnOn({ ...saved, previewed_at: at }, now)).toBe(want);
	});
});

describe('daysUntil', () => {
	const now = Date.parse('2026-12-01T00:00:00Z');
	it.each([
		{ at: '2026-12-04T00:00:00Z', want: 3 },
		{ at: '2026-12-01T01:00:00Z', want: 1 },
		{ at: '2026-11-20T00:00:00Z', want: 0 },
		{ at: 'nonsense', want: 0 }
	])('$at', ({ at, want }) => {
		expect(daysUntil(at, now)).toBe(want);
	});
});
