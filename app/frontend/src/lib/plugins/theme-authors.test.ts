import { render } from 'svelte/server';
import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('$app/state', () => ({ page: { url: new URL('http://x/add-ons/themes') } }));

// Add-ons > Themes says who made a theme before it is installed, and never puts our name or logo on somebody else's (#3059).
describe('who made a theme', () => {
	afterEach(() => vi.unstubAllGlobals());

	const LOGO = '/brand/mark-color.svg';
	const colours = { bg: '#000000', text: '#ffffff' };

	/** The page drawn from the last answer kept on this device; gives one theme's row. */
	async function rows(packs: object[], installed: object[] = []) {
		const store = new Map([['holyarrs.theme-packs', JSON.stringify({ list: { packs }, packs: installed })]]);
		vi.stubGlobal('localStorage', { getItem: (k: string) => store.get(k) ?? null, setItem: () => {}, removeItem: () => {} });
		const ThemeHub = (await import('./ThemeHub.svelte')).default;
		const { body } = render(ThemeHub);
		return (id: string) => {
			const row = body.split('data-testid="theme-row"').find((r) => r.startsWith(` data-id="pack-${id}"`));
			expect(row, id).toBeTruthy();
			return row!;
		};
	}
	const listed = (id: string, more: object = {}) => ({ id, name: id, state: 'available', version: '1.0.0', ...more });

	it('shows no name and no logo when the author is not known', async () => {
		const row = (await rows([listed('mocha')]))('mocha');
		expect(row).not.toContain(LOGO);
		expect(row).not.toContain('class="bn');
	}, 60_000);

	it('shows the author and description from the list, without looking up a picture for the name', async () => {
		const row = (await rows([listed('mocha', { author: 'Stanley', description: 'Soft pastels.' })]))('mocha');
		expect(row).toContain('Stanley');
		expect(row).toContain('Soft pastels.');
		expect(row).not.toContain(LOGO);
		expect(row).not.toContain('/avatars/');
	});

	it('keeps our name and logo on our own themes from the list', async () => {
		const row = (await rows([listed('christmas')]))('christmas');
		expect(row).toContain(LOGO);
		expect(row).toContain('>HolyArrs<');
	});

	it.each(['HolyArrs', ' holy-arrs ', 'HolyArrs Team', '\uff28olyArrs'])('gives no name to a theme that calls its author %j', async (author) => {
		const row = (await rows([listed('mocha', { author })]))('mocha');
		expect(row).not.toContain(LOGO);
		expect(row).not.toContain('class="bn');
	});

	it('does not call a file added by hand ours because of its id', async () => {
		const theme = { format: 1, id: 'ocean', name: 'Ocean', author: 'HolyArrs', version: '1.0.0', light: colours, dark: colours };
		const row = (await rows([listed('ocean', { state: 'installed', installed: '1.0.0', source: 'unsigned' })], [{ id: 'ocean', version: '1.0.0', source: 'unsigned', asset_base: '', assets: [], theme }]))('ocean');
		expect(row).not.toContain(LOGO);
		expect(row).toContain('Added by hand.');
	});
});
