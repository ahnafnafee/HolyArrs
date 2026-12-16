// A person's changes to a theme, kept per theme on this device and used whenever that theme is shown. Reset to
// original drops them. Keyed like the theme pick (pickKey): a built-in or pack by its id, an own theme as mine:N, a plugin's as plugin:P:id.
import type { ThemeFile } from './theme-file.ts';

const KEY = 'holyarrs.theme-overrides';

function read(): Record<string, ThemeFile> {
	try {
		return JSON.parse(localStorage.getItem(KEY) ?? '{}') as Record<string, ThemeFile>;
	} catch {
		return {};
	}
}

export const overrides = $state<Record<string, ThemeFile>>(typeof localStorage === 'undefined' ? {} : read());

function keep() {
	try {
		localStorage.setItem(KEY, JSON.stringify($state.snapshot(overrides)));
	} catch {
		/* full or off: the change still shows until the page is reloaded */
	}
}

export function setOverride(key: string, file: ThemeFile) {
	overrides[key] = file;
	keep();
}

export function clearOverride(key: string) {
	delete overrides[key];
	keep();
}
