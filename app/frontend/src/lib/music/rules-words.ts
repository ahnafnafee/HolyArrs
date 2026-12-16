// The short word and the line for the three ready-made music sets on the artist page. Their names are fixed but their steps can be edited, so the word must still fit what the set picks (#2209).
import type { PickRulesView } from '#lib/core/types.ts';
import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { editedLine, editedName } from '#lib/downloads/index.ts';

const isLossless = (q = '') => q.startsWith('lossless');

// Keyed by the names as the server sends them; fits says whether the word still holds after an edit.
const ready: Record<string, { word: () => string; line: () => string; fits: (allowed: string[], stopsAt?: string) => boolean }> = {
	'Any music': { word: () => t('music.any'), line: () => t('music.anyQualityUpTo'), fits: (a) => a.some(isLossless) && !a.every(isLossless) },
	'Lossy 320 or V0': { word: () => t('music.lossy'), line: () => t('music.mp3320OrV0'), fits: (a) => !a.some(isLossless) },
	'Lossless first': { word: () => t('music.lossless'), line: () => t('music.flacMp3320Until'), fits: (a, stopsAt) => isLossless(stopsAt) && isLossless(a.at(-1)) }
};

type Set = Pick<PickRulesView, 'name' | 'kinds' | 'allowed' | 'stops_at' | 'steps_edited'>;

/** The set's button word: its usual one while that fits, else one for what it picks, marked as edited. */
export function setWord(r: Set): string {
	const s = ready[r.name];
	if (!s) return r.name;
	const allowed = r.allowed ?? [];
	if (!r.steps_edited || s.fits(allowed, r.stops_at)) return s.word();
	const name = !allowed.some(isLossless) ? t('music.lossy') : allowed.every(isLossless) ? t('music.lossless') : t('music.any');
	return editedName({ name, steps_edited: true });
}

/** The line under Quality for a ready-made music set. */
export const setLine = (r: Set): string => editedLine(r) ?? ready[r.name]?.line() ?? '';
