// Sharing a theme: a .holytheme file. Import runs the same check as every other theme, so a shared theme
// can never bring more than colours and a few choices.

import { checkTheme, type Checked, type ThemeFile } from './theme-file.ts';

/** Reads a picked theme file's text (a .holytheme file is the theme's JSON). */
export async function readShared(input: string): Promise<Checked> {
	return checkTheme(input.trim());
}

/** The theme as a pretty .json file, ready to download. */
export function themeFileText(t: ThemeFile): string {
	return JSON.stringify(t, null, '\t') + '\n';
}

/** A safe file name for a theme: its id plus .holytheme. */
export function themeFileName(t: ThemeFile): string {
	return `${t.id || 'theme'}.holytheme`;
}

/** Starts the download of a theme file in the browser. */
export function downloadTheme(t: ThemeFile) {
	const url = URL.createObjectURL(new Blob([themeFileText(t)], { type: 'application/json' }));
	const a = Object.assign(document.createElement('a'), { href: url, download: themeFileName(t) });
	document.body.append(a);
	a.click();
	a.remove();
	setTimeout(() => URL.revokeObjectURL(url), 1000);
}
