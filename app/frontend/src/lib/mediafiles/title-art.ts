// Fetches the first artwork URL per title, cached briefly and shared between callers.
import { api } from '../core/api.ts';

type Brief = { id: number; artwork?: string[] };

let kept: { at: number; map: Map<number, string> } | null = null;
let inflight: Promise<Map<number, string>> | null = null;

// Reuses the last map for 60s and joins a request already in flight; on failure falls back to the last map.
export function titleArt(): Promise<Map<number, string>> {
	if (kept && Date.now() - kept.at < 60_000) return Promise.resolve(kept.map);
	if (inflight) return inflight;
	inflight = api
		.get<{ titles: Brief[] } | Brief[]>('/titles?brief=1')
		.then((r) => {
			const list = Array.isArray(r) ? r : (r.titles ?? []);
			const map = new Map<number, string>();
			for (const t of list) if (t.artwork?.[0]) map.set(t.id, t.artwork[0]);
			kept = { at: Date.now(), map };
			return map;
		})
		.catch(() => kept?.map ?? new Map<number, string>())
		.finally(() => (inflight = null));
	return inflight;
}

// Posters read by id, kept 60s per title like the whole map above.
const byId = new Map<number, { at: number; art: string }>();
// Reads still on the way, by title, so a second caller waits for them instead of asking again.
const pending = new Map<number, Promise<boolean>>();
// Ids per read: the server refuses more (maxBriefIDs in cmd/holyarrs/titles_brief.go).
const BATCH = 500;

// Reads one batch into byId; a failed read (false) leaves byId as it was.
function readBatch(part: number[]): Promise<boolean> {
	const p = api
		.get<{ titles: Brief[] }>(`/titles?brief=1&ids=${part.join(',')}`)
		.then((r) => {
			const at = Date.now();
			for (const id of part) byId.set(id, { at, art: '' });
			for (const t of r.titles ?? []) byId.set(t.id, { at, art: t.artwork?.[0] ?? '' });
			return true;
		})
		.catch(() => false)
		.finally(() => {
			for (const id of part) if (pending.get(id) === p) pending.delete(id);
		});
	for (const id of part) pending.set(id, p);
	return p;
}

// The first artwork URL of these titles only: a page's own rows, not the whole Library. Titles read in the last 60s (by
// id or in a fresh whole map) are not asked again, nor titles a read on the way already asks for; on failure the answer
// holds what is still kept, older entries included, and onfail is told.
export async function titleArtOf(ids: number[], onfail?: () => void): Promise<Map<number, string>> {
	const now = Date.now();
	const wanted = [...new Set(ids)].filter((id) => id > 0);
	const asked = new Set(wanted);
	// Past their keep, entries for titles not asked for go, so a tab left open does not grow without end. An asked one
	// stays until its re-read lands, as the answer if that read fails.
	for (const [id, one] of byId) if (now - one.at >= 60_000 && !asked.has(id)) byId.delete(id);
	const fresh = (id: number) => now - (byId.get(id)?.at ?? -Infinity) < 60_000;
	const whole = kept && now - kept.at < 60_000 ? kept.map : null;
	const waits = new Set<Promise<boolean>>();
	const ask: number[] = [];
	for (const id of wanted) {
		if (fresh(id) || whole?.has(id)) continue;
		const on = pending.get(id);
		if (on) waits.add(on);
		else ask.push(id);
	}
	for (let i = 0; i < ask.length; i += BATCH) waits.add(readBatch(ask.slice(i, i + BATCH)));
	if ((await Promise.all(waits)).includes(false)) onfail?.();
	const out = new Map<number, string>();
	for (const id of wanted) {
		const art = byId.get(id)?.art || whole?.get(id) || (byId.has(id) ? '' : kept?.map.get(id));
		if (art) out.set(id, art);
	}
	return out;
}
