import { createRawSnippet } from 'svelte';
import { render } from 'svelte/server';
import { expect, it, vi } from 'vitest';

vi.mock('$app/state', () => ({ page: { url: new URL('http://x/add-ons') } }));
import PluginInfo from './PluginInfo.svelte';
import type { Plugin } from './types.ts';

const actions = createRawSnippet(() => ({ render: () => '<span></span>' }));
/** Who the plugin's window names as its maker. */
function devs(p: Partial<Plugin>): string {
	const body = render(PluginInfo, { props: { p: { id: 'x', version: '1.0.0', installed: false, running: false, enabled: false, ...p } as Plugin, actions, onclose: () => {} } }).body;
	const at = body.indexOf('data-testid="plugin-devs"');
	expect(at).toBeGreaterThan(0);
	return body.slice(at, body.indexOf('</div>', at));
}

// A plugin whose details could not be loaded has no author; it is not ours because of that (#3168).
it('names no maker when the author is not known', () => {
	expect(devs({})).not.toMatch(/HolyArrs|mark-color|<a /);
});

it('still names the maker when known, ours with our logo', () => {
	expect(devs({ author: 'HolyArrs' })).toContain('mark-color.svg');
	const other = devs({ author: 'Jane Doe' });
	expect(other).toContain('Jane Doe');
	expect(other).not.toContain('mark-color');
});
