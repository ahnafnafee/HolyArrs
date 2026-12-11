import { describe, expect, it } from 'vitest';
import { alertFixes, alertItems, bellBadge, bellUrgent, type PinnedAlert } from './attention-alerts.ts';
import { dotReasons } from './dot-reasons.ts';
import type { Attention, StatusAnswer } from './settings-status.ts';

const pages = [{ href: '/settings/this-app', label: 'This app' }, { href: '/settings/backups', label: 'Backups' }];

const answer = (items: Attention[]): StatusAnswer => ({ items, unset: {}, known: new Set(), metadataUp: true });

const update: PinnedAlert = { key: 'update', title: 'Update available', tone: 'info', href: '/health?tab=updates', label: 'Update' };
const clear: PinnedAlert = { key: 'clear_waiting', title: '1 ready to clear', tone: 'warn', href: '/downloads', label: 'Downloads' };
const decision: PinnedAlert = { key: 'decision|1', title: 'Pick a release', tone: 'warn', href: '/downloads', label: 'Downloads' };
const updateNote: Attention = { text: 'A newer HolyArrs is out', href: '/settings/this-app', group: 'general', severity: 'info' };
const backupNote: Attention = { text: 'Backups: No backup in the last 7 days', href: '/settings/backups', group: 'maintenance', severity: 'warning' };

// The bell badge and the panel take their rows from the same two functions, so the count can only agree.
const rows = (a: StatusAnswer | null, maySee: boolean, before: PinnedAlert[] = [], after: PinnedAlert[] = []) => alertFixes(alertItems(a, maySee), pages, before, after);

describe('alertItems', () => {
	it('leaves out an info note, which needs no attention (#1536)', () => {
		const ownKeys: Attention = { text: 'Details come from your own keys; some rows are off on this install', href: '/settings/tmdb', group: 'library', severity: 'info' };
		expect(alertItems(answer([updateNote, ownKeys, backupNote]), true)).toEqual([updateNote, backupNote]);
	});
	it('lists nothing without the Settings right', () => {
		expect(alertItems(answer([backupNote]), false)).toEqual([]);
		expect(alertItems(null, true)).toEqual([]);
	});
});

describe('the bell badge', () => {
	it('counts an available update once when the pinned row is there', () => {
		const fixes = rows(answer([updateNote]), true, [update]);
		expect(fixes).toEqual([update]);
		expect(bellBadge(fixes, 0)).toBe(1);
	});
	it('counts the Clear now row and the decisions the panel shows', () => {
		const fixes = rows(answer([]), true, [update], [decision, clear]);
		expect(bellBadge(fixes, 0)).toBe(3);
	});
	it('adds unread recent alerts to the pinned rows', () => {
		expect(bellBadge(rows(answer([backupNote]), true, [update]), 2)).toBe(4);
	});
	it('adds up to the rows the panel lists, for every mix of rows', () => {
		const mixes: [Attention[], PinnedAlert[], PinnedAlert[]][] = [
			[[updateNote], [update], []],
			[[updateNote], [], []],
			[[updateNote, backupNote], [update], [decision, clear]],
			[[backupNote], [], [clear]],
			[[], [update], [decision]]
		];
		for (const [items, before, after] of mixes) {
			const a = answer(items);
			expect(rows(a, true, before, after)).toEqual(alertFixes(alertItems(a, true), pages, before, after));
		}
	});
	it('shows only the pinned rows someone without the Settings right sees', () => {
		expect(bellBadge(rows(answer([backupNote]), false, [update]), 0)).toBe(1);
	});
});

describe('bell and dot agree on notes (#1536)', () => {
	const ownKeys: Attention = { text: 'Details come from your own keys; some rows are off on this install', href: '/settings/tmdb', group: 'library', severity: 'info' };
	const broken: Attention = { text: 'Library folders: /media cannot be reached', href: '/settings/library-folders', group: 'library', severity: 'error' };
	for (const items of [[], [ownKeys], [ownKeys, updateNote], [backupNote], [ownKeys, backupNote, broken]]) {
		it(`same Settings rows on the bell and the dot: ${items.map((i) => i.severity).join(',') || 'none'}`, () => {
			// The new-version note is the one bell-only row (see alertItems).
			const bell = alertItems(answer(items), true).filter((i) => i !== updateNote).map((i) => `${i.href}|${i.text}`).sort();
			const dot = dotReasons({ settings: items, decisions: 0, waiting: 0, unseen: 0, manager: true }).map((r) => r.key).sort();
			expect(bell).toEqual(dot);
		});
	}
});

describe('new version without the update feed (Settings but not Manage library)', () => {
	it('keeps the new-version note when no update row is pinned', () => expect(alertFixes(alertItems(answer([updateNote]), true), pages).map((f) => f.title)).toEqual(['A newer HolyArrs is out']));
	it('shows it once when the update row is pinned', () => expect(alertFixes(alertItems(answer([updateNote]), true), pages, [update]).map((f) => f.key)).toEqual(['update']));
	it('keeps the new-version note grey', () => expect(bellUrgent(alertFixes(alertItems(answer([updateNote]), true), pages), false)).toBe(false));
});

describe('bellUrgent', () => {
	it('stays grey for an info row alone, like a new version', () => expect(bellUrgent([update], false)).toBe(false));
	it('turns red for a warning row or a new failure', () => {
		expect(bellUrgent([update, clear], false)).toBe(true);
		expect(bellUrgent([], true)).toBe(true);
	});
	it('stays grey with nothing', () => expect(bellUrgent([], false)).toBe(false));
	it('turns red for a Settings warning', () => expect(bellUrgent(alertFixes(alertItems(answer([backupNote]), true), pages), false)).toBe(true));
});
