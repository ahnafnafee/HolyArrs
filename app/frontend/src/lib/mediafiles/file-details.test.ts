import { describe, expect, it } from 'vitest';
import { bitrateWords, fileDetails, qualityBadges } from './title-page.ts';

describe('file details', () => {
	it('badges read the HDR list from the file name', () => {
		expect(qualityBadges([{ Quality: { resolution: 2160, hdr: ['dv', 'hdr10'] } }])).toEqual(['4K', 'Dolby Vision', 'HDR']);
		expect(qualityBadges([{ Quality: { audio: 'atmos dts:x' } }])).toEqual(['Atmos', 'DTS:X']);
	});

	it('lists what the file holds', () => {
		const file = {
			Quality: { hdr: ['dv', 'hdr10plus'], audio: 'atmos' },
			MediaInfo: { video_codec: 'hevc', bitrate: 18_400_000, hdr: 'DV+HDR10', dv_profile: 8, audio_codec: 'eac3', audio_channels: '5.1', runtime_seconds: 6720 }
		};
		expect(fileDetails(file)).toEqual(['HEVC', '18 Mbps', 'Dolby Vision P8 + HDR10+', 'E-AC-3 Atmos 5.1', '1h 52m']);
		expect(fileDetails({ MediaInfo: { video_codec: 'h264', hdr: 'HDR10', audio_codec: 'dts' }, Quality: { audio: 'dts:x' } })).toEqual(['H.264', 'HDR10', 'DTS:X']);
		expect(fileDetails(null)).toEqual([]);
	});

	it('writes small bitrates in kbps', () => {
		expect(bitrateWords(850_000)).toBe('850 kbps');
		expect(bitrateWords(4_250_000)).toBe('4.3 Mbps');
	});
});
