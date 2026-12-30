import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import TidyFolders from './TidyFolders.svelte';
import { tidyReasons } from './organise.ts';

const page = readFileSync(new URL('../../routes/library/import/+page.svelte', import.meta.url), 'utf8');
const failed = [{ from: 'Heat (1995)/Heat (1995).nfo', why: 'this file belongs to a movie that is in the Library now, so it stays with it' }];

describe('Files a tidy or its undo left', () => {
	it('lists them with the reason, also when nothing else is left to tidy or undo', () => {
		const { body } = render(TidyFolders, { props: { folderId: 7, failed } });
		expect(body).toContain('data-testid="tidy-failed"');
		expect(body).toContain('Heat (1995)/Heat (1995).nfo');
		expect(body).toContain('so it stays with it');
	});
	it('come under each reason once, and a long list starts folded', () => {
		const [stays, gone] = [failed[0].why, 'this file is no longer where the tidy put it, so there is nothing to put back'];
		const more = [...failed, { from: 'Ronin (1998)/Ronin (1998).mkv', why: gone }, { from: 'Heat (1995)/Heat (1995).en.srt', why: stays }];
		expect(tidyReasons(more)).toEqual([
			{ why: stays, files: [more[0].from, more[2].from] },
			{ why: gone, files: [more[1].from] }
		]);
		const { body } = render(TidyFolders, { props: { folderId: 7, failed: more } });
		expect(body.split(stays).length).toBe(2);
		expect(body).toMatch(/<details[^>]* open/);
		const many = Array.from({ length: 6 }, (_, i) => ({ from: `Movie ${i}/Movie ${i}.mkv`, why: stays }));
		expect(render(TidyFolders, { props: { folderId: 7, failed: many } }).body).not.toMatch(/<details[^>]* open/);
	});
	it('shows no notice with nothing to say', () => {
		expect(render(TidyFolders, { props: { folderId: 7 } }).body).not.toContain('data-testid="tidy-notice"');
	});
	it('are kept by the page through the scan that follows, and cleared by any other scan', () => {
		expect(page).toMatch(/<TidyFolders [^\n]*bind:failed=\{tidyFailed\} bind:busy=\{tidying\} onDone=\{rescanTidied\} \/>/);
		expect(page).toContain('if (!folderId || tidying) return;');
		expect(page).toContain("void scan('', true);");
		expect(page).toContain('if (!tidied) tidyFailed = [];');
	});
});
