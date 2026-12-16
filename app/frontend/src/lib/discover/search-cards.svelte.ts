// Search's result cards: a movie, show, artist or person as a card, and the owned mark on it.
import { pickFrom, type CardArtPick } from '#lib/ui/card-art.ts';
import type { SearchScope } from './search-address.ts';
import type { CardOwned } from '#lib/ui/CardBadges.svelte';
import type { PersonSummary } from '#lib/ui/people.ts';
import { ownedOnWords, type ExploreCard } from '#lib/ui/title-cards.ts';
import { appPicture, artistHref } from '#lib/music/index.ts';
import { detailPath } from '#lib/metadata/index.ts';
import type { LookupArtist } from '#lib/music/index.ts';
import { to } from '#lib/core/paths.ts';
import { serverWords } from '#lib/core/i18n/server-words.ts';
import type { LookupMovie, TitleView } from '#lib/core/types.ts';
import type { LookupShow } from '#lib/core/types.ts';
import { t } from '#lib/core/i18n/i18n.svelte.ts';

export type Card = { key: string; type: Exclude<SearchScope, 'all'>; titleId?: number; name: string; year?: number; image?: string | null; /** The wide picture of a movie or show, shown before its poster. */ wide?: string | null; logo?: string | null; art?: CardArtPick; href: string; owned: CardOwned | null; preview?: { kind: 'movie' | 'show'; tmdb: string; year?: number; titleId?: number }; artist?: LookupArtist; /** A show TMDB does not know: it has no title page, so the card adds or asks for it by its own id. */ show?: LookupShow; subtitle?: string; /** A movie or show as an Explore card, for its Add or Ask. */ ec?: ExploreCard };

export type LibraryAnswer = { titles: TitleView[]; albums: { id: number; title_id: number; name: string; artist: string; year?: number; image?: string }[]; people: { name: string; titles: { id: number; name: string; kind: string }[] }[] };

export const inLibrary: CardOwned = { state: 'available', get label() { return t('discover.searchCards.inYourLibrary'); } };
// A result hidden from browsing: managers still find it to add it.
const hiddenMark: CardOwned = { state: 'declined', get label() { return t('discover.hidden.pill'); } };
// A result a media server holds in a library counted as owned.
const ownedOnMark = (server: string): CardOwned => ({ state: 'available', label: ownedOnWords(server) });
function askMark(ask: { state: string; mine: boolean } | undefined | null): CardOwned | null {
	if (!ask || ask.state === 'turned_down') return null;
	return { state: 'requested', label: ask.state === 'approved' ? t('discover.searchCards.approvedWaiting') : t('discover.searchCards.requested') };
}
/** A search result as an Explore card, so its + adds or asks the same way. */
const asCard = (key: string, kind: 'movie' | 'show', name: string, year: number | undefined, tmdb: string, titleId: number | undefined, ask: LookupMovie['ask'], ownedOn?: string[]): ExploreCard =>
	({ key, kind, name, year, titleId, ref: `tmdb:${tmdb}`, status: titleId ? 'in_library' : undefined, badges: [], mine: !!ask?.mine, ask: ask && ask.state !== 'turned_down' ? ask : undefined, ...(!titleId && ownedOn?.length ? { ownedOn: ownedOn[0] } : {}) });
export const movieCard = (m: LookupMovie): Card | null =>
	m.ids.tmdb
		? { key: `m${m.ids.tmdb}`, type: 'movie', titleId: m.title_id || undefined, name: m.name, year: m.year || undefined, subtitle: m.year ? String(m.year) : undefined, image: m.poster, wide: m.backdrop, logo: m.logo, art: pickFrom(m.card), href: to(m.title_id ? `/library/${m.title_id}` : detailPath('movie', m.ids.tmdb)), owned: m.title_id ? inLibrary : m.owned_on?.length ? ownedOnMark(m.owned_on[0]) : m.hidden ? hiddenMark : askMark(m.ask), preview: { kind: 'movie', tmdb: m.ids.tmdb, year: m.year || undefined, titleId: m.title_id || undefined }, ec: asCard(`m${m.ids.tmdb}`, 'movie', m.name, m.year || undefined, m.ids.tmdb, m.title_id || undefined, m.ask, m.owned_on) }
		: null;
export const showCard = (s: LookupShow, i: number): Card => {
	const tmdb = s.ids.tmdb;
	return { key: `s${s.source}${s.ids[s.source] ?? s.name}${i}`, type: 'show', titleId: s.title_id || undefined, name: s.name, year: s.year, subtitle: s.year ? String(s.year) : undefined, image: s.poster, wide: s.backdrop, logo: s.logo, art: pickFrom(s.card), href: s.title_id ? to(`/library/${s.title_id}`) : tmdb ? to(detailPath('show', tmdb)) : '', owned: s.title_id ? inLibrary : s.owned_on?.length ? ownedOnMark(s.owned_on[0]) : s.hidden ? hiddenMark : askMark(s.ask), preview: tmdb ? { kind: 'show', tmdb, year: s.year, titleId: s.title_id || undefined } : undefined, show: tmdb ? undefined : s, ec: tmdb ? asCard(`s${s.source}${s.ids[s.source] ?? s.name}${i}`, 'show', s.name, s.year, tmdb, s.title_id || undefined, s.ask, s.owned_on) : undefined };
};
export const artistCard = (a: LookupArtist): Card => ({ key: `a${a.mbid}`, type: 'music', titleId: a.title_id || undefined, name: a.name, subtitle: a.disambiguation || [a.type, a.country].filter(Boolean).join(' · ') || undefined, image: appPicture(a.image), href: artistHref(a.mbid), owned: a.title_id ? inLibrary : askMark(a.ask), artist: a });
export const personCard = (p: PersonSummary): Card => ({ key: `p${p.id}`, type: 'people', name: p.name, subtitle: serverWords(p.department), image: p.profile, href: to(`/people/${encodeURIComponent(p.id)}`), owned: null });
