import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import SubtitleChips from './SubtitleChips.svelte';

describe('subtitle chips', () => {
	it('makes a chip with a note a button (tap and keyboard), and a bare one plain text', () => {
		const { body } = render(SubtitleChips, { props: { chips: [{ code: 'EN', tip: 'Inside the video' }, { code: 'FR', tip: '' }] } });
		expect(body).toMatch(/<button[^>]*title="Inside the video"[^>]*aria-expanded="false"[^>]*>EN<\/button>/);
		expect(body).toMatch(/<span class="chip[^"]*">FR<\/span>/);
		expect(body).not.toContain('role="status"');
	});
});
