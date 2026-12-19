// The Explore catalog's filters: what is picked, how it sits in the address and what the server is asked.

export type CatalogSort = 'popular' | 'score' | 'newest';

export interface CatalogFilter {
	sort: CatalogSort;
	/** TMDB genre ids to show and to leave out (movie ids under All). */
	with: string[];
	without: string[];
	/** Release dates, YYYY-MM-DD, or empty. */
	from: string;
	to: string;
	/** TMDB score, 0 to 10; 0 and 10 filter nothing. */
	min: number;
	max: number;
	/** The fewest TMDB votes a title may have (0 for any), and whether to drop titles nobody has scored. */
	votes: number;
	rated: boolean;
	/** Original languages to show and to leave out (two letters). */
	lang: string[];
	nolang: string[];
	/** The country a title comes from (two letters), or empty for any. */
	origin: string;
	/** Only what is on the streaming services this person picked. */
	mine: boolean;
}

export const emptyFilter = (): CatalogFilter => ({ sort: 'popular', with: [], without: [], from: '', to: '', min: 0, max: 10, votes: 0, rated: false, lang: [], nolang: [], origin: '', mine: false });

/** The languages the panel offers. */
export const CATALOG_LANGS = ['ar', 'cs', 'da', 'de', 'el', 'en', 'es', 'fa', 'fi', 'fr', 'he', 'hi', 'hu', 'id', 'it', 'ja', 'ko', 'nl', 'no', 'pl', 'pt', 'ro', 'ru', 'sv', 'ta', 'te', 'th', 'tl', 'tr', 'uk', 'vi', 'zh'];

/** The countries of origin the panel offers: ISO 3166-1 with Kosovo. Any other
 * two-letter code still works from the address. */
export const CATALOG_COUNTRIES = [
	'AD', 'AE', 'AF', 'AG', 'AI', 'AL', 'AM', 'AO', 'AQ', 'AR', 'AS', 'AT', 'AU', 'AW', 'AX', 'AZ', 'BA', 'BB', 'BD', 'BE', 'BF', 'BG', 'BH', 'BI', 'BJ',
	'BL', 'BM', 'BN', 'BO', 'BQ', 'BR', 'BS', 'BT', 'BV', 'BW', 'BY', 'BZ', 'CA', 'CC', 'CD', 'CF', 'CG', 'CH', 'CI', 'CK', 'CL', 'CM', 'CN', 'CO', 'CR',
	'CU', 'CV', 'CW', 'CX', 'CY', 'CZ', 'DE', 'DJ', 'DK', 'DM', 'DO', 'DZ', 'EC', 'EE', 'EG', 'EH', 'ER', 'ES', 'ET', 'FI', 'FJ', 'FK', 'FM', 'FO', 'FR',
	'GA', 'GB', 'GD', 'GE', 'GF', 'GG', 'GH', 'GI', 'GL', 'GM', 'GN', 'GP', 'GQ', 'GR', 'GS', 'GT', 'GU', 'GW', 'GY', 'HK', 'HM', 'HN', 'HR', 'HT', 'HU',
	'ID', 'IE', 'IL', 'IM', 'IN', 'IO', 'IQ', 'IR', 'IS', 'IT', 'JE', 'JM', 'JO', 'JP', 'KE', 'KG', 'KH', 'KI', 'KM', 'KN', 'KP', 'KR', 'KW', 'KY', 'KZ',
	'LA', 'LB', 'LC', 'LI', 'LK', 'LR', 'LS', 'LT', 'LU', 'LV', 'LY', 'MA', 'MC', 'MD', 'ME', 'MF', 'MG', 'MH', 'MK', 'ML', 'MM', 'MN', 'MO', 'MP', 'MQ',
	'MR', 'MS', 'MT', 'MU', 'MV', 'MW', 'MX', 'MY', 'MZ', 'NA', 'NC', 'NE', 'NF', 'NG', 'NI', 'NL', 'NO', 'NP', 'NR', 'NU', 'NZ', 'OM', 'PA', 'PE', 'PF',
	'PG', 'PH', 'PK', 'PL', 'PM', 'PN', 'PR', 'PS', 'PT', 'PW', 'PY', 'QA', 'RE', 'RO', 'RS', 'RU', 'RW', 'SA', 'SB', 'SC', 'SD', 'SE', 'SG', 'SH', 'SI',
	'SJ', 'SK', 'SL', 'SM', 'SN', 'SO', 'SR', 'SS', 'ST', 'SV', 'SX', 'SY', 'SZ', 'TC', 'TD', 'TF', 'TG', 'TH', 'TJ', 'TK', 'TL', 'TM', 'TN', 'TO', 'TR',
	'TT', 'TV', 'TW', 'TZ', 'UA', 'UG', 'UM', 'US', 'UY', 'UZ', 'VA', 'VC', 'VE', 'VG', 'VI', 'VN', 'VU', 'WF', 'WS', 'XK', 'YE', 'YT', 'ZA', 'ZM', 'ZW'
];

