// The Library folders a shelf can be narrowed to: the folders of its kind (every folder on All), by name.
export interface FolderChoice { id: number; path: string; kind: string; label: string }

export function folderChoicesFor<T extends FolderChoice>(folders: T[], kind: string): T[] {
	const want = kind === 'artist' ? 'music' : kind;
	return folders.filter((f) => kind === 'all' || f.kind === want).toSorted((a, b) => (a.label || a.path).localeCompare(b.label || b.path));
}
