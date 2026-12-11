import type { StoragePart } from './types.ts';

export type Slice = { id: StoragePart['id']; bytes: number; share: number; start: number; color: string };

// One colour per part; the legend repeats each with its name and share, so the chart never relies on colour alone.
export const COLORS: Record<StoragePart['id'], string> = {
	library: '#0a7aff',
	metadata: '#af52de',
	artwork: '#ff9500',
	explore: '#34c759',
	history: '#ff2d55',
	backups: '#8e8e93'
};

// Share of the whole each part takes, with where its arc starts (0 to 1), biggest first. Empty parts have no arc.
export function slices(parts: StoragePart[]): Slice[] {
	const used = parts.filter((p) => p.bytes > 0).sort((a, b) => b.bytes - a.bytes);
	const total = used.reduce((n, p) => n + p.bytes, 0);
	let at = 0;
	return used.map((p) => {
		const share = total > 0 ? p.bytes / total : 0;
		const s = { id: p.id, bytes: p.bytes, share, start: at, color: COLORS[p.id] };
		at += share;
		return s;
	});
}

// Whole percent for the legend; a part under 1% reads "<1" so it never shows as nothing.
export function percent(share: number): string {
	if (share <= 0) return '0';
	const n = Math.round(share * 100);
	return n < 1 ? '<1' : String(n);
}
