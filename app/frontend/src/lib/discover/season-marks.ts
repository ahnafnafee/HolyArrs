import type { SeasonSummary } from '#lib/core/types.ts';

// One short mark per season from the counts the title record already carries.
// When a mark moves, that season's cached episode list is out of date (#1323).
export function seasonMarks(seasons: SeasonSummary[] | undefined, rev: number): Map<number, string> {
	const out = new Map<number, string>();
	for (const s of seasons ?? []) out.set(s.number, [rev, s.in_library, s.missing, s.better_wanted, s.downloading ?? 0, s.failed ?? 0, s.episodes].join('|'));
	return out;
}

// Seasons whose mark changed. A season seen for the first time is not stale: it loads when opened.
export function staleSeasons(before: Map<number, string>, now: Map<number, string>): number[] {
	const out: number[] = [];
	for (const [n, m] of now) if (before.has(n) && before.get(n) !== m) out.push(n);
	return out;
}
