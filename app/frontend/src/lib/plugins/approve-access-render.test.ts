import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import ApproveAccess from './ApproveAccess.svelte';
import type { Plugin } from './types.ts';

// The Your choices card: Add folder and Save look like the page's other buttons, and Save is red only when there is something to save or approve.
describe('Your choices card buttons', () => {
	const plugin = (over: Partial<Plugin> = {}): Plugin => ({
		id: 'whisper-subtitles', version: '1.0.0', installed: true, running: true, enabled: true,
		access: { hosts: [], actions: [], folders: [{ name: 'media', mode: 'read', required: true }, { name: 'cache', mode: 'write' }] },
		grants: { media: { path: '/data/movies' } },
		...over,
	}) as Plugin;
	const button = (body: string, testid: string) => {
		const m = new RegExp(`<button class="ui-btn ([^"]*)"[^>]*data-testid="${testid}"`).exec(body);
		expect(m, testid).not.toBeNull();
		return m![1].split(/\s+/);
	};
	const reload = async () => {};

	it('draws Add folder as a button with its icon, not as text', () => {
		const { body } = render(ApproveAccess, { props: { p: plugin(), reload } });
		const cls = button(body, 'plugin-folder-add');
		expect(cls).toContain('secondary');
		expect(cls).not.toContain('plain');
		expect(cls).toContain('md');
		expect(body).toMatch(/data-testid="plugin-folder-add">(<!--[^>]*-->)?<svg[^>]*>\s*<path d="M12 5v14M5 12h14"/);
	});

	it('draws Save as a secondary button while nothing has changed', () => {
		const cls = button(render(ApproveAccess, { props: { p: plugin(), reload } }).body, 'plugin-approve-save');
		expect(cls).toContain('secondary');
		expect(cls).not.toContain('plain');
		expect(cls).not.toContain('primary');
	});

	it('draws Save red when an update asks for more access', () => {
		const cls = button(render(ApproveAccess, { props: { p: plugin({ needs_approval: ['host:whisper:9000'] }), reload } }).body, 'plugin-approve-save');
		expect(cls).toContain('primary');
	});
});
