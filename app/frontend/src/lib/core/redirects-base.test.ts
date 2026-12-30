import { describe, expect, it, vi } from 'vitest';

// On a full page load the page's load() runs before the layout has told the app its base, so the redirects take the base from SvelteKit itself.
vi.mock('$app/paths', () => ({ resolve: (p: string) => '/holyarrs' + p }));

function target(fn: () => unknown): string {
	try {
		fn();
	} catch (e) {
		return (e as { location: string }).location;
	}
	return '';
}

// SvelteKit throws when a load reads url.hash (always in dev mode), so these URLs do too.
function hashless(href: string): URL {
	const url = new URL(href);
	Object.defineProperty(url, 'hash', {
		get() {
			throw new Error('url_hash_unavailable');
		}
	});
	return url;
}

describe('old addresses keep the URL base', () => {
	it('account keeps the base and its query', async () => {
		const { load } = await import('../../routes/account/+page.ts');
		expect(target(() => load({ url: new URL('http://x/holyarrs/account?sso=finish') }))).toBe('/holyarrs/settings/account?sso=finish');
	});
	it('account never reads the part after #', async () => {
		const { load } = await import('../../routes/account/+page.ts');
		expect(target(() => load({ url: hashless('http://x/holyarrs/account?sso=finish#trakt-me') }))).toBe('/holyarrs/settings/account?sso=finish');
	});
	it('plugins keeps the base, the page and the query without reading the part after #', async () => {
		const { load } = await import('../../routes/plugins/[...rest]/+page.ts');
		expect(target(() => load({ params: { rest: 'music-checks/review' }, url: hashless('http://x/holyarrs/plugins/music-checks/review?a=1#x') }))).toBe('/holyarrs/add-ons/music-checks/review?a=1');
		expect(target(() => load({ params: { rest: '' }, url: hashless('http://x/holyarrs/plugins#tailscale') }))).toBe('/holyarrs/add-ons');
	});
	it('people keeps the base and the search words', async () => {
		const { load } = await import('../../routes/people/+page.ts');
		expect(target(() => (load as (a: unknown) => unknown)({ url: new URL('http://x/holyarrs/people?q=ann lee') }))).toBe('/holyarrs/search?kind=people&q=ann%20lee');
	});
	it('collections keeps the base', async () => {
		const { load } = await import('../../routes/library/collections/+page.ts');
		expect(target(() => load())).toBe('/holyarrs/library?kind=movie&group=series');
	});
});
