<script lang="ts">
	// "Details from" row on a show's Library tab: which source its seasons,
	// episodes and names are read from.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { detailsSources } from '#lib/shows/index.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';

	let { value = 'tmdb', busy = false, onpick }: { value?: string; busy?: boolean; onpick: (source: string) => void } = $props();

	const menu = $derived<MenuItem[]>(detailsSources.map(([v, l]) => ({ label: l, checked: value === v, disabled: busy, onselect: () => { if (v !== value) onpick(v); } })));
</script>

<div class="lib-row static" data-testid="details-source-row">
	<span><b>{t('shows.page.detailsFrom')}</b><small class="wrap">{t('shows.page.filesStay')}</small></span>
	<div class="lib-pick"><Menu label={t('shows.page.detailsFrom')} variant="button" items={menu} width={220}>{#snippet trigger()}<span>{busy ? t('discover.titleLibrary.saving') : (detailsSources.find(([v]) => v === value)?.[1] ?? value)}</span><Icon name="chevronDown" size={14} />{/snippet}</Menu></div>
</div>
