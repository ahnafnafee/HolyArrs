import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';

const src = readFileSync(new URL('./TitlePage.svelte', import.meta.url), 'utf8');
const sheet = readFileSync(new URL('./CheckReleasesSheet.svelte', import.meta.url), 'utf8');

describe('Check releases on the title page', () => {
	const menu = src.slice(src.indexOf('const checkItem'), src.indexOf('const notOwnedMenu'));
	it('sits in More with its words, not as a round icon in the hero (#456)', () => {
		expect(src).not.toContain('data-testid="hero-choose-release"');
		expect(menu).toContain("label: t('discover.titleOwned.checkReleases'), icon: 'list'");
		expect(src).toContain('items={notOwnedMenu}');
	});
	it('opens the check sheet and adds nothing until a release is picked', () => {
		const line = menu.split('\n').find((l) => l.includes("d.kind === 'movie'")) ?? '';
		expect(line).toContain('checkOpen = true');
		expect(line).not.toContain('addMovie');
	});
	it('adds with the Pick rules the check used, then sends the picked release', () => {
		expect(src).toContain("addMovie?.open(details?.movie as LookupMovie, { choose: true, rulesId })");
		expect(src).toMatch(/\/releases\/check\/\$\{pick\.checkId\}\/pick/);
	});
	it('searches only when asked and judges by the chosen Pick rules', () => {
		expect(sheet).toContain("api.post<{ job_ids: number[] }>('/releases/check'");
		expect(sheet).toContain('pick_rules_id: rulesId');
		// Opening loads nothing from the Sources: with no check yet the list is empty.
		expect(sheet).toContain('if (!id) return empty;');
		// A check started before other Pick rules were picked is not kept.
		expect(sheet).toContain('if (asked !== sheetKey) return [];');
	});
	it('keeps the Pick rules picked in the sheet', () => {
		// The open-reset must not read rulesId, or picking 4K re-runs it and puts the saved default back.
		const reset = sheet.slice(sheet.indexOf('$effect(() => {'), sheet.indexOf('let sheetKey'));
		expect(reset).toContain('untrack(');
		expect(reset.slice(0, reset.indexOf('untrack('))).not.toContain('rulesId');
	});
	it('gives shows Check releases too: add without searching, then their seasons to choose from (#934)', () => {
		const line = menu.split('\n').find((l) => l.includes("d.kind === 'show'")) ?? '';
		expect(line).toContain('addShow?.open(d.show as LookupShow, { choose: true })');
		expect(line).not.toContain('disabled');
		expect(src).toContain('onadded={(_s, t, choose) => void added(t, choose)}');
		// A show is chosen by season or episode: land on its seasons and queue no whole-show search.
		const added = src.slice(src.indexOf('async function added('), src.indexOf('function ownAdded('));
		const showLine = added.indexOf("choose && title.kind === 'show'");
		expect(showLine).toBeGreaterThan(-1);
		expect(showLine).toBeLessThan(added.lastIndexOf('/titles/${title.id}/search'));
		expect(added).toContain('?tab=library');
	});
	it('adds a show in choose mode with nothing searched and the search choice left as saved', () => {
		const dlg = readFileSync(new URL('../requests/AddShowDialog.svelte', import.meta.url), 'utf8');
		expect(dlg).toContain('search_on_add: choose || forLater ? false : searchOnAdd');
		expect(dlg).toContain("if (!choose && !forLater && !upgrade) void saveSearchChoice('show', searchOnAdd)");
		expect(dlg).toContain("choose ? t('requests.add.submitChoose')");
		expect(dlg).toContain('onadded(picked, r.title, choose)');
	});
	it('does not remount the sheet when other Pick rules are picked (#714)', () => {
		// A {#key} would close and reopen the window; a late list for an old check asks again for the current one.
		expect(sheet).not.toContain('{#key');
		expect(sheet).toContain('return id === checkId ? p : listNow();');
	});
});
