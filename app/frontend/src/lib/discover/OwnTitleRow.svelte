<script lang="ts">
	// "Your title" row on a movie or show's Library tab: the user's own
	// title, shown everywhere, or the details source's name.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Button from '#lib/ui/Button.svelte';
	import SettingRow from '#lib/ui/SettingRow.svelte';
	import { OwnTitleField } from '#lib/mediafiles/index.ts';
	import type { TitleView } from '#lib/core/types.ts';

	let { title, busy = false, onsave }: { title: TitleView; busy?: boolean; onsave: (name: string) => Promise<void> | void } = $props();

	let open = $state(false);
	let value = $state('');
	const original = $derived(title.provider_name || title.name);

	function start() {
		value = title.custom_name ? title.name : '';
		open = true;
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		await onsave(value.trim() === original ? '' : value.trim());
		open = false;
	}
</script>

<SettingRow label={t('mediafiles.ownTitle.label')} tip={title.custom_name ? t('mediafiles.ownTitle.original', { name: original }) : undefined} tipWrap testid="own-title-row">
	<Button size="sm" disabled={busy} {busy} onclick={start}>{t('mediafiles.ownTitle.change')}</Button>
</SettingRow>
<Sheet bind:open title={t('mediafiles.ownTitle.label')} description={original} size="sm">
	<form onsubmit={save}>
		<OwnTitleField bind:value {original} />
		<div class="own-title-actions">
			<Button variant="plain" onclick={() => (open = false)}>{t('mediafiles.dialogs.cancel')}</Button>
			<Button variant="primary" type="submit" disabled={busy} {busy}>{t('mediafiles.dialogs.save')}</Button>
		</div>
	</form>
</Sheet>

<style>
	.own-title-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; margin-top: var(--s-4); }
</style>
