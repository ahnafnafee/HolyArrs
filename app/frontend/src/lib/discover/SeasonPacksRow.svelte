<script lang="ts">
	// Season packs row on a show's Library tab: the whole season, or a few
	// episodes at a time from a pack (qBittorrent only).
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { type MenuItem } from '#lib/ui/Menu.svelte';
	import SettingRow from '#lib/ui/SettingRow.svelte';
	import SettingPick from '#lib/ui/SettingPick.svelte';

	let { value = 0, busy = false, onpick }: { value?: number; busy?: boolean; onpick: (n: number) => void } = $props();

	const choices = [0, 1, 2, 3, 5];
	const words = (n: number) => (n === 1 ? t('discover.titleLibrary.packOneAtATime') : n > 0 ? t('discover.titleLibrary.packAtATime', { n }) : t('discover.titleLibrary.packWhole'));
	const menu = $derived<MenuItem[]>(choices.map((n) => ({ label: words(n), checked: value === n, onselect: () => onpick(n) })));
</script>

<SettingRow label={t('discover.titleLibrary.seasonPacks')} tip={t('discover.titleLibrary.packHint')} tipWrap testid="season-packs-row">
	<SettingPick label={t('discover.titleLibrary.seasonPacks')} text={busy ? t('discover.titleLibrary.saving') : value ? t('discover.titleLibrary.packShort', { n: value }) : t('discover.titleLibrary.packWhole')} items={menu} width={220} />
</SettingRow>
