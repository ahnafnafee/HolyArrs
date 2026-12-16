<script lang="ts">
	// "Search words" row on a movie or show's Library tab: extra words that
	// automatic search also looks for.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Button from '#lib/ui/Button.svelte';
	import type { TitleView } from '#lib/core/types.ts';

	let { title, busy = false, onsave }: { title: TitleView; busy?: boolean; onsave: (words: string[]) => Promise<void> | void } = $props();

	let open = $state(false);
	let values = $state(['', '', '']);
	const saved = $derived(title.search_words ?? []);

	function start() {
		values = [0, 1, 2].map((i) => saved[i] ?? '');
		open = true;
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		await onsave(values.map((v) => v.trim()).filter(Boolean));
		open = false;
	}
</script>

<div class="lib-row static" data-testid="search-words-row">
	<span><b>{t('mediafiles.searchWords.label')}</b>{#if saved.length}<small class="wrap" dir="auto">{saved.join(' · ')}</small>{/if}</span>
	<Button size="sm" disabled={busy} {busy} onclick={start}>{t('mediafiles.ownTitle.change')}</Button>
</div>
<Sheet bind:open title={t('mediafiles.searchWords.label')} description={title.name} size="sm">
	<form onsubmit={save}>
		<div class="field search-words">
			{#each values, i (i)}
				<input class="input" bind:value={values[i]} minlength="3" maxlength="120" autocomplete="off" dir="auto" aria-label="{t('mediafiles.searchWords.label')} {i + 1}" />
			{/each}
			<span class="hint">{t('mediafiles.searchWords.hint')}</span>
		</div>
		<div class="search-words-actions">
			<Button variant="plain" onclick={() => (open = false)}>{t('mediafiles.dialogs.cancel')}</Button>
			<Button variant="primary" type="submit" disabled={busy} {busy}>{t('mediafiles.dialogs.save')}</Button>
		</div>
	</form>
</Sheet>

<style>
	.search-words { display: flex; flex-direction: column; gap: 8px; }
	.search-words-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; margin-top: var(--s-4); }
</style>
