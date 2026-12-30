import { ApiError } from '../core/api.ts';
import { detailPath } from '../core/paths.ts';
import { shownScore } from '../core/rating.ts';
import { t } from '../core/i18n/i18n.svelte.ts';
import { serverWords } from '../core/i18n/server-words.ts';
import type { AskBrief, Hide, LookupMovie, LookupShow, TitleView } from '../core/types.ts';

/** A movie lookup in the Library also says which request lines its copies answer ("main" for the plain copy). */
type WithCopies = LookupMovie & { copies?: string[]; line_asks?: Record<string, AskBrief> };

export type DetailKind = 'movie' | 'show';

type Raw = Record<string, unknown>;
type Get = <T>(path: string, signal?: AbortSignal) => Promise<T>;

export interface DetailPerson {
	name: string;
	role?: string;
	image?: string | null;
	id?: string;
}

export interface DetailCard {
	kind: DetailKind;
	tmdb: string;
	name: string;
	year?: number;
	poster?: string | null;
}

export interface TitleDetails {
	kind: DetailKind;
	tmdb: string;
	name: string;
	year?: number;
	overview?: string;
	/** From the metadata answer, so the hero draws its tagline and season count with the title instead of after the rows load. */
	tagline?: string;
	seasonCount?: number;
	poster?: string | null;
	backdrop?: string | null;
	genres: string[];
	runtime?: number;
	rating?: string;
	/** The age rating of the reader's country, by app language, where it differs from rating (shown only; Kids limits read rating). */
	ratings?: Record<string, string>;
	network?: string;
	cast: DetailPerson[];
	similar: DetailCard[];
	titleId?: number;
	neverAdd?: boolean;
	ask?: AskBrief;
	ask4k?: AskBrief;
	has4k?: boolean;
	/** In the Library: the request lines its copies answer ("4k", lines kept as their own copy, "main" for the plain copy). */
	copies?: string[];
	/** A movie's open asks on lines kept as their own copy other than 4K (a dub kept beside the original), by line id. */
	lineAsks?: Record<string, AskBrief>;
	movie?: LookupMovie;
	show?: LookupShow;
	/** Hidden from browsing for the viewer. */
	hidden?: boolean;
	/** The hides that cover it, for owners and admins. */
	hides?: Hide[];
	/** The media servers holding it in a library counted as owned. */
	ownedOn?: string[];
	/** The quality that server holds of it; upgrade: a better copy can be asked for. */
	serverCopy?: { quality: string; upgrade: boolean };
	/** Built from what HolyArrs stores because the metadata server did not answer: no cast, similar titles or scores. */
	partial?: boolean;
}

function serverCopyOf(v: unknown): TitleDetails['serverCopy'] {
	const c = v as { quality?: unknown; upgrade?: unknown } | undefined;
	return c && typeof c.quality === 'string' && c.quality ? { quality: c.quality, upgrade: c.upgrade === true } : undefined;
}

// Kept so a title page can paint at once from what search already knew.
const seen = new Map<string, Partial<TitleDetails>>();

export function isDetailKind(k: string): k is DetailKind {
	return k === 'movie' || k === 'show';
}

export { detailPath };

export function remember(kind: DetailKind, tmdb: string, d: Partial<TitleDetails>): void {
	seen.set(`${kind}:${tmdb}`, d);
}
export function remembered(kind: DetailKind, tmdb: string): Partial<TitleDetails> | undefined {
	return seen.get(`${kind}:${tmdb}`);
}

