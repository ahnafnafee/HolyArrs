// A title page's facts in the app's language: language and country codes, and TMDB's show status.
import { appLocale, t } from '#lib/core/i18n/i18n.svelte.ts';

const named = (type: 'language' | 'region', code: string) => {
	try {
		return new Intl.DisplayNames([appLocale() ?? 'en'], { type }).of(code) ?? code;
	} catch {
		return code;
	}
};
export const langName = (code?: string) => (code ? named('language', code) : '');
export const countryName = (code: string) => named('region', code);

const statuses: Record<string, string> = {
	Returning: 'returning', Ended: 'ended', Canceled: 'canceled', 'In Production': 'inProduction', Planned: 'planned', Pilot: 'pilot'
};
/** The show's status; one HolyArrs does not know is shown as sent, and a movie's "Released" says nothing. */
export function statusWord(s?: string): string {
	if (!s || s === 'Released') return '';
	// TMDB's running show is "Returning" plus a word the app never shows.
	const k = statuses[s.startsWith('Returning ') ? 'Returning' : s];
	return k ? t(`discover.titlePage.status.${k}`) : s;
}
