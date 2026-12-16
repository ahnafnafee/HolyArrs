// Check files against disk: the report's shape and the calls the sheet makes.
import { api } from '../core/api.ts';

export type DiskEntry = { file_id: number; title: string; path: string };
export type DiskTitle = { id: number; name: string; files: number };
export type DiskReport = {
	folder_id: number;
	reason?: string;
	empty: boolean;
	mostly_gone: boolean;
	checked: number;
	unread: number;
	gone: DiskEntry[];
	back: DiskEntry[];
	titles: DiskTitle[];
	gone_total: number;
	back_total: number;
	titles_total: number;
	no_files: number;
};
export type DiskFixed = { missing: number; present: number; removed: number; skipped: number; not_removed: string[] };

export const checkDisk = (folderId: number) => api.get<DiskReport>(`/library-folders/${folderId}/disk-check`);

// Every fix goes through the server, which looks at each file and title again; titles leave the Library only, no file is touched.
export const fixDisk = (folderId: number, fix: { missing?: number[]; present?: number[]; remove?: number[]; mounted?: boolean }) =>
	api.post<DiskFixed>(`/library-folders/${folderId}/disk-check`, { missing: [], present: [], remove: [], ...fix });

export const matches = (r: DiskReport) => !r.reason && !r.gone_total && !r.back_total && !r.titles_total;

// The folder may be a drive or share that is not mounted.
export const atRisk = (r: DiskReport) => r.empty || r.mostly_gone;
