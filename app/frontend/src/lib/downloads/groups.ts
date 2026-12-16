import type { DownloadRow } from '../core/types.ts';

// Cross-seeds: torrents of one Downloader the server marks as seeding the same data show as one row.

const RANK: Record<string, number> = { failed: 3, stalled: 2, paused: 1 };
const rank = (r: DownloadRow) => RANK[r.phase] ?? RANK[r.state] ?? 0;

/** The member a group shows: the one HolyArrs sent, else one matched to a title, else the oldest. */
export function groupLead(members: DownloadRow[]): DownloadRow {
	const own = members.find((m) => !m.outside && !m.client_item);
	if (own) return own;
	const linked = members.find((m) => m.title_id || m.linked);
	if (linked) return linked;
	return [...members].sort((a, b) => (a.started_at ?? '').localeCompare(b.started_at ?? ''))[0];
}

/** Joins cross-seeds into one row each, in the place of the first member; other rows pass as they are. */
export function groupRows(rows: DownloadRow[]): DownloadRow[] {
	const by = new Map<string, DownloadRow[]>();
	for (const r of rows) {
		if (!r.group || r.protocol !== 'torrent' || !r.downloader_id) continue;
		const k = `${r.downloader_id}|${r.group}`;
		let list = by.get(k);
		if (!list) {
			list = [];
			by.set(k, list);
		}
		list.push(r);
	}
	const out: DownloadRow[] = [];
	const done = new Set<string>();
	for (const r of rows) {
		const k = r.group && r.protocol === 'torrent' && r.downloader_id ? `${r.downloader_id}|${r.group}` : '';
		const members = k ? by.get(k) : undefined;
		if (!members || members.length < 2) {
			out.push(r);
			continue;
		}
		if (done.has(k)) continue;
		done.add(k);
		out.push(joined(members));
	}
	return out;
}

function joined(members: DownloadRow[]): DownloadRow {
	const lead = groupLead(members);
	const worst = members.reduce((w, m) => (rank(m) > rank(w) ? m : w), lead);
	const sum = (f: (m: DownloadRow) => number | undefined) => members.reduce((n, m) => n + (f(m) ?? 0), 0);
	const uploaded = sum((m) => (m.ratio ?? 0) * (m.size || lead.size));
	const known = members.some((m) => m.ratio != null);
	return {
		...lead,
		phase: worst.phase,
		state: worst.state,
		label: worst.label,
		text: worst.text,
		client_hint: worst.client_hint,
		seeds: sum((m) => m.seeds),
		peers: sum((m) => m.peers),
		up_speed: sum((m) => m.up_speed),
		ratio: known && lead.size ? uploaded / lead.size : lead.ratio,
		members
	};
}

/** Every download behind these rows: a group stands for each of its members. */
export const expand = (rows: DownloadRow[]): DownloadRow[] => rows.flatMap((r) => r.members ?? [r]);

/** The tracker cell: the lead's tracker, and how many more trackers seed the same data. */
export function trackerLine(r: DownloadRow): string {
	const first = r.tracker || r.members?.find((m) => m.tracker)?.tracker || '';
	const more = (r.members?.length ?? 1) - 1;
	return more > 0 && first ? `${first} +${more}` : first;
}
