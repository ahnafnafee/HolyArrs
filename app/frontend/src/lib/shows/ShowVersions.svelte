<script lang="ts">
	import { ask } from '#lib/ui/ask.svelte.ts';
	// Card and dialog for a show's Versions: list, add, change and remove.
	import Button from '#lib/ui/Button.svelte';
	import VersionRoutingFields from '#lib/ui/VersionRoutingFields.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import TitleSection from '#lib/ui/TitleSection.svelte';
	import { shortFolder } from '#lib/ui/TitleHero.svelte';
	import VersionRows, { type VersionRow } from '#lib/ui/VersionRows.svelte';
	import { canRemove, RelinkFolder, removeCopy, removeQuestion, secondVersion, stopItems } from '../mediafiles/index.ts';
	import { api, message } from '../core/api.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { LibraryFolder, PickRulesView, TitleView, VersionView } from '../core/types.ts';

	let { title, staff, onchange }: { title: TitleView; staff: boolean; onchange: () => void | Promise<void> } = $props();

	let dialog: HTMLDialogElement | undefined = $state();
	let relinker: RelinkFolder | undefined = $state();
	let rules = $state<PickRulesView[]>([]);
	let folders = $state<LibraryFolder[]>([]);
	// null means a new Version is being added.
	let editing = $state<VersionView | null>(null);
	let vLabel = $state('4K');
	let vAudio = $state('');
	let vRules = $state(0);
	let vFolder = $state(0);
	let vKeep = $state(true);
	let vNew = $state<VersionView['new_episodes']>('follow');
	let routing: VersionRoutingFields | undefined = $state();
	let vDownloader = $state(0);
	let vCategory = $state('');
	let vError = $state('');
	let vBusy = $state(false);
	// Get new seasons into another folder (#1620): a Version in another folder that wants only the episodes no copy holds yet, then a search for them.
	let newSeasons = $state(false);

	const showFolders = $derived(folders.filter((f) => f.kind === 'show'));
	// New seasons go to a folder HolyArrs may write to, other than the ones the show's copies sit in.
	const newSeasonFolders = $derived(showFolders.filter((f) => !f.look_only && !title.versions.some((v) => v.library_folder_id === f.id)));
	// One row per Version: the closed row keeps the name and the rules, the open row every value once.
	const rows = $derived<VersionRow[]>(title.versions.map((v) => {
		const facts: [string, string][] = [
			[t('ui.versions.rules'), v.pick_rules_name],
			[t('ui.versions.audio'), v.audio_languages?.length ? v.audio_languages.join(', ') : t('ui.versions.any')],
			[t('ui.versions.folder'), v.library_folder_id === title.library_folder_id ? t('ui.versions.withTitle') : shortFolder(v.folder_path)]
		];
		if (!v.keep_up_to_date) facts.push([t('ui.versions.updates'), t('ui.versions.notKept')]);
		const menu: MenuItem[] = [{ label: t('mediafiles.copy.relink'), icon: 'folder', onselect: () => relinker?.open(v) }, ...stopItems(title.id, v, { show: true, hasFiles: true }, onchange), ...(canRemove(v) ? [{ label: t('shows.versions.remove', { label: v.label }), icon: 'trash' as const, destructive: true, onselect: () => remove(v) }] : [])];
		return {
			id: v.id,
			name: v.label,
			mainTag: v.main && v.label.trim().toLowerCase() !== t('ui.versions.main').toLowerCase() && title.versions.length > 1,
			mainSr: v.main ? t('ui.versions.mainSr') : undefined,
			chip: v.pick_rules_name,
			facts,
			more: v.folder_path ? [[t('ui.versions.fullFolder'), v.folder_path]] : [],
			menu: staff ? menu : [],
			onchange: staff ? () => void openEdit(v) : undefined
		};
	}));

	// Suggests a second Version that does not clash with an existing label.
	export async function openAdd() {
		editing = null;
		newSeasons = false;
		vError = '';
		try {
			await choices();
			const used = new Set(title.versions.map((v) => v.label.toLowerCase()));
			const sv = secondVersion(rules, showFolders, title.library_folder_id ?? 0);
			vLabel = used.has(sv.label.toLowerCase()) ? '' : sv.label;
			vRules = sv.pick_rules_id;
			vFolder = sv.library_folder_id || showFolders[0]?.id || 0;
			vKeep = true;
			vNew = 'follow';
			vAudio = '';
			await loadRouting(0, '');
		} catch (e) {
			vError = message(e);
		}
		dialog?.showModal();
	}

	export async function openNewSeasons() {
		editing = null;
		newSeasons = true;
		vError = '';
		try {
			await choices();
			const used = new Set(title.versions.map((v) => v.label.toLowerCase()));
			const label = t('shows.versions.newSeasonsLabel');
			vLabel = used.has(label.toLowerCase()) ? '' : label;
			vRules = title.versions.find((v) => v.main)?.pick_rules_id ?? rules[0]?.id ?? 0;
			vFolder = newSeasonFolders[0]?.id ?? 0;
			vKeep = true;
			vNew = 'want';
			vAudio = '';
			await loadRouting(0, '');
			if (!vFolder) vError = t('shows.versions.newSeasonsNoFolder');
		} catch (e) {
			vError = message(e);
		}
		dialog?.showModal();
	}

	async function openEdit(v: VersionView) {
		editing = v;
		newSeasons = false;
		vError = '';
		vLabel = v.label;
		vRules = v.pick_rules_id;
		vKeep = v.keep_up_to_date;
		vNew = v.new_episodes ?? 'follow';
		vAudio = v.audio_languages?.join(', ') ?? '';
		try {
			await choices();
			await loadRouting(v.downloader_id ?? 0, v.category ?? '');
		} catch (e) {
			vError = message(e);
		}
		dialog?.showModal();
	}

	async function loadRouting(downloader: number, category: string) {
		vDownloader = downloader;
		vCategory = category;
		await routing?.load();
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		vBusy = true;
		vError = '';
		const label = vLabel.trim();
		try {
			if (editing) {
				await api.put(`/titles/${title.id}/versions/${editing.id}`, { label, pick_rules_id: vRules, keep_up_to_date: vKeep, new_episodes: vNew, audio_languages: vAudio.split(/[,\s]+/).filter(Boolean), downloader_id: vDownloader, category: vCategory });
				toasts.push(t('shows.versions.saved', { label }), 'ok');
			} else {
				const v = await api.post<VersionView>(`/titles/${title.id}/versions`, { label, pick_rules_id: vRules, library_folder_id: vFolder, keep_up_to_date: vKeep, new_episodes: vNew, audio_languages: vAudio.split(/[,\s]+/).filter(Boolean), downloader_id: vDownloader, category: vCategory, ...(newSeasons ? { skip_owned: true } : {}) });
				if (newSeasons) {
					try {
						await api.post(`/titles/${title.id}/search`, { version_id: v.id });
						toasts.push(t('shows.versions.newSeasonsSearching', { name: title.name }), 'info');
					} catch (err) {
						// The Version is there and kept up to date; the nightly search finds the episodes if this one could not start.
						toasts.push(t('discover.titleLibrary.couldntStartSearch'), 'fail', { body: message(err) });
					}
				}
			}
			dialog?.close();
			await onchange();
		} catch (err) {
			vError = message(err);
		} finally {
			vBusy = false;
		}
	}

	async function remove(v: VersionView) {
		if (!(await ask(removeQuestion(t('shows.versions.stopConfirm', { label: v.label }), v, title.versions), { yes: t('ui.ask.remove'), danger: true }))) return;
		try {
			if (await removeCopy(title.id, v)) await onchange();
		} catch (e) {
			toasts.push(t('shows.versions.removeFailed'), 'fail', { body: message(e) });
		}
	}

	// Loads pick rules and folders once, on the first dialog open.
	async function choices() {
		if (!rules.length) {
			rules = (await api.get<{ pick_rules: PickRulesView[] }>('/pick-rules')).pick_rules.filter((r) => !r.kinds.length || r.kinds.includes('show'));
		}
		if (!folders.length) folders = (await api.get<{ library_folders: LibraryFolder[] }>('/library-folders')).library_folders;
	}
