// The props of LibraryList.svelte, kept here for the component's size cap.
import type { ComponentProps } from 'svelte';
import type { audienceOf } from '#lib/ui/title-status.ts';
import type { Density, PosterSize } from '#lib/ui/library-art.ts';
import type { EpisodeView, TitleView } from '../core/types.ts';
import type CollectionMissing from './CollectionMissing.svelte';
import type { MissingParts } from './collections.ts';
import type { Kind } from './library.ts';
import type { View } from './library-view.ts';
import type { PosterDetail } from './poster.ts';
import type { Column, FilterState, LibKind, SortDir, SortKey } from './table.ts';

import type { MoviePages } from './movie-pages.svelte.ts';

export type LibraryListProps = {
	pages?: MoviePages;
	loadMovieOffset?: (offset:number, locate?:number)=>Promise<void>;
	titles: TitleView[];
	shown: TitleView[];
	loaded: boolean;
	error: string;
	view: View;
	kind: Kind;
	libKind: LibKind;
	filter: FilterState;
	sort: { key: SortKey; dir: SortDir };
	grouped: boolean;
	/** Show missing (#1203): off, on (under each heading) or only (headings and their missing movies). */
	missing?: 'off' | 'on' | 'only';
	missingOfSet?: (seriesId: number) => MissingParts | undefined;
	keepOf?: (seriesId: number) => boolean | undefined;
	setKeepSet?: (seriesId: number, on: boolean) => void;
	flow?: ComponentProps<typeof CollectionMissing>['flow'];
	kindTitle: string;
	q: string;
	filtersOn: number;
	who: ReturnType<typeof audienceOf>;
	canManage: boolean;
	selecting: boolean;
	picked: Set<number>;
	lastOpenedId: number | null;
	chosenCols: Column[];
	/** Ids of chosen columns that do not fit at this width (for the Columns picker). */
	cutIds?: string[];
	density: Density;
	posterSize: PosterSize;
	posterDetail: PosterDetail;
	posterDates?: boolean;
	seriesOfTitle: Map<number, number>;
	seriesName: (id: number) => string;
	phone: boolean;
	listWidth: number;
	gridEl?: HTMLElement;
	listEl: HTMLElement | null;
	progressText: (t: TitleView) => string;
	artistHref: (musicbrainz: string) => string;
	episodeLabel: (ep: EpisodeView, order: string) => string;
	retryLoad: () => void;
	clearFilters: () => void;
	togglePick: (id: number) => void;
	startSelecting: (id?: number) => void;
	setSort: (key: SortKey, dir?: SortDir) => void;
	searchTitles: (ids: number[]) => void;
	setKeep: (ids: number[], keep: boolean) => void;
	refreshTitle: (t: TitleView) => void;
};
