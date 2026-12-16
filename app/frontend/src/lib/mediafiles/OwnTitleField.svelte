<script lang="ts">
	// The user's own title for a movie or show, in an edit form.
	// Empty means the details source's name.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';

	let { value = $bindable(''), original }: { value?: string; original: string } = $props();
</script>

<div class="field own-title" data-testid="own-title-field">
	<label for="e-own-title">{t('mediafiles.ownTitle.label')}</label>
	<div class="own-title-input">
		<input id="e-own-title" class="input" bind:value maxlength="200" placeholder={original} autocomplete="off" dir="auto" />
		{#if value.trim() && value.trim() !== original}<button type="button" class="own-title-reset" onclick={() => (value = '')}>{t('mediafiles.ownTitle.useOriginal')}</button>{/if}
	</div>
	<span class="hint">{t('mediafiles.ownTitle.hint')} {t('mediafiles.ownTitle.renameNote', { action: t('discover.titleLibrary.renameFiles') })}</span>
</div>

<style>
	.own-title-input { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
	.own-title-input input { flex: 1 1 200px; min-width: 0; }
	.own-title-reset { border: 0; background: none; padding: 4px 0; color: var(--accent); font: inherit; cursor: pointer; }
</style>
