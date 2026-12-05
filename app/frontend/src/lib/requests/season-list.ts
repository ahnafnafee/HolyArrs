// The owner's season list in the Add dialog: which seasons can be ticked and what Select all ticks.

/** One season row: its number and whether it is already asked for (shown, not tickable). */
export type SeasonRow = { number: number; asked: boolean };

/** The show's seasons in order, each marked when a request already covers it (an ask with no seasons covers the whole show). */
export function seasonRows(seasons: { number: number }[] | undefined, askedSeasons: number[] | undefined, asked: boolean): SeasonRow[] {
	const list = [...new Set((seasons ?? []).map((s) => s.number))].sort((a, b) => a - b);
	const whole = asked && !(askedSeasons?.length);
	return list.map((n) => ({ number: n, asked: whole || (askedSeasons ?? []).includes(n) }));
}

/** What Select all ticks: every season not already asked for; Specials only when they are the only season. */
export function selectAll(rows: SeasonRow[]): number[] {
	const open = rows.filter((r) => !r.asked);
	const real = open.filter((r) => r.number > 0);
	return (real.length ? real : open).map((r) => r.number);
}
