export type PartId = 'metadata' | 'explore' | 'artwork' | 'history' | 'backups' | 'library';

export type StoragePart = {
	id: PartId;
	bytes: number;
	items: number;
	clearable: boolean;
	limit?: number;
	days_kept?: number;
	detail?: { kind: string; items: number; bytes: number }[];
};

export type StorageReport = {
	parts: StoragePart[];
	total: number;
	disk_free: number;
	reclaimable: number;
	artwork_gb: number;
	artwork_gb_choices: number[];
	metadata_mb: number;
	metadata_mb_choices: number[];
	history_routine_days: number;
	history_other_days: number;
};
