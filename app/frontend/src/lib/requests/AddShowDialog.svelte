<script lang="ts">
	import Words from '#lib/ui/Words.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Button from '#lib/ui/Button.svelte';
	import TagInput from '#lib/ui/TagInput.svelte';
	import { MetadataNotice } from '#lib/metadata/index.ts';
	import { needsFolder, secondVersion, builtInDefaults, folderForRules, rulesFolder, startChoices, defaultSecond, savedDefaults, saveSearchChoice, autoFolder, folderToSend, grouped, offersAuto, placeFromConflict, placeOf, followPlace, sendPlaced, chooseAfterConflict, PlaceNote, type PlaceView } from '../mediafiles/index.ts';
	import { detailsSources, episodeOrders, seasonChoices, seasonName, seasonWords } from '../shows/index.ts';
	import { seasonRows, selectAll } from './season-list.ts';
	import { askInfo, wantDetails } from './details.svelte.ts';
	import type { ShowSettings } from '../shows/index.ts';
	import type { TitleDefaults } from '../mediafiles/index.ts';
	import { to } from '../core/paths.ts';
	import { api, message } from '../core/api.ts';
	import { session } from '../core/session.svelte.ts';
	import type { LibraryFolder, PickRulesView, TitleView } from '../core/types.ts';
	import type { LookupShow } from '../core/types.ts';

	// The add-a-show dialog: Library folder, Pick rules, which seasons to keep up to date, new seasons, episode order and details source. It starts from the Movies and TV defaults and the show settings.

	let {
		folders,
		rules,
		defaults,
		loaded = true,
		failed = false,
		onretry,
		onadded
	}: {
		folders: LibraryFolder[];
		rules: PickRulesView[];
		defaults: ShowSettings | null;
		/** False until the Library folders and Pick rules have answered, so the sheet does not say there are none while they load. */
		loaded?: boolean;
		/** The Library folders or Pick rules did not load: the sheet says so and offers to try again. */
		failed?: boolean;
		onretry?: () => void;
		/** choose: the person picked Check releases, so nothing searches on add and they choose the releases next. */
		onadded: (show: LookupShow, title: TitleView, choose: boolean) => void;
	} = $props();

	let sheetOpen = $state(false);
	let picked = $state.raw<LookupShow | null>(null);
	// Follow puts it on my calendar (ticked by default).
	let follow = $state(true);
	let folderId = $state(0);
	// Where the storage groups would put the show: shown under the folder, and a manual group's folders to pick from.
	let place = $state<PlaceView | null>(null);
	// True while the folder is one the storage groups chose (a manual group's first), so a new answer may change it.
	let byPlace = false;
	// True while the folder is the one set on the Pick rules; a folder picked by hand then stays.
	let byRules = false;
	let byHand = false;
	let moreByRules = false;
	// Counts place questions, so only the newest answer counts.
	let asks = 0;
	let rulesId = $state(0);
	let seasons = $state('all');
	let newSeasons = $state('all');
	let order = $state('aired');
	let source = $state('tmdb');
	let keep = $state(true);
	let searchOnAdd = $state(false);
	let choose = $state(false);
	let upgrade = $state(false);
	// A second Version, such as 4K, next to the main one.
	let more = $state(false);
	// Still the saved default's second Version: the add then leaves it to the server, which also handles a 4K main copy.
	let asDefault = $state(false);
	// Tags for the show, next to its folder's tags for new titles: tagged Sources and Downloaders serve only titles that share a tag.
	let tags = $state<string[]>([]);
	let moreLabel = $state('4K');
	let moreRules = $state(0);
	let moreFolder = $state(0);
	// Pick seasons: the seasons ticked one by one.
	let chosen = $state<number[]>([]);
	let adding = $state(false);
	let error = $state('');
	// The saved defaults once they are in; the sheet shows a placeholder until then.
	let titleDefaults = $state<TitleDefaults | null>(null);
	let ready = $state(false);
	// Counts opens, so a late defaults answer only fills the newest open. `picked` is a
	// $state proxy and never equals the plain title passed in, so it cannot be compared.
	let opens = 0;
	// The saved defaults did not answer in time, so the built-in ones are picked; the sheet says so.
	let late = $state(false);

	const showFolders = $derived(folders.filter((f) => f.kind === 'show'));
	// Hands-off mode needs no Library folder: the show only goes to the Downloader.
	const noFolder = $derived(needsFolder(showFolders.length, session.s.handsOff));
	const rows = $derived(seasonRows(picked?.seasons, picked?.ask?.seasons, !!picked?.ask && picked.ask.state !== 'turned_down'));
	// Episode counts per season, from the show's details (read once, when the list opens).
	const tmdb = $derived(picked?.ids.tmdb ?? '');
	const info = $derived(tmdb ? askInfo({ kind: 'show', tmdb_id: tmdb }) : null);
	$effect(() => {
		if (seasons === 'pick' && tmdb) wantDetails({ kind: 'show', tmdb_id: tmdb });
	});
	const openRows = $derived(selectAll(rows));
	const allOn = $derived(openRows.length > 0 && openRows.every((n) => chosen.includes(n)));
	const choices = $derived([...seasonChoices.slice(0, 3), ['pick', t('requests.addShow.pickSeasons'), t('requests.addShow.pickSeasonsHelp')], ...seasonChoices.slice(3)] as [string, string, string][]);
	const showRules = $derived(rules.filter((r) => !r.kinds.length || r.kinds.includes('show')));

	/** Shows the dialog for one looked-up show. */
	export async function open(s: LookupShow, opts: { choose?: boolean; upgrade?: boolean } = {}) {
		const mine = ++opens;
		choose = !!opts.choose;
		upgrade = !!opts.upgrade;
		follow = true;
		tags = [];
		picked = s;
		error = '';
		place = null;
		byPlace = false;
		byHand = false;
		asks++;
		ready = false;
		sheetOpen = true;
		const d = await savedDefaults.load();
		if (mine !== opens || !sheetOpen) return;
		titleDefaults = d;
		late = d === null;
		const start = startChoices(titleDefaults, folders, rules, 'show');
		folderId = start.folderId;
		rulesId = start.rulesId;
		keep = start.keep;
		searchOnAdd = choose ? false : upgrade || start.searchOnAdd;
		seasons = upgrade ? 'all' : (defaults?.season_choice ?? 'all');
		newSeasons = defaults?.new_seasons ?? 'all';
		order = defaults?.episode_order ?? 'aired';
		source = s.source || defaults?.details_source || 'tmdb';
		chosen = [];
		const sv = secondVersion(showRules, showFolders, folderId);
		byRules = rulesFolder(rules, rulesId, showFolders, 'show') === folderId && folderId > 0;
		moreLabel = sv.label;
		moreRules = sv.pick_rules_id;
		moreFolder = sv.library_folder_id;
		const second = defaultSecond(titleDefaults, showFolders, rules, 'show');
		more = !!second;
		// Defaults that did not load are left to the server too.
		asDefault = !!second || titleDefaults === null;
		if (second) {
			moreRules = second.rulesId;
			moreFolder = second.folderId || rulesFolder(rules, moreRules, showFolders, 'show') || moreFolder;
		}
		moreByRules = rulesFolder(rules, moreRules, showFolders, 'show') === moreFolder && moreFolder > 0;
		ready = true;
		void loadPlace();
	}

	// Asks the storage groups where the show would go under the chosen Pick rules; a manual group starts the choice on its
	// first folder. Only the newest answer counts, and it never changes the Pick rules.
	async function loadPlace() {
		const mine = ++asks;
		if (!grouped(folders, 'show')) return;
		const p = await placeOf('show', rulesId);
		if (mine !== asks || !sheetOpen) return;
		showPlace(p);
	}

	function showPlace(p: PlaceView | null) {
		if (p) place = p;
		({ folderId, byPlace } = followPlace(p, folderId, byPlace));
	}

	function chooseFolder() {
		byPlace = false;
		byRules = false;
		byHand = true;
		chooseRules(folderId);
		void loadPlace();
	}

	// Other Pick rules: the folder set on them, unless one was picked by hand.
	function pickedRules() {
		if (!byHand) {
			({ folderId, byRules } = folderForRules(folderId, byRules, rules, rulesId, showFolders, 'show', () => startChoices(titleDefaults, folders, [], 'show').folderId));
			if (byRules) byPlace = false;
		}
		void loadPlace();
	}

	// The second Version follows the folder set on its Pick rules.
	function pickedMoreRules() {
		({ folderId: moreFolder, byRules: moreByRules } = folderForRules(moreFolder, moreByRules, rules, moreRules, showFolders, 'show', () => secondVersion([], showFolders, folderId).library_folder_id));
	}

	// Folders that answer after the sheet opened: start from the usual folder and Pick rules then.
	$effect(() => {
		if (!ready || folderId || !showFolders.length) return;
		const start = startChoices(titleDefaults, folders, rules, 'show');
		folderId = start.folderId;
		rulesId = start.rulesId;
	});

	// Another folder: the saved default Pick rules, else that folder's own, else the first offered.
	function chooseRules(fid: number) {
		const d = titleDefaults ?? builtInDefaults;
		rulesId = startChoices({ ...d, show: { ...d.show, library_folder_id: fid } }, folders, rules, 'show').rulesId;
	}

	/** Picks the id to add by: the source's own id first. */
	function idOf(s: LookupShow): string {
		for (const k of [s.source, 'tmdb', 'tvdb', 'tvmaze', 'imdb']) if (s.ids[k]) return `${k}:${s.ids[k]}`;
		return '';
	}

	function toggle(n: number, on: boolean) {
		chosen = on ? [...chosen, n].sort((a, b) => a - b) : chosen.filter((x) => x !== n);
	}

	// Add for later (#1527): into the Library with nothing kept up to date and no search, so nothing downloads until Download now.
	let later = $state(false);
	async function add(e: SubmitEvent) {
		e.preventDefault();
		const forLater = later;
		if (!picked) return;
		adding = true;
		error = '';
		const pick = seasons === 'pick';
		const id = idOf(picked);
		try {
			const r = await sendPlaced((fid) => api.post<{ title: TitleView }>('/shows', {
				id,
				follow,
				library_folder_id: folderToSend(fid),
				pick_rules_id: rulesId,
				keep_up_to_date: forLater ? false : keep,
				upgrade_over_server: upgrade,
				search_on_add: choose || forLater ? false : searchOnAdd,
				...(pick ? { season_numbers: chosen } : { seasons }),
				new_seasons: seasons === 'pilot' ? 'none' : seasons === 'future' ? 'all' : newSeasons,
				episode_order: order,
				details_source: source,
				more_versions: asDefault ? undefined : !more ? [] : [{ label: moreLabel.trim(), pick_rules_id: moreRules, library_folder_id: folderToSend(moreFolder) }],
				tags
			}), folderId, byPlace);
			if (!choose && !forLater && !upgrade) void saveSearchChoice('show', searchOnAdd);
			(sheetOpen = false);
			onadded(picked, r.title, choose);
		} catch (err) {
			// A manual storage group leaves the pick to the person: show its folders instead of an error.
			const p = placeFromConflict(err);
			if (p) {
				// The groups answered now: show their folders and let the person pick and add again.
				place = p;
				folderId = chooseAfterConflict(p, folderId);
				byPlace = false;
			} else error = message(err);
		} finally {
			later = false;
			adding = false;
		}
	}
