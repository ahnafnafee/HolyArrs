// Types and request helpers for reviewing and removing a movie collection.
import { t } from '../core/i18n/i18n.svelte.ts';
import { discoverCard, type ExploreCard, type ProviderItem } from '../ui/title-cards.ts';

export interface MovieCollection {
	id: number;
	source_id: string;
	name: string;
	owned_titles: number;
	/** Newly released movies of this collection are added each day (#1203). */
	keep_complete?: boolean;

	title_ids?: number[];
}

export interface CollectionFile {
	id: number;
	version_id: number;
	path: string;
	origin: string;
	state: string;
	protected: boolean;
}

export interface CollectionTitle {
	id: number;
	name: string;
	year?: number;
	state: string;
	version_ids: number[];
	files: CollectionFile[];
	protected: boolean;
}

export interface CollectionDetail extends MovieCollection {
	titles: CollectionTitle[];
}

export interface CollectionChoice {
	delete_files: boolean;
	never_add: boolean;
	acknowledge_protection: boolean;
}

export interface CollectionReviewTitle extends CollectionTitle {
	selected: boolean;
	skip?: string;
}

export interface CollectionRemoveResult {
	title_id: number;
	name: string;
	status: 'removed' | 'skipped' | 'failed';
	error?: string;
}

export interface CollectionReview {
	collection: MovieCollection;
	titles: CollectionReviewTitle[];
	choice: CollectionChoice;
	review_token: string;
	applied: boolean;
	results?: CollectionRemoveResult[];
}

export function collectionStart(): CollectionChoice {
	return { delete_files: false, never_add: false, acknowledge_protection: false };
}

// Ids are sorted so the same selection always makes the same body and review token.
export function collectionBody(titleIds: number[], choice: CollectionChoice, reviewToken = '') {
	return { title_ids: [...titleIds].sort((a, b) => a - b), ...choice, ...(reviewToken ? { review_token: reviewToken } : {}) };
}

// One plain sentence per title for the result list.
export function collectionResultLine(r: CollectionRemoveResult): string {
	if (r.status === 'removed') return t('mediafiles.collections.removed', { name: r.name });
	if (r.status === 'skipped') return t('mediafiles.collections.skipped', { name: r.name, why: r.error ?? t('mediafiles.collections.wasSkipped') });
	return t('mediafiles.collections.failed', { name: r.name, why: r.error ?? t('mediafiles.collections.tryAgain') });
}

/** A collection's released movies the Library lacks (#1203); coming counts the ones not out yet. */
export interface MissingParts {
	tmdb_id: string;
	parts: ProviderItem[];
	coming: number;
	unread?: boolean;
}

/** The TMDB id of a collection, or '' for one that is not from TMDB. */
export const collectionTmdb = (c: Pick<MovieCollection, 'source_id'>) => (c.source_id.startsWith('tmdb:') ? c.source_id.slice(5) : '');

/** The server reads at most this many collections per ask. */
export const missingChunk = 50;

/** Missing movies for every collection, asked 50 at a time, by TMDB collection id. A failed chunk leaves its collections out. */
export async function loadMissing(get: <T>(path: string) => Promise<T>, ids: string[], onChunk?: (m: Map<string, MissingParts>) => void): Promise<Map<string, MissingParts>> {
	const out = new Map<string, MissingParts>();
	const want = [...new Set(ids.filter(Boolean))];
	for (let i = 0; i < want.length; i += missingChunk) {
		try {
			const r = await get<{ collections: MissingParts[] }>(`/collections/missing?ids=${want.slice(i, i + missingChunk).join(',')}`);
			for (const c of r.collections) out.set(c.tmdb_id, c);
			onChunk?.(new Map(out));
		} catch {
			// The rest still load; these show as not looked up.
		}
	}
	return out;
}

/** Reads the movie collections and the collection each movie is in. The list carries each collection's movie ids; older servers need one read per collection. */
export async function readCollections(get: <T>(path: string) => Promise<T>): Promise<{ list: MovieCollection[]; of: Map<number, number> }> {
	const list = (await get<{ collections: MovieCollection[] }>('/collections')).collections;
	const details = list.every((c) => c.title_ids) ? [] : await Promise.all(list.map((c) => get<CollectionDetail>(`/collections/${c.id}`).catch(() => null)));
	const of = new Map<number, number>();
	for (const c of list) for (const id of c.title_ids ?? []) of.set(id, c.id);
	for (const d of details) for (const t of d?.titles ?? []) of.set(t.id, d!.id);
	return { list, of };
}

/** Every missing movie that can still be added or requested, once each, for Add all missing. */
export function missingToAdd(series: MovieCollection[], missing: Map<string, MissingParts>, flow: { live: (c: ExploreCard) => ExploreCard; action: (c: ExploreCard) => unknown }): ExploreCard[] {
	const seen = new Set<string>();
	const out: ExploreCard[] = [];
	for (const c of series) {
		for (const p of missing.get(collectionTmdb(c))?.parts ?? []) {
			if (seen.has(p.tmdb_id)) continue;
			seen.add(p.tmdb_id);
			const card = flow.live(discoverCard(p, 'missing'));
			if (!card.titleId && flow.action(card)) out.push(card);
		}
	}
	return out;
}