/** The most languages one filter can ask to show (the server reads each apart). */
export const MAX_LANG = 5;
export const MAX_PICK = 10;

const KEYS = ['sort', 'with', 'without', 'from', 'to', 'min', 'max', 'votes', 'rated', 'lang', 'nolang', 'origin', 'mine'] as const;

export function parseFilter(q: Pick<URLSearchParams, 'get'>): CatalogFilter {
	const list = (k: string, ok: RegExp, cap: number) => [...new Set((q.get(k) ?? '').split(',').filter((v) => ok.test(v)))].slice(0, cap);
	const date = (k: string) => (/^\d{4}-\d{2}-\d{2}$/.test(q.get(k) ?? '') ? q.get(k)! : '');
	const score = (k: string, none: number) => (/^(10|\d(\.5)?)$/.test(q.get(k) ?? '') ? Number(q.get(k)) : none);
	const sort = q.get('sort');
	return {
		sort: sort === 'score' || sort === 'newest' ? sort : 'popular',
		with: list('with', /^\d+$/, MAX_PICK),
		without: list('without', /^\d+$/, MAX_PICK),
		from: date('from'),
		to: date('to'),
		min: score('min', 0),
		max: score('max', 10),
		votes: /^\d{1,6}$/.test(q.get('votes') ?? '') ? Number(q.get('votes')) : 0,
		rated: q.get('rated') === '1',
		lang: list('lang', /^[a-z]{2}$/, MAX_LANG),
		nolang: list('nolang', /^[a-z]{2}$/, MAX_PICK),
		origin: /^[a-z]{2}$/i.test(q.get('origin') ?? '') ? (q.get('origin') ?? '').toUpperCase() : '',
		mine: q.get('mine') === 'true'
	};
}

/** Puts the filter in the address, leaving out whatever is not picked. */
export function writeFilter(q: URLSearchParams, f: CatalogFilter) {
	const none = emptyFilter();
	for (const k of KEYS) {
		const v = k === 'rated' ? (f.rated ? '1' : '') : String(f[k]);
		if (v === '' || v === String(none[k])) q.delete(k);
		else q.set(k, v);
	}
}

/** True when anything is picked: the grid stands in for the rows. */
export function filtering(f: CatalogFilter): boolean {
	const q = new URLSearchParams();
	writeFilter(q, f);
	return q.size > 0;
}

/** GET /explore/catalog for a tab and page. */
export function catalogPath(type: string, f: CatalogFilter, page: number, services?: { ids: number[]; region: string }): string {
	const q = new URLSearchParams({ type });
	writeFilter(q, f);
	q.delete('mine');
	if (f.mine && services?.ids.length) {
		q.set('services', services.ids.join('|'));
		q.set('region', services.region);
	}
	if (page > 1) q.set('page', String(page));
	return `/explore/catalog?${q.toString()}`;
}

/** One tap on a genre or language: off, then shown, then left out, then off again. A full "shown" list goes straight to "left out". */
export function cyclePick(shown: string[], out: string[], key: string, cap = MAX_PICK): [string[], string[]] {
	const drop = (l: string[]) => l.filter((v) => v !== key);
	if (shown.includes(key)) return [drop(shown), out.length < MAX_PICK ? [...out, key] : out];
	if (out.includes(key)) return [shown, drop(out)];
	if (shown.length < cap) return [[...shown, key], out];
	return [shown, out.length < MAX_PICK ? [...out, key] : out];
}
