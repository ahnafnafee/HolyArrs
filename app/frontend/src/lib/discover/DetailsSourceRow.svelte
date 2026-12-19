<script lang="ts">
	// "Details from" row on a show's Library tab: which source its seasons,
	// episodes and names are read from.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { detailsSources } from '#lib/shows/index.ts';
	import { type MenuItem } from '#lib/ui/Menu.svelte';
	import SettingRow from '#lib/ui/SettingRow.svelte';
	import SettingPick from '#lib/ui/SettingPick.svelte';

	let { value = 'tmdb', busy = false, onpick }: { value?: string; busy?: boolean; onpick: (source: string) => void } = $props();

	const menu = $derived<MenuItem[]>(detailsSources.map(([v, l]) => ({ label: l, checked: value === v, disabled: busy, onselect: () => { if (v !== value) onpick(v); } })));
</script>

<SettingRow label={t('shows.page.detailsFrom')} tip={t('shows.page.filesStay')} tipWrap testid="details-source-row">
	<SettingPick label={t('shows.page.detailsFrom')} text={busy ? t('discover.titleLibrary.saving') : (detailsSources.find(([v]) => v === value)?.[1] ?? value)} items={menu} width={220} />
</SettingRow>
