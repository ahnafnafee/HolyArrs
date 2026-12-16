// Which of a Plex server's libraries the background jobs read, as the picker shows and saves it.

/** One library as GET /media-servers/{id}/libraries lists it. */
export interface ReadLibrary {
	key: string;
	title: string;
	kind: 'movie' | 'show' | 'music';
	on: boolean;
}

/** The boxes as they start: the saved picks, or everything when no movie or TV library is picked. */
export function readChecks(libs: ReadLibrary[]): Record<string, boolean> {
	const any = libs.some((l) => l.kind !== 'music' && l.on);
	return Object.fromEntries(libs.map((l) => [l.key, l.kind === 'music' ? l.on : !any || l.on]));
}

/** The keys to save: none when every movie and TV library is on (new ones are read too); music picks are kept. */
export function pickedToSend(libs: ReadLibrary[], on: Record<string, boolean>): string[] {
	const video = libs.filter((l) => l.kind !== 'music');
	const all = video.every((l) => on[l.key]);
	return libs.filter((l) => on[l.key] && (l.kind === 'music' || !all)).map((l) => l.key);
}