export function fromMetadata(kind: DetailKind, tmdb: string, raw: Raw): TitleDetails {
	const genres = Array.isArray(raw.genres) ? raw.genres.map((g) => (typeof g === 'string' ? g : str((g as Raw)?.name))).filter((g): g is string => !!g) : [];
	const votes = num(raw.vote_count) ?? num(raw.votes);
	const own = str(raw.rating);
	const stars = shownScore(num(raw.vote_average) ?? num(raw.score), votes);
	const rating = own && !/\/\s*10$/.test(own) ? own : stars !== undefined ? `${stars.toFixed(1)}/10` : undefined;
	return {
		kind,
		tmdb,
		name: str(raw.name) ?? str(raw.title) ?? '',
		year: num(raw.year),
		overview: str(raw.overview),
		tagline: str(raw.tagline),
		seasonCount: list(raw.seasons).filter((x) => num(x.number) && num(x.episode_count)).length || undefined,
		poster: str(raw.poster),
		backdrop: str(raw.backdrop),
		genres,
		runtime: num(raw.runtime_minutes) ?? num(raw.runtime),
		rating,
		ratings: raw.ratings as TitleDetails['ratings'],
		network: str(raw.network),
		cast: list(raw.cast ?? raw.people)
			.map((p) => ({ name: str(p.name) ?? '', role: str(p.character) ?? str(p.role), image: str(p.image) ?? str(p.profile), id: str(p.id) ?? (num(p.id) ? String(p.id) : undefined) }))
			.filter((p) => p.name),
		similar: list(raw.similar)
			.map((s) => {
				const id = str((s.ids as Raw | undefined)?.tmdb) ?? str(s.tmdb) ?? (num(s.id) ? String(s.id) : undefined);
				return { kind: (str(s.kind) === 'show' ? 'show' : kind) as DetailKind, tmdb: id ?? '', name: str(s.name) ?? str(s.title) ?? '', year: num(s.year), poster: str(s.poster) };
			})
			.filter((s) => s.tmdb && s.name),
		titleId: num(raw.title_id),
		ownedOn: Array.isArray(raw.owned_on) && raw.owned_on.length ? raw.owned_on.filter((x): x is string => typeof x === 'string') : undefined,
		serverCopy: serverCopyOf(raw.server_copy),
		hidden: raw.hidden === true || undefined,
		partial: raw.partial === true || undefined,
		hides: Array.isArray(raw.hides) ? (raw.hides as Hide[]) : undefined
	};
}

export function fromMovie(m: LookupMovie): TitleDetails {
	return { kind: 'movie', tmdb: m.ids.tmdb ?? '', name: m.name, year: num(m.year), overview: m.overview || undefined, poster: m.poster, genres: [], runtime: num(m.runtime), cast: [], similar: [], titleId: m.title_id, neverAdd: m.never_add, ask: m.ask, ask4k: m.ask_4k, has4k: m.has_4k, copies: (m as WithCopies).copies, lineAsks: (m as WithCopies).line_asks, movie: m, hidden: m.hidden || undefined, ownedOn: m.owned_on };
}
export function fromShow(s: LookupShow): TitleDetails {
	return { kind: 'show', tmdb: s.ids.tmdb ?? '', name: s.name, year: num(s.year), overview: s.overview || undefined, poster: s.poster, genres: [], runtime: num(s.runtime), network: s.network, cast: [], similar: [], titleId: s.title_id, neverAdd: s.never_add, ask: s.ask, copies: (s as LookupShow & { copies?: string[] }).copies, show: s, hidden: s.hidden || undefined, ownedOn: s.owned_on };
}

/** A Library title's own record as a details page, for when the metadata server cannot be reached. */
export function fromLibrary(kind: DetailKind, tmdb: string, v: TitleView): TitleDetails {
	return { kind, tmdb, name: v.name, year: num(v.year), overview: str(v.overview), poster: v.artwork?.[0] ?? null, backdrop: str(v.backdrop) ?? null, genres: v.genres ?? [], runtime: num(v.runtime_minutes), rating: str(v.rating), cast: [], similar: [], titleId: v.id, partial: true };
}

// A details read the server or a proxy could not answer (0, 5xx) is asked once more after this wait, then the page says so with Retry.
export const DETAILS_RETRY_MS = 1500;
const passing = (e: unknown) => e instanceof ApiError && (e.status === 0 || e.status >= 500);
const pause = (ms: number, signal?: AbortSignal) =>
	new Promise<void>((done, fail) => {
		if (signal?.aborted) return fail(signal.reason ?? new DOMException('Aborted', 'AbortError'));
		const t = setTimeout(done, ms);
		signal?.addEventListener('abort', () => (clearTimeout(t), fail(signal.reason ?? new DOMException('Aborted', 'AbortError'))), { once: true });
	});

