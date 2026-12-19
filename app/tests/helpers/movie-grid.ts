type FixtureTitle = {
	id: number; name: string; kind: string;
	versions?: { id: number; library_folder_id?: number; }[];
	slots?: { file?: { Quality?: { resolution?: number; }; }; }[];
};

// The browser tests own these responses. Their fixture rows only exercise
// display-name search, folder membership and on-disk resolutions.
export function movieGridFixture(url: URL, titles: FixtureTitle[]) {
	const q = url.searchParams;
	const movies = titles.filter(t => t.kind === 'movie');
	const folder = Number(q.get('folder')), resolution = Number(q.get('resolution'));
	const term = q.get('q')?.toLowerCase() ?? '';
	const folderCounts: Record<number, number> = {}, resolutions: Record<number, number> = {};
	const matching = movies.filter(t => {
		if (!t.name.toLowerCase().includes(term)) return false;
		const fs = new Set(t.versions?.map(v => v.library_folder_id).filter((v): v is number => !!v));
		const rs = new Set(t.slots?.map(s => s.file?.Quality?.resolution).filter((v): v is number => !!v));
		if (!resolution || rs.has(resolution)) for (const id of fs) folderCounts[id] = (folderCounts[id] ?? 0) + 1;
		if (!folder || fs.has(folder)) for (const id of rs) resolutions[id] = (resolutions[id] ?? 0) + 1;
		return (!folder || fs.has(folder)) && (!resolution || rs.has(resolution));
	});
	if (q.get('mode') === 'facets') return {
		counts: { status: { all: matching.length }, kept: { any: matching.length }, folders: folderCounts, resolutions, askers: {}, series: {}, codecs: {}, mine: 0, watched: 0, length: 0, copies: 0, subs: 0 }, askers: [], missing_count: 0, better_count: 0
	};
	if (q.get('mode') === 'ids') return { ids: matching.map(t => t.id), selection: matching.map(t => ({ id: t.id, name: t.name, later: false })) };
	const position = matching.findIndex(t => t.id === Number(q.get('locate')));
	const offset = position >= 0 ? Math.floor(position / 96) * 96 : Number(q.get('offset'));
	const letters = Object.fromEntries([...matching].reverse().map(t => [t.name[0], t.id]));
	return { entries: matching.slice(offset, offset + 96), offset, limit: 96, matched_titles: matching.length, kind_total: movies.length, entry_total: matching.length, view: 'fixture-view', letters };
}
