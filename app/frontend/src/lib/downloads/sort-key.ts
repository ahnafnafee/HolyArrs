// The value a Downloads row sorts by in a column; facet is the Swarm column's pick.
import { bareNames } from '#lib/core/plain.ts';
import type { DownloadRow } from '../core/types.ts';
import { quality, type ColId, type SwarmFacet } from './columns.ts';
import { kindOf, rowName } from './downloaders.ts';
import { categoryWords, protocolOf } from './size.ts';
import { statusWord } from './status-tabs.ts';

const time = (v: string | undefined) => (v ? Date.parse(v) : undefined);

export function sortKey(r: DownloadRow, id: ColId, facet: SwarmFacet): number | string | undefined {
	const tor = r.protocol === 'torrent';
	switch (id) {
		case 'title': return rowName(r);
		case 'kind': return kindOf(r) || categoryWords(r.category) || '';
		case 'proto': return protocolOf(r);
		case 'progress': return r.progress;
		case 'status': return statusWord(r);
		case 'size': return r.size || undefined;
		case 'quality': return quality(r.name);
		case 'added': return time(r.started_at);
		// Swarm sorts by the facet picked in its header.
		case 'swarm': {
			if (!tor) return undefined;
			return facet === 'ratio' ? (r.ratio ?? undefined) : facet === 'peers' ? (r.peers ?? 0) : (r.seeds ?? 0);
		}
		case 'tracker': return r.tracker;
		case 'requested': return r.requested_by ? bareNames(r.requested_by) : undefined;
		case 'source': return r.source_name;
		case 'category': return categoryWords(r.category);
	}
	return undefined;
}
