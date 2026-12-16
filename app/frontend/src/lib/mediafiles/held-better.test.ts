import { describe, expect, it } from 'vitest';
import { factOf, factOfFiles } from './held-better.ts';

describe('held better copy facts', () => {
	it('words a reading as the release badges do', () => {
		const read = { resolution: 2160, source: 'web_dl', hdr: ['dv', 'hdr10'], audio: 'eac3', channels: '5.1', atmos: true, group: 'GRP' };
		expect(factOf(read, 'resolution')).toBe('4K');
		expect(factOf(read, 'source')).toBe('WEB-DL');
		expect(factOf(read, 'hdr')).toBe('Dolby Vision, HDR10');
		expect(factOf(read, 'audio')).toBe('Dolby Digital Plus 5.1 Atmos');
		expect(factOf(read, 'group')).toBe('GRP');
		expect(factOf(undefined, 'audio')).toBe('');
	});
	it('lists each value of a pack once', () => {
		const files = [720, 720, 1080].map((resolution) => ({ size: 1, points: 0, read: { resolution } }));
		expect(factOfFiles(files, 'resolution')).toBe('720p, 1080p');
	});
});
