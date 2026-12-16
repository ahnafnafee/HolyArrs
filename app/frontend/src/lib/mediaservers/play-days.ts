export type PlayDay = { day: string; plays: number; watch_ms: number };
export type PlayStep = 'day' | 'week' | 'month';

const dayMs = 86_400_000;
const text = (ms: number) => new Date(ms).toISOString().slice(0, 10);

/** Fills the quiet days in and adds days up into weeks (from Monday) or months once there are too many to read. All in UTC. */
export function playSteps(days: PlayDay[], from: string, through: string): { step: PlayStep; bars: PlayDay[] } {
	let first = Date.parse(from || days[0]?.day || '');
	let last = Date.parse(through || days.at(-1)?.day || '');
	if (!days.length || Number.isNaN(first) || Number.isNaN(last) || last < first) return { step: 'day', bars: [] };
	// A long range shows only the part with plays, so a mistyped year draws no endless row.
	if (last - first > 183 * dayMs) {
		first = Math.max(first, Date.parse(days[0].day));
		last = Math.min(last, Date.parse(days[days.length - 1].day));
	}
	const span = (last - first) / dayMs + 1;
	const step: PlayStep = span <= 31 ? 'day' : span <= 183 ? 'week' : 'month';
	const startOf = (ms: number) => {
		const d = new Date(ms);
		if (step === 'week') return ms - ((d.getUTCDay() + 6) % 7) * dayMs;
		return step === 'month' ? Date.UTC(d.getUTCFullYear(), d.getUTCMonth()) : ms;
	};
	const bars = new Map<string, PlayDay>();
	for (let ms = first; ms <= last; ms += dayMs) {
		const day = text(startOf(ms));
		if (!bars.has(day)) bars.set(day, { day, plays: 0, watch_ms: 0 });
	}
	for (const d of days) {
		const bar = bars.get(text(startOf(Date.parse(d.day))));
		if (!bar) continue;
		bar.plays += d.plays;
		bar.watch_ms += d.watch_ms;
	}
	return { step, bars: [...bars.values()] };
}