export async function loadDetails(get: Get, kind: DetailKind, tmdb: string, signal?: AbortSignal, onMeta?: (meta: TitleDetails) => void, retryMs = DETAILS_RETRY_MS, libraryId?: number): Promise<TitleDetails | null> {
	const path = `/metadata/${kind}/${encodeURIComponent(tmdb)}`;
	// Both asks start together; the lookup is settled below so its failure is never unhandled while metadata is awaited.
	const metaAsk = get<Raw>(path, signal).catch(async (e: unknown) => {
		if (!passing(e)) throw e;
		await pause(retryMs, signal);
		return get<Raw>(path, signal);
	});
	const term = encodeURIComponent(`tmdb:${tmdb}`);
	const lookup: Promise<TitleDetails | null> =
		kind === 'movie'
			? get<{ movies: LookupMovie[] }>(`/titles/lookup?term=${term}`, signal).then((r) => {
					const m = r.movies.find((x) => x.ids.tmdb === tmdb);
					return m ? fromMovie(m) : null;
				})
			: get<{ shows: LookupShow[] }>(`/shows/lookup?term=${term}&source=tmdb`, signal).then((r) => {
					const s = r.shows.find((x) => x.ids.tmdb === tmdb);
					return s ? fromShow(s) : null;
				});
	const looked = lookup.then(
		(v) => ({ ok: true as const, v }),
		(e: unknown) => ({ ok: false as const, e })
	);
	let meta: TitleDetails | null = null;
	// The server being down (after its one retry) is not fatal for a Library title: the page opens from the stored record.
	let down: unknown;
	try {
		meta = fromMetadata(kind, tmdb, await metaAsk);
	} catch (e) {
		if (!(e instanceof ApiError) || (e.status !== 404 && e.status !== 405 && !(passing(e) && libraryId))) throw e;
		if (passing(e)) down = e;
	}
	if (meta && meta.name) onMeta?.(meta);
	let found: TitleDetails | null = null;
	const r = await looked;
	if (r.ok) found = r.v;
	// A busy lookup still lets the page show from metadata.
	else if ((!meta && !down) || signal?.aborted) throw r.e;
	if (down) return { ...(found ?? fromLibrary(kind, tmdb, await get<TitleView>(`/titles/${libraryId}`, signal))), partial: true };
	if (!meta) return found;
	if (!found) return meta;
	return { ...found, ...meta, name: meta.name || found.name, overview: meta.overview ?? found.overview, poster: meta.poster ?? found.poster, year: meta.year ?? found.year, titleId: found.titleId ?? meta.titleId, neverAdd: found.neverAdd, ask: found.ask, ask4k: found.ask4k, has4k: found.has4k, copies: found.copies, lineAsks: found.lineAsks, movie: found.movie, show: found.show, hidden: meta.hidden || found.hidden, hides: meta.hides, ownedOn: meta.ownedOn ?? found.ownedOn, serverCopy: meta.serverCopy };
}

export function fourKOffer(d: Pick<TitleDetails, 'kind' | 'titleId' | 'neverAdd' | 'ask' | 'ask4k' | 'has4k'>): 'ask' | 'asked' | null {
	if (d.kind !== 'movie' || d.neverAdd || d.has4k) return null;
	if (d.ask4k?.mine) return 'asked';
	return d.titleId || d.ask?.mine ? 'ask' : null;
}

export function metaLine(d: Pick<TitleDetails, 'kind' | 'year' | 'runtime' | 'genres' | 'network'>): string[] {
	const out: string[] = [];
	if (d.year) out.push(String(d.year));
	if (d.kind === 'show') out.push(t('metadata.details.tvShow'));
	else out.push(t('metadata.details.movie'));
	if (d.runtime) out.push(d.runtime >= 60 ? `${Math.floor(d.runtime / 60)}h ${d.runtime % 60 ? `${d.runtime % 60}m` : ''}`.trim() : `${d.runtime}m`);
	if (d.network) out.push(d.network);
	return [...out, ...d.genres.slice(0, 3).map((g) => serverWords(g))];
}

export function installHeroPrefetch(preload: (backdrop: string | null | undefined) => void): () => void {
	let timer: ReturnType<typeof setTimeout> | undefined;
	const over = (e: PointerEvent) => {
		if (e.pointerType !== 'mouse') return;
		clearTimeout(timer);
		const a = (e.target as Element | null)?.closest?.('a[href]');
		const m = a?.getAttribute('href')?.match(/\/title\/(movie|show)\/(\d+)/);
		if (m) timer = setTimeout(() => preload(remembered(m[1] as DetailKind, m[2])?.backdrop), 80);
	};
	window.addEventListener('pointerover', over, { capture: true, passive: true });
	return () => {
		clearTimeout(timer);
		window.removeEventListener('pointerover', over, { capture: true });
	};
}

const str = (v: unknown) => (typeof v === 'string' && v.trim() ? v.trim() : undefined);
const num = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : undefined);
const list = (v: unknown): Raw[] => (Array.isArray(v) ? (v.filter((x) => x && typeof x === 'object') as Raw[]) : []);
