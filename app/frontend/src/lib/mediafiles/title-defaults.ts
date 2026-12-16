// Starting choices for a new title: built-in defaults, saved defaults and what is on offer.
import type { LibraryFolder, PickRulesView } from '../core/types.ts';
import type { TitleDefaults } from './types.ts';
import { t } from '../core/i18n/i18n.svelte.ts';

export type TitleKind = 'movie' | 'show';

export interface StartChoices {
	folderId: number;
	rulesId: number;
	keep: boolean;
	searchOnAdd: boolean;
}

export interface DefaultsLoader {
	// Loads once and reuses the answer; a failed load is not kept.
	load(): Promise<TitleDefaults | null>;
	// Drops the kept answer so the next load asks again.
	forget(): void;
}

// Id 0 means nothing picked yet; startChoices fills it from what exists.
export const builtInDefaults: Readonly<TitleDefaults> = Object.freeze({
	movie: Object.freeze({ library_folder_id: 0, pick_rules_id: 0, keep_up_to_date: true, search_on_add: true }),
	show: Object.freeze({ library_folder_id: 0, pick_rules_id: 0, keep_up_to_date: true, search_on_add: false })
});

// Choices are [value, name, help text]. The name and help read their words when used, so they follow the language.
function gate(value: string, name: string, help: string): [string, string, string] {
	const row = [value, '', ''] as [string, string, string];
	Object.defineProperty(row, 1, { get: () => t(name), enumerable: true });
	Object.defineProperty(row, 2, { get: () => t(help), enumerable: true });
	return row;
}

export const gateChoices: [string, string, string][] = [
	gate('announced', 'mediafiles.gate.announced', 'mediafiles.gate.announcedHelp'),
	gate('in_cinemas', 'mediafiles.gate.inCinemas', 'mediafiles.gate.inCinemasHelp'),
	gate('released', 'mediafiles.gate.released', 'mediafiles.gate.releasedHelp')
];

const offered = (id: number | null | undefined, list: { id: number }[]) => !!id && list.some((x) => x.id === id);

// The folder choice that lets the storage groups pick; sent as no folder (0).
export const autoFolder = -1;

// A turned-on storage group holds a folder of the kind, so the add boxes offer autoFolder.
export const grouped = (folders: { kind: string; storage_group?: string }[], kind: string) => folders.some((f) => f.kind === kind && !!f.storage_group);

// The library_folder_id an add sends for a folder choice.
export const folderToSend = (id: number) => (id === autoFolder ? 0 : id);

export function foldersFor(folders: LibraryFolder[], kind: TitleKind): LibraryFolder[] {
	return folders.filter((f) => f.kind === kind);
}

// Rules with no kinds apply to everything.
export function rulesFor(rules: PickRulesView[], kind: TitleKind): PickRulesView[] {
	return rules.filter((r) => !r.kinds.length || r.kinds.includes(kind));
}

// The folder set on the Pick rules for a new title of kind, while it can take one; else 0.
export function rulesFolder(rules: PickRulesView[], rulesId: number, folders: { id: number; look_only?: boolean }[], kind: TitleKind): number {
	const id = rules.find((r) => r.id === rulesId)?.[`${kind}_folder_id`];
	return folders.some((f) => f.id === id && !f.look_only) ? (id as number) : 0;
}

// The folder choice after other Pick rules are picked: their folder, else back to the usual one when
// the choice had come from the rules before. byRules says the choice came from the rules.
export function folderForRules(current: number, byRules: boolean, rules: PickRulesView[], rulesId: number, folders: { id: number; look_only?: boolean }[], kind: TitleKind, usual: () => number): { folderId: number; byRules: boolean } {
	const own = rulesFolder(rules, rulesId, folders, kind);
	if (own) return { folderId: own, byRules: true };
	return { folderId: byRules ? usual() : current, byRules: false };
}

