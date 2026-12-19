import { describe, expect, it } from 'vitest';
import { richMetadata } from './TitleHero.svelte';

describe('title hero age rating', () => {
	it('uses the age rating of the reader country, else the US one', async () => {
		const get = async <T,>(path: string): Promise<T> => ({ certification: 'R', ratings: path.includes('/1') ? { en: 'NC', fr: 'TP' } : {} }) as T;
		// English is never in ratings on a real answer; a stray one must still win only for English readers.
		expect((await richMetadata(get, 'movie', '1'))?.certification).toBe('NC');
		expect((await richMetadata(get, 'movie', '2'))?.certification).toBe('R');
		const odd = async <T,>(): Promise<T> => ({ certification: 'R', ratings: 'x' }) as T;
		expect((await richMetadata(odd, 'movie', '3'))?.certification).toBe('R');
	});
});
