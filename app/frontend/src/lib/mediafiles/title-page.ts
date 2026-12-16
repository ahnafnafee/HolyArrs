// Title page helpers: breadcrumb, quality badges, similar titles and slot status.
import type { StatusKind } from '#lib/ui/StatusPill.svelte';
import type { SlotView, TitleView } from '../core/types.ts';
import { t } from '../core/i18n/i18n.svelte.ts';
import { duration, localDecimal } from '../core/format.ts';

type FileLike = { Quality?: Record<string, unknown> | null; MediaInfo?: Record<string, unknown> | null } | null | undefined;
type Similar = Pick<TitleView, 'id' | 'kind' | 'name' | 'year' | 'original_language'> & { genres?: string[]; people?: string[] };

// A file name's HDR is a list (["dv","hdr10"]); the header's is one word ("DV+HDR10").
const text = (v: unknown) => (Array.isArray(v) ? v.join(' ') : typeof v === 'string' ? v : '').toLowerCase();

const videoWords: Record<string, string> = { hevc: 'HEVC', h264: 'H.264', av1: 'AV1', vp9: 'VP9', mpeg2: 'MPEG-2', vc1: 'VC-1', xvid: 'XviD' };
const audioWords: Record<string, string> = { truehd: 'TrueHD', eac3: 'E-AC-3', ac3: 'AC-3', dts: 'DTS', aac: 'AAC', flac: 'FLAC', opus: 'Opus', vorbis: 'Vorbis', mp3: 'MP3', mp2: 'MP2', pcm: 'PCM' };

export const bitrateWords = (bps: number): string => (bps >= 1e6 ? `${localDecimal((bps / 1e6).toFixed(bps < 1e7 ? 1 : 0))} Mbps` : `${Math.round(bps / 1000)} kbps`);

// What the file itself holds: video codec, average bitrate, HDR format, audio and channels, runtime.
export function fileDetails(f: FileLike): string[] {
	const q = f?.Quality ?? {};
	const m = f?.MediaInfo ?? {};
	const video = text(m.video_codec);
	const hdr = `${text(m.hdr)} ${text(q.hdr)}`;
	const profile = Number(m.dv_profile ?? 0);
	const range = [
		/\bdv\b|dovi|dolby ?vision/.test(hdr) ? `Dolby Vision${profile ? ` P${profile}` : ''}` : '',
		/hdr10plus|hdr10\+/.test(hdr) ? 'HDR10+' : /hdr10(?!plus|\+)/.test(hdr) ? 'HDR10' : '',
		/\bhlg\b/.test(hdr) ? 'HLG' : ''
	];
	const codec = text(m.audio_codec);
	const extra = text(q.audio);
	const dtsx = extra.includes('dts:x');
	const audio = [dtsx ? 'DTS:X' : (audioWords[codec] ?? codec.toUpperCase()), extra.includes('atmos') ? 'Atmos' : '', text(m.audio_channels)];
	const bitrate = Number(m.bitrate ?? 0);
	const runtime = Number(m.runtime_seconds ?? 0);
	return [
		videoWords[video] ?? video.toUpperCase(),
		bitrate > 0 ? bitrateWords(bitrate) : '',
		range.filter(Boolean).join(' + '),
		audio.filter(Boolean).join(' '),
		runtime > 0 ? duration(runtime) : ''
	].filter(Boolean);
}

export const artName = (id: number) => `title-art-${id}`;

export function crumbFor(kind: string): { label: string; path: string } {
	if (kind === 'show') return { label: t('mediafiles.kinds.show'), path: '/library?kind=show' };
	if (kind === 'artist') return { label: t('mediafiles.kinds.artist'), path: '/library?kind=artist' };
	return { label: t('mediafiles.kinds.movie'), path: '/library?kind=movie' };
}

// Badges come from file quality and media info; 4K hides HD, and Dolby Vision is not also counted as HDR.
export function qualityBadges(files: FileLike[]): string[] {
	const out = new Set<string>();
	for (const f of files) {
		if (!f) continue;
		const q = f.Quality ?? {};
		const m = f.MediaInfo ?? {};
		const res = Number(q.resolution ?? 0);
		if (res >= 2160) out.add('4K');
		else if (res >= 1080) out.add('HD');
		const hdr = `${text(q.hdr)} ${text(m.hdr)} ${text(m.video_dynamic_range)} ${text(m.hdr_format)}`;
		if (/dolby ?vision|\bdv\b|dovi/.test(hdr)) out.add('Dolby Vision');
		if (/hdr|hlg|pq/.test(hdr.replace(/dolby ?vision|dovi/g, ''))) out.add('HDR');
		const audio = `${text(q.audio)} ${text(m.audio_codec)} ${text(m.audio_format)}`;
		if (/atmos/.test(audio)) out.add('Atmos');
		if (/dts[:_-]x/.test(audio)) out.add('DTS:X');
		const subs = m.subtitle_languages ?? m.subtitles;
		if (Array.isArray(subs) && subs.length) out.add('CC');
	}
	const order = ['4K', 'HD', 'Dolby Vision', 'HDR', 'Atmos', 'DTS:X', 'CC'];
	const list = order.filter((b) => out.has(b));
	return list.includes('4K') ? list.filter((b) => b !== 'HD') : list;
}

// Scores shared genres (3), shared people (2), same language (1) and a year within 5 (1).
export function similarTitles<T extends Similar>(current: Similar, all: T[], limit = 12): T[] {
	const g = new Set(current.genres ?? []);
	const p = new Set(current.people ?? []);
	const scored: { t: T; score: number }[] = [];
	for (const t of all) {
		if (t.id === current.id || t.kind !== current.kind) continue;
		let score = 0;
		for (const x of t.genres ?? []) if (g.has(x)) score += 3;
		for (const x of t.people ?? []) if (p.has(x)) score += 2;
		if (current.original_language && t.original_language === current.original_language) score += 1;
		if (current.year && t.year && Math.abs(current.year - t.year) <= 5) score += 1;
		if (score > 0) scored.push({ t, score });
	}
	scored.sort((a, b) => b.score - a.score || (b.t.year ?? 0) - (a.t.year ?? 0) || a.t.name.localeCompare(b.t.name));
	return scored.slice(0, limit).map((s) => s.t);
}

// Folds the many slot states into the few the status pill can show.
export function slotKind(state: string | undefined): StatusKind {
	switch (state) {
		case 'in_library':
		case 'better_wanted':
		case 'no_hardlink':
			return 'in_library';
		case 'downloading':
		case 'importing':
			return 'downloading';
		case 'failed':
			return 'failed';
		case 'not_out_yet':
			return 'coming_soon';
		default:
			return 'missing';
	}
}
