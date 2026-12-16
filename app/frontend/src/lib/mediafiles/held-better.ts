// The comparison of a held Release with the files it would replace.
import type { ReleaseRead, ReleaseView } from '../core/types.ts';
import { languageName } from './copies.ts';
import { readTags, resolutionWord } from './releases.ts';

export interface HeldFile {
	size: number;
	step?: string;
	points: number;
	read?: ReleaseRead;
}

export interface HeldBetter {
	release: ReleaseView;
	/** Absent when the Release waits for several Slots: choosing it then fills all of them. */
	slot_id?: number;
	slot_ids: number[];
	version?: string;
	episode?: string;
	files: HeldFile[];
}

const audioWords: Record<string, string> = { ac3: 'Dolby Digital', eac3: 'Dolby Digital Plus', truehd: 'TrueHD', dts: 'DTS', dts_hd_ma: 'DTS-HD MA', dts_hd_hra: 'DTS-HD HRA', dts_x: 'DTS:X', dts_es: 'DTS-ES', aac: 'AAC', flac: 'FLAC', opus: 'Opus', mp3: 'MP3', lpcm: 'LPCM' };

export type Fact = 'resolution' | 'source' | 'hdr' | 'audio' | 'languages' | 'group';
export const facts: Fact[] = ['resolution', 'source', 'hdr', 'audio', 'languages', 'group'];

/** One fact of a reading in the words the release badges use; "" when the name says nothing. */
export function factOf(read: ReleaseRead | undefined, fact: Fact): string {
	if (!read) return '';
	switch (fact) {
		case 'resolution':
			return read.resolution ? resolutionWord(read.resolution) : '';
		case 'source':
			return readTags({ read: { source: read.source } })[0] ?? '';
		case 'hdr':
			return readTags({ read: { hdr: read.hdr } }).join(', ');
		case 'audio':
			return [read.audio && (audioWords[read.audio] ?? read.audio.toUpperCase()), read.channels, read.atmos ? 'Atmos' : ''].filter(Boolean).join(' ');
		case 'languages':
			return (read.languages ?? []).map(languageName).join(', ');
		case 'group':
			return read.group ?? '';
	}
}

/** The same fact over several files (a season pack), each value once. */
export function factOfFiles(files: HeldFile[], fact: Fact): string {
	return distinct(files.map((f) => factOf(f.read, fact)));
}

export const distinct = (values: string[]): string => [...new Set(values.filter(Boolean))].join(', ');
