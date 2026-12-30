import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { render } from 'svelte/server';
import CalListRows from './CalListRows.svelte';
import { DEFAULT_LOOK } from './calendar-captions.ts';
import type { CalendarEntry } from '#lib/core/types.ts';

const src = readFileSync(new URL('./CalListRows.svelte', import.meta.url), 'utf8');
const days = Array.from({ length: 40 }, (_, i) => {
	const day = `2026-07-${String((i % 28) + 1).padStart(2, '0')}`;
	return { day: i < 28 ? day : `2026-08-${String(i - 27).padStart(2, '0')}`, items: [{ title_id: i + 1, name: `Show ${i}`, kind: 'episode', date: `${day}T20:00:00Z`, air_day: day, season: 1, episode: i + 1 } as CalendarEntry] };
});

// #2495: the Calendar List view draws only the days near the screen; the rest hold a placeholder of exactly their height.
describe('#2495 Calendar List draws days near the screen only', () => {
	it('watches each day with the same margin as the Cards view', () => {
		expect(src).toMatch(/<section class="day" use:near[^>]*data-day=\{d\.day\}/);
		expect(src).toContain("rootMargin: '1200px 0px'");
		expect(readFileSync(new URL('./ComingSoon.svelte', import.meta.url), 'utf8')).toContain("rootMargin: '1200px 0px'");
	});

	it('draws every day when there is no IntersectionObserver (server, old browsers)', () => {
		const html = render(CalListRows, { props: { days, layout: 1, today: '2026-07-01', look: { ...DEFAULT_LOOK, region: 'global' }, follows: 'library', onfollow: () => {} } }).body;
		expect(html.match(/data-testid="cal-item"/g)?.length).toBe(40);
		expect(html).not.toContain('class="ph"');
	});

	it('gives an Agenda placeholder exactly the height of its rows', () => {
		// Wide: rows are at least 88px with a 1px line between them.
		expect(src).toContain('.lay1 .rw { grid-column: 1 / -1; grid-template-columns: subgrid; height: auto; min-height: 88px;');
		expect(src).toContain('.lay1 .rw + .rw { border-top: 1px solid var(--line); }');
		expect(src).toContain('.lay1 .ph { grid-column: 1 / -1; height: calc(var(--n) * 89px - 1px); }');
		// Narrow phones: one fixed row height, so wrapped titles never make a day taller than its placeholder.
		expect(src).toContain('.lay1 .rw { height: 68px; min-height: 0; }');
		expect(src).toContain('.lay1 .ph { height: calc(var(--n) * 68px); }');
	});

	it('starts afresh when other dates are picked, so days drawn before do not all fill at once', () => {
		const page = readFileSync(new URL('../../routes/calendar/+page.svelte', import.meta.url), 'utf8');
		expect(page).toMatch(/\{#key follows\}<CalListRows /);
	});

	it('reuses Intl.DateTimeFormat instances across days instead of calling toLocaleDateString per row', () => {
		expect(src).not.toContain('toLocaleDateString');
		expect(src).toContain('new Intl.DateTimeFormat(');
	});
});
