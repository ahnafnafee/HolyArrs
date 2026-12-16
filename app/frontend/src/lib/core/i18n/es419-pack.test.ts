import { afterEach, describe, expect, it, vi } from 'vitest';
import { lang, langPack, setLang } from './i18n.svelte.ts';

describe('es-419 before its pack is installed', () => {
	afterEach(() => vi.unstubAllGlobals());

	it('shows the Spanish pack and still asks for its own', async () => {
		vi.stubGlobal('localStorage', { getItem: () => null, setItem: () => {}, removeItem: () => {} });
		vi.stubGlobal(
			'fetch',
			vi.fn(async (url: string) =>
				url.includes('/languages/es/')
					? new Response(JSON.stringify({ fit: '', keys: ['movies.versions.editionInvalid'], values: ['en español'] }))
					: new Response('{}', { status: 404 })
			)
		);
		await setLang('es-419');
		expect(lang.value).toBe('es-419');
		expect(lang.words['movies.versions.editionInvalid']).toBe('en español');
		expect(langPack.missing).toBe('es-419');
		await setLang('eu');
		expect(lang.value).toBe('en');
		expect(langPack.missing).toBe('eu');
	});
});
