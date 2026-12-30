// Language packs: the Languages tab lists every language, English built in, installed packs first.
import { LOCALES } from '#lib/core/i18n/i18n.svelte.ts';
import type { LanguageRow } from '#lib/core/i18n/language-packs.svelte.ts';

const rank = (r: LanguageRow) => (r.state === 'built_in' ? 0 : r.state === 'installed' ? 1 : 2);
const at = (code: string) => LOCALES.findIndex((l) => l.code === code);

export function sortLanguageRows(rows: LanguageRow[]): LanguageRow[] {
	return [...rows].sort((a, b) => rank(a) - rank(b) || at(a.code) - at(b.code));
}

export function ownName(code: string): string {
	return LOCALES.find((l) => l.code === code)?.name ?? code;
}

export function englishName(code: string): string {
	try {
		const [a, b] = code.split('-');
		return new Intl.DisplayNames(['en'], { type: 'language' }).of(b ? `${a}-${b.toUpperCase()}` : a) ?? code;
	} catch {
		return code;
	}
}

/** A language's name in the language on screen (English when the browser doesn't know it). */
export function nameIn(code: string, locale: string): string {
	try {
		const [a, b] = code.split('-');
		const tag = b ? `${a}-${b.toUpperCase()}` : a;
		const name = new Intl.DisplayNames([locale, 'en'], { type: 'language' }).of(tag) ?? englishName(code);
		// Many languages write these in lower case inside a sentence; a list starts each with a capital. Georgian has none.
		return locale === 'ka' ? name : name.replace(/^\p{Ll}/u, (c) => c.toLocaleUpperCase(locale));
	} catch {
		return englishName(code);
	}
}

export { installedCodes } from '#lib/core/i18n/language-packs.svelte.ts';

/** Whether a language matches the search text: its own name, English name or code. */
export function matchLanguage(code: string, term: string): boolean {
	const q = term.trim().toLocaleLowerCase();
	if (!q) return true;
	return [ownName(code), englishName(code), code, code === 'ckb' ? 'Sorani' : ''].some((s) => s.toLocaleLowerCase().includes(q));
}

/** The Install or Remove button in a language's card, to take focus back after the card changes. */
export function languageAction(root: ParentNode, code: string): HTMLElement | null {
	return root.querySelector<HTMLElement>(`[data-testid="language-row"][data-id="${code.replace(/[^a-z0-9-]/gi, "")}"] .st button`);
}

export { languageHistory, rememberLanguage } from '#lib/core/i18n/language-packs.svelte.ts';

/** The language to switch to when `removed` goes: the newest earlier one still installed, else English. */
export function languageAfterRemove(history: string[], removed: string, installed: string[]): string {
	return history.find((c) => c !== removed && installed.includes(c)) ?? 'en';
}