</script>

<Sheet bind:open={sheetOpen} title={picked ? t('requests.add.title', { name: picked.name }) : t('requests.add.titleBare')}>
	<MetadataNotice />
	{#if picked && !ready}
		<div class="form-sk" aria-busy="true" aria-label={t('requests.add.loadingDefaults')}>{#each [0, 1, 2] as i (i)}<span class="sk sk-line" style="width: 30%; height: 11px"></span><span class="sk" style="height: 44px; border-radius: var(--r-btn); margin-bottom: 8px"></span>{/each}</div>
	{:else if picked}
		<form id="add-show-title" class="sheet-form" onsubmit={add}>
			{#if late}<p class="hint" role="status">{t('requests.add.defaultsLate')}</p>{/if}
			{#if showFolders.length === 0 && failed}
				<p class="notice warn failed" role="alert"><span>{t('library.import.foldersFailed')}</span><Button size="sm" onclick={() => onretry?.()}>{t('discover.titleLibrary.tryAgain')}</Button></p>
			{:else if showFolders.length === 0 && !loaded}
				<div class="form-sk" aria-busy="true" aria-label={t('requests.add.loadingDefaults')}><span class="sk sk-line" style="width: 30%; height: 11px"></span><span class="sk" style="height: 44px; border-radius: var(--r-btn); margin-bottom: 8px"></span></div>
			{:else if noFolder}
				<p class="notice warn">
					<span><Words key="requests.add.noFolder.show" links={{ a: to('/settings/library-folders') }} linkClass="ul" /></span>
				</p>
			{:else}
				{#if showFolders.length}<div class="field">
					<label for="show-folder">{t('requests.add.folder')}</label>
					<select id="show-folder" class="input" bind:value={folderId} onchange={chooseFolder}>
						{#if offersAuto(folders, 'show', place)}<option value={autoFolder}>{t('requests.add.autoFolder')}</option>{/if}
						{#each showFolders as f (f.id)}
							<option value={f.id}>{f.label || f.path} ({f.path})</option>
						{/each}
					</select>
					<PlaceNote {place} {folderId} />
				</div>{:else}<p class="hint" data-testid="hands-off-hint">{t('requests.add.handsOff')}</p>{/if}
				<div class="field">
					<label for="show-rules">{t('requests.add.rules')}</label>
					<select id="show-rules" class="input" bind:value={rulesId} onchange={pickedRules}>
						{#each showRules as r (r.id)}
							<option value={r.id}>{r.name}</option>
						{/each}
					</select>
					<span class="hint">{t('requests.add.rulesHint')}</span>
				</div>
				<div class="field">
					<label for="show-tags">{t('requests.add.tags')}</label>
					<TagInput id="show-tags" bind:value={tags} testid="show-tags" />
				</div>
				{#if upgrade}<p class="hint" data-testid="upgrade-hint">{t('requests.addShow.upgradeHint')}</p>{:else}<div class="field">
					<label for="show-seasons">{t('requests.addShow.seasons')}</label>
					<select id="show-seasons" class="input" bind:value={seasons}>
						{#each choices as [v, l] (v)}{#if v !== 'pick' || rows.length}<option value={v}>{l}</option>{/if}{/each}
					</select>
					<span class="hint">{choices.find(([v]) => v === seasons)?.[2]}</span>
				</div>{/if}
				{#if seasons === 'pick'}
					<fieldset class="seasons" data-testid="add-seasons">
						<legend class="sr-only">{t('requests.addShow.pickSeasons')}</legend>
						{#if openRows.length > 1}<button type="button" class="all" onclick={() => (chosen = allOn ? [] : openRows)}>{allOn ? t('requests.addShow.clearAll') : t('requests.addShow.selectAll')}</button>{/if}
						{#each rows as row (row.number)}
							{@const on = chosen.includes(row.number)}
							{@const n = info?.seasons.find((x) => x.number === row.number)?.episode_count ?? 0}
							<label class="row" class:on class:have={row.asked}>
								<span class="nm">{seasonName(row.number)}</span>
								{#if n}<span class="xs muted">{t(n === 1 ? 'requests.parts.episodes.one' : 'requests.parts.episodes.other', { n })}</span>{/if}
								{#if row.asked}<span class="xs muted">{t('requests.addShow.asked')}</span>{/if}
								<span class="switch"><input type="checkbox" role="switch" checked={on} disabled={row.asked} onchange={(e) => toggle(row.number, e.currentTarget.checked)} aria-label={seasonName(row.number)} /><span class="sw"></span></span>
							</label>
						{/each}
					</fieldset>
				{/if}
				{#if !upgrade}<div class="field">
					<label for="show-new">{t('requests.addShow.newSeasons')}</label>
					<select id="show-new" class="input" value={seasons === 'pilot' ? 'none' : newSeasons} onchange={(e) => newSeasons = e.currentTarget.value} disabled={seasons === 'future' || seasons === 'pilot'}>
						<option value="all">{t('requests.addShow.newKeep')}</option>
						<option value="none">{t('requests.addShow.newOff')}</option>
					</select>
					<span class="hint">{seasons === 'pilot' ? t('shows.seasonChoice.pilotHelp') : seasons === 'future' ? t('requests.addShow.futureHint') : t('requests.addShow.newHint')}</span>
				</div>
				<div class="field">
					<label for="show-order">{t('requests.addShow.order')}</label>
					<select id="show-order" class="input" bind:value={order}>
						{#each episodeOrders as [v, l] (v)}<option value={v}>{l}</option>{/each}
					</select>
					<span class="hint">{episodeOrders.find(([v]) => v === order)?.[2]}</span>
				</div>{/if}
				<div class="field">
					<label for="show-source">{t('requests.addShow.source')}</label>
					<select id="show-source" class="input" bind:value={source}>
						{#each detailsSources as [v, l] (v)}<option value={v}>{l}</option>{/each}
					</select>
					<span class="hint">{t('requests.addShow.sourceHint')}</span>
				</div>
				{#if !upgrade}<label class="checkline">
					<input type="checkbox" bind:checked={keep} />
					<span><b>{t('requests.add.keep')}</b><br /><span class="hint">{t('requests.addShow.keepHint')}</span></span>
				</label>{/if}
				{#if !choose}<label class="checkline">
					<input type="checkbox" bind:checked={searchOnAdd} />
					<span><b>{t('requests.add.search')}</b><br /><span class="hint">{t('requests.addShow.searchHint')}</span></span>
				</label>{/if}
				<label class="checkline">
					<input type="checkbox" bind:checked={more} onchange={() => (asDefault = false)} />
					<span><b>{t('requests.add.more')}</b><br /><span class="hint">{t('requests.addShow.moreHint')}</span></span>
				</label>
				{#if more}
					<fieldset class="more" onchange={() => (asDefault = false)}>
						<legend class="sr-only">{t('requests.add.moreLegend')}</legend>
						<div class="field">
							<label for="show-more-label">{t('requests.add.moreName')}</label>
							<input id="show-more-label" class="input" bind:value={moreLabel} maxlength="40" required />
						</div>
						<div class="field">
							<label for="show-more-rules">{t('requests.add.moreRules')}</label>
							<select id="show-more-rules" class="input" bind:value={moreRules} onchange={pickedMoreRules}>
								{#each showRules as r (r.id)}<option value={r.id}>{r.name}</option>{/each}
							</select>
						</div>
						{#if showFolders.length}<div class="field">
							<label for="show-more-folder">{t('requests.add.moreFolder')}</label>
							<select id="show-more-folder" class="input" bind:value={moreFolder} onchange={() => (moreByRules = false)}>
								{#if grouped(folders, 'show') && !rulesFolder(rules, moreRules, showFolders, 'show')}<option value={autoFolder}>{t('requests.add.mainFolder')}</option>{/if}
								{#each showFolders as f (f.id)}<option value={f.id}>{f.label || f.path} ({f.path})</option>{/each}
							</select>
							{#if moreFolder === folderId || moreFolder === autoFolder}<span class="hint">{t('requests.addShow.sameFolder', { label: moreLabel.trim() || '4K' })}</span>{/if}
						</div>{/if}
					</fieldset>
				{/if}
				{#if !searchOnAdd && !choose}<p class="hint" data-testid="no-show-search">{t('requests.addShow.noSearch')}</p>{/if}
			{/if}
			<label class="checkline" data-testid="follow-box">
				<input type="checkbox" bind:checked={follow} />
				<span><b>{t('requests.add.follow')}</b><br /><span class="hint">{t('requests.add.followHint')}</span></span>
			</label>
			{#if error}<p class="form-error" role="alert">{error}</p>{/if}
		</form>
	{/if}
	{#snippet footer()}
				<Button variant="plain" onclick={() => (sheetOpen = false)}>{t('requests.add.cancel')}</Button>
				{#if !choose && !upgrade}<Button variant="secondary" type="submit" form="add-show-title" data-testid="add-later" title={t('requests.add.laterHint')} disabled={noFolder || !ready} busy={adding && later} onclick={() => (later = true)}>{t('requests.add.later')}</Button>{/if}
		<Button variant="primary" type="submit" form="add-show-title" disabled={noFolder || !ready || (seasons === 'pick' && chosen.length === 0)} busy={adding}>{choose ? t('requests.add.submitChoose') : seasons !== 'pick' ? t('requests.add.submit') : chosen.length ? t('requests.add.title', { name: seasonWords(chosen) }) : t('requests.addShow.pickOne')}</Button>
	{/snippet}
</Sheet>

<style>
	.failed { flex-wrap: wrap; align-items: center; justify-content: space-between; }
	.sheet-form { display: flex; flex-direction: column; gap: 4px; }
	.form-error { margin: 8px 0 0; color: var(--fail); font: var(--t-callout); }
	.notice :global(.ul) {
		color: var(--text);
		text-decoration: underline;
	}
	.more {
		margin: var(--s-3) 0 0;
		padding: var(--s-3) 0 0 var(--s-4);
		border: 0;
		border-left: 2px solid var(--line-strong);
	}
	.hint[data-testid='no-show-search'] {
		display: block;
		margin-top: var(--s-3);
	}
	.form-sk { display: flex; flex-direction: column; gap: 8px; }
	.seasons { display: flex; flex-direction: column; gap: var(--s-2); margin: 0 0 var(--s-3); padding: 0; border: 0; max-height: 50vh; overflow-y: auto; }
	.all { align-self: flex-end; min-height: 32px; padding: 0 var(--s-3); border: 1px solid var(--line-strong); border-radius: var(--r-btn); background: transparent; color: inherit; font: var(--t-callout); cursor: pointer; }
	.row { display: flex; align-items: center; gap: var(--s-2); min-height: 44px; padding: 0 var(--s-3); border: 1px solid var(--line-strong); border-radius: var(--r-btn); cursor: pointer; }
	.row.on { border-color: color-mix(in srgb, var(--text) 35%, transparent); background: color-mix(in srgb, var(--text) 10%, transparent); }
	.row.have { cursor: default; opacity: 0.6; }
	.row .nm { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