// A saved default only counts while it is still on offer; otherwise use a healthy folder and that folder's own rules.
export function startChoices(defaults: TitleDefaults | null | undefined, folders: LibraryFolder[], rules: PickRulesView[], kind: TitleKind): StartChoices {
	const d = defaults?.[kind] ?? builtInDefaults[kind];
	const fs = foldersFor(folders, kind);
	const rs = rulesFor(rules, kind);
	// The default Pick rules' folder wins; else the saved folder; else the storage groups pick when one holds a folder of the kind; else a healthy folder.
	const folderId = offered(d.library_folder_id, fs) ? d.library_folder_id : grouped(fs, kind) ? autoFolder : (fs.find((f) => f.health === 'ok')?.id ?? fs[0]?.id ?? 0);
	const own = fs.find((f) => f.id === folderId)?.default_pick_rules_id;
	const rulesId = offered(d.pick_rules_id, rs) ? d.pick_rules_id : offered(own, rs) ? (own as number) : (rs[0]?.id ?? 0);
	return { folderId: rulesFolder(rs, rulesId, fs, kind) || folderId, rulesId, keep: d.keep_up_to_date, searchOnAdd: d.search_on_add };
}

// The Quality shown on Movies and TV defaults. Hands-off mode with no Library folder of the kind has no
// folder quality to follow, so that choice is left out and the set an add would use shows instead.
export function defaultsQuality(defaults: TitleDefaults, folders: LibraryFolder[], rules: PickRulesView[], kind: TitleKind, handsOff: boolean): { folderOwn: boolean; value: number } {
	const folderOwn = !handsOff || foldersFor(folders, kind).length > 0;
	return { folderOwn, value: folderOwn ? defaults[kind].pick_rules_id : startChoices(defaults, folders, rules, kind).rulesId };
}

// The second Version the saved defaults give a new title of kind, or null when they keep one only
// (or there are no 4K Pick rules to add it on). A zero folder leaves the add's own guess.
export function defaultSecond(defaults: TitleDefaults | null | undefined, folders: { id: number }[], rules: PickRulesView[], kind: TitleKind): { rulesId: number; folderId: number } | null {
	const d = defaults?.[kind];
	if (!d?.four_k) return null;
	const rs = rulesFor(rules, kind);
	const rulesId = offered(d.four_k_pick_rules_id, rs) ? d.four_k_pick_rules_id! : (rs.find((r) => r.name.toLowerCase() === '4k')?.id ?? 0);
	if (!rulesId) return null;
	return { rulesId, folderId: offered(d.four_k_library_folder_id, folders) ? d.four_k_library_folder_id! : 0 };
}

// The add dialogs remember the last Search when added choice per kind in the saved defaults.
// Gives the defaults to save, or null when nothing changed.
export function rememberSearch(defaults: TitleDefaults | null | undefined, kind: TitleKind, searchOnAdd: boolean): TitleDefaults | null {
	const d = defaults ?? builtInDefaults;
	if (d[kind].search_on_add === searchOnAdd) return null;
	return { ...d, [kind]: { ...d[kind], search_on_add: searchOnAdd } } as TitleDefaults;
}

// Keeps the promise itself so many callers share one request.
// How long the Add box waits for the saved defaults before it uses the built-in ones.
// Short: the defaults are fetched with the page, so a slow answer here means a busy server, and the box says it used the usual ones.
const loadWait = 3000;

export function defaultsLoader(get: (path: string) => Promise<TitleDefaults>): DefaultsLoader {
	let kept: Promise<TitleDefaults | null> | null = null;
	return {
		load() {
			if (!kept) {
				// A load that never answers (a stuck request on a busy server) gives up after a while, so the Add box opens on
				// the built-in choices instead of waiting forever, and the next open asks again.
				let timer: ReturnType<typeof setTimeout> | undefined;
				const late = new Promise<null>((ok) => (timer = setTimeout(() => ok(null), loadWait)));
				const p: Promise<TitleDefaults | null> = Promise.race([get('/settings/title-defaults'), late])
					.catch(() => null)
					.then((d) => {
						clearTimeout(timer);
						if (d === null && kept === p) kept = null;
						return d;
					});
				kept = p;
			}
			return kept;
		},
		forget() {
			kept = null;
		}
	};
}

// Names of the fields whose value differs from the loaded copy.
export function changedParts<T extends object>(loaded: T, now: T): (keyof T & string)[] {
	const was = loaded as Record<string, unknown>;
	const is = now as Record<string, unknown>;
	return Object.keys(is).filter((k) => JSON.stringify(was[k]) !== JSON.stringify(is[k])) as (keyof T & string)[];
}
