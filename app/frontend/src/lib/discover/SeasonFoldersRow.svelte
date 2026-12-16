<script lang="ts">
	// "Season folders" row on a show's Library tab: the show's own choice,
	// with a small tree of where its episodes go. Files move only on rename.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SeasonFolderTree } from '#lib/shows/index.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import type { ShowInfo } from '#lib/core/types.ts';

	let { show, folder, busy = false, onpick }: { show: ShowInfo; folder: string; busy?: boolean; onpick: (v: '' | 'on' | 'off') => void } = $props();

	const value = $derived(show.season_folders ?? '');
	const choices = $derived([['', t('shows.page.seasonFoldersFollow')], ['on', t('shows.page.seasonFoldersOn')], ['off', t('shows.page.seasonFoldersOff')]] as const);
	const menu = $derived<MenuItem[]>(choices.map(([v, l]) => ({ label: l, checked: value === v, disabled: busy, onselect: () => { if (v !== value) onpick(v); } })));
	const on = $derived(value === 'on' || (value === '' && (show.naming_season_folders ?? true)));
</script>

<div class="lib-row static sf-row" data-testid="season-folders-row">
	<span><b>{t('shows.page.seasonFolders')}</b><small class="wrap">{t('shows.page.seasonFoldersRename')}</small><SeasonFolderTree show={folder} season={show.season_folder_name ?? ''} {on} /></span>
	<div class="lib-pick"><Menu label={t('shows.page.seasonFolders')} variant="button" items={menu} width={280}>{#snippet trigger()}<span>{busy ? t('discover.titleLibrary.saving') : (choices.find(([v]) => v === value)?.[1] ?? '')}</span><Icon name="chevronDown" size={14} />{/snippet}</Menu></div>
</div>

<style>
	.sf-row > span { min-width: 0; }
</style>
