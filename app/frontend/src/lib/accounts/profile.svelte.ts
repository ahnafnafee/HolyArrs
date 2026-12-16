import { cleanDisplayName, shownName } from './profile.ts';
import { api } from '#lib/core/api.ts';
import { isLocaleChoice, lang, setLang, type LocaleChoice } from '#lib/core/i18n/i18n.svelte.ts';
import { asOpensOn, type OpensOn } from '#lib/core/opens-on.ts';
import { session } from '#lib/core/session.svelte.ts';
import { rememberLanguage } from '#lib/core/i18n/language-packs.svelte.ts';

// My display name, shared by the settings side menu and the Profile card. Loaded once per visit; saving updates both at once.
export const profile = $state<{ displayName: string; loaded: boolean }>({ displayName: '', loaded: false });

let loading: Promise<void> | null = null;
export function loadProfile(): Promise<void> {
	loading ??= api
		.get<{ display_name: string; language?: string }>('/my/profile')
		.then((r) => {
			profile.displayName = r.display_name ?? '';
			profile.loaded = true;
			// A language picked on the sign-in screen is kept on the account; otherwise the account's wins over this browser's.
			if (pickedBeforeSignIn()) void api.put('/my/language', { language: lang.choice === 'auto' ? '' : lang.choice }).catch(() => {});
			else if (r.language && isLocaleChoice(r.language) && r.language !== lang.choice) void showIn(r.language);
		})
		.catch(() => {
			loading = null;
		});
	return loading;
}

export async function saveDisplayName(typed: string): Promise<string> {
	const r = await api.put<{ display_name: string }>('/my/profile', { display_name: cleanDisplayName(typed) });
	profile.displayName = r.display_name ?? '';
	profile.loaded = true;
	return profile.displayName;
}

/** Shows the app in `choice` now and keeps it on the account ('auto' clears it, so the browser decides). */
export async function saveLanguage(choice: LocaleChoice): Promise<void> {
	const was = lang.value;
	await showIn(choice);
	// Kept per person on this device: removing the language in use goes back to the one before.
	if (choice !== 'auto') rememberLanguage(was, session.s.id), rememberLanguage(choice, session.s.id);
	await api.put('/my/language', { language: choice === 'auto' ? '' : choice });
}

/** Keeps the page the app opens on, on the account, so every device opens there; answers the saved page. */
export async function saveOpensOn(p: OpensOn): Promise<OpensOn> {
	const r = await api.put<{ opens_on?: string }>('/my/opens-on', { opens_on: p });
	return asOpensOn(r.opens_on);
}

// Answers kept from before carry titles and synopses in the old language, so they are dropped.
async function showIn(choice: LocaleChoice): Promise<void> {
	await setLang(choice);
	api.forget();
}

/** Forgets the loaded profile, so the next person to sign in gets theirs. */
export function forgetProfile(): void {
	loading = null;
	profile.displayName = '';
	profile.loaded = false;
}

export { shownName };

const PICKED = 'holyarrs-lang-picked';

/** Marks a language picked before signing in, so it is saved on the account at sign-in. */
export function pickBeforeSignIn(): void {
	try {
		sessionStorage.setItem(PICKED, '1');
	} catch {
		// Without storage the pick still shows now; the account keeps its own.
	}
}

function pickedBeforeSignIn(): boolean {
	try {
		const v = sessionStorage.getItem(PICKED) === '1';
		sessionStorage.removeItem(PICKED);
		return v;
	} catch {
		return false;
	}
}