</script>

<!-- Staff always see it, so a single Version can still be changed; viewers only with two or more. -->
{#if staff || title.versions.length > 1}
<TitleSection id="h-show-versions" title={t('shows.versions.title')} testid="show-versions" primary>
	{#snippet head()}
		{#if staff}
			<div class="tp-head-end">
				<Menu label={t('ui.versions.options')} items={[{ label: t('shows.versions.newSeasons'), icon: 'folder', onselect: () => void openNewSeasons(), testid: 'new-seasons-folder' }]} width={260} />
				<Button icon="plus" onclick={openAdd}>{t('ui.versions.add')}</Button>
			</div>
		{/if}
	{/snippet}
	<VersionRows id="show-versions-list" rows={rows} changeLabel={(r) => t('shows.versions.changeThe', { label: r.name })} menuLabel={(r) => t('shows.versions.actionsFor', { label: r.name })} />
	{#if title.versions.length > 1}
		<p class="xs muted">{t('shows.versions.mainOnly')}</p>
	{/if}
</TitleSection>
{/if}

<RelinkFolder bind:this={relinker} titleId={title.id} {onchange} />

<dialog bind:this={dialog} aria-labelledby="show-version-title" class="modal">
	<form onsubmit={save}>
		<h2 id="show-version-title" class="h2">{editing ? t('shows.versions.changeTitle', { label: editing.label }) : newSeasons ? t('shows.versions.newSeasons') : t('shows.versions.addOf', { name: title.name })}</h2>
		{#if newSeasons}<p class="small muted">{t('shows.versions.newSeasonsIntro')}</p>{:else if !editing}<p class="small muted">{t('shows.versions.addIntro')}</p>{/if}
		<div class="field" style="margin-top: var(--s-5)">
			<label for="sv-label">{t('shows.versions.name')}</label>
			<input id="sv-label" class="input" bind:value={vLabel} maxlength="40" required />
		</div>
		<div class="field">
            <label for="sv-audio">{t('shows.versions.audioLabel')}</label>
            <input id="sv-audio" class="input" bind:value={vAudio} placeholder={t('shows.versions.audioExample')} />
            <span class="hint">{t('shows.versions.audioHint')}</span>
        </div>
        <div class="field">
            <label for="sv-rules">{t('shows.versions.rulesLabel')}</label>
			<select id="sv-rules" class="input" bind:value={vRules}>
				{#each rules as r (r.id)}<option value={r.id}>{r.name}</option>{/each}
			</select>
		</div>
		{#if !editing}
			<div class="field">
				<label for="sv-folder">{t('shows.versions.folderLabel')}</label>
				<select id="sv-folder" class="input" bind:value={vFolder}>
					{#each newSeasons ? newSeasonFolders : showFolders as f (f.id)}<option value={f.id}>{f.label || f.path} ({f.path})</option>{/each}
				</select>
				<span class="hint">{t('shows.versions.folderHint')}</span>
			</div>
		{/if}
		{#if !newSeasons}
		<label class="checkline">
			<input type="checkbox" bind:checked={vKeep} />
			<span><b>{t('shows.versions.keep')}</b><br /><span class="hint">{t('shows.versions.keepHint')}</span></span>
		</label>
		<div class="field">
			<label for="sv-new">{t('shows.versions.newEpisodes')}</label>
			<select id="sv-new" class="input" bind:value={vNew}>
				<option value="follow">{t('shows.versions.newEpisodesFollow')}</option>
				<option value="want">{t('shows.versions.newEpisodesWant')}</option>
				<option value="skip">{t('shows.versions.newEpisodesSkip')}</option>
			</select>
			<span class="hint">{t('shows.versions.newEpisodesHint')}</span>
		</div>
		{/if}
		<VersionRoutingFields bind:this={routing} id="sv" bind:downloader={vDownloader} bind:category={vCategory} />
		{#if vError}<p class="form-error" role="alert">{vError}</p>{/if}
		<div class="row modal-actions">
			<Button variant="plain" onclick={() => dialog?.close()}>{t('shows.versions.cancel')}</Button>
			<Button variant="primary" type="submit" disabled={vBusy || !vLabel.trim() || (newSeasons && !vFolder)} busy={vBusy}>{editing ? t('shows.versions.save') : newSeasons ? t('shows.versions.newSeasonsGo') : t('shows.versions.addButton')}</Button>
		</div>
	</form>
</dialog>

<style>
	/* Native dialog styled as a modal card. */
	.modal { width: min(480px, calc(100vw - 32px)); max-height: calc(100dvh - 32px); overflow: auto; padding: var(--s-6); border: 0; border-radius: var(--r-modal); background: var(--surface-1); color: var(--text); box-shadow: var(--shadow-modal); }
	.modal::backdrop { background: var(--scrim); }
	.modal-actions { justify-content: flex-end; margin-top: var(--s-6); }
</style>
