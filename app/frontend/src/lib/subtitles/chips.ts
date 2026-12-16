// The subtitle languages on a copy's details, each with where it comes from
// (inside the video or a file beside it) and its kind, for the chip's tooltip.
import { sourceLabel, type SubtitleRow } from './api.ts';
import { t } from '#lib/core/i18n/i18n.svelte.ts';

type Source = Pick<SubtitleRow, 'language' | 'place' | 'origin' | 'site' | 'codec' | 'forced' | 'hearing_impaired'>;

const list = (v: unknown): string[] => (Array.isArray(v) ? v : typeof v === 'string' && v ? v.split(/[\/,]/) : []).map((s) => String(s).trim().toLowerCase()).filter(Boolean);

export function subtitleChips(media: Record<string, unknown> | null | undefined): { code: string; tip: string }[] {
	const m = media ?? {};
	const sources = (Array.isArray(m.subtitle_sources) ? m.subtitle_sources : []).filter((s): s is Source => !!s && typeof s === 'object' && typeof (s as Source).language === 'string');
	const langs = [...new Set([...list(m.subtitle_languages), ...list(m.subtitles), ...sources.map((s) => s.language.toLowerCase())])];
	return langs.map((l) => ({
		code: l.toUpperCase(),
		tip: sources
			.filter((s) => s.language.toLowerCase() === l)
			.map((s) => [sourceLabel(s), s.forced ? t('subtitles.kind.forced') : '', s.hearing_impaired ? t('subtitles.kind.hi') : ''].filter(Boolean).join(' · '))
			.join('\n')
	}));
}
