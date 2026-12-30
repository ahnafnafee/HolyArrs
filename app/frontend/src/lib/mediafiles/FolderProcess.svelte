<!-- A Library folder's change after import (held back): the default audio language, and whether audio tracks outside the folder's languages are dropped. Each change is saved at once; a refused one shows what the server has. -->
<script lang="ts">
	import { api } from '#lib/core/api.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { plainMessage } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import type { LibraryFolder, ProcessRecipe } from '#lib/core/types.ts';

	let { folder, canEdit, onsaved }: { folder: LibraryFolder; canEdit: boolean; onsaved: (n: LibraryFolder) => void } = $props();
	let busy = $state(false);

	async function save(patch: ProcessRecipe, el?: HTMLInputElement) {
		busy = true;
		try {
			const n = await api.put<LibraryFolder>(`/library-folders/${folder.id}`, { process_recipe: { ...(folder.process_recipe ?? {}), ...patch } });
			onsaved(n);
			if (el && el.type !== 'checkbox') el.value = n.process_recipe?.default_audio ?? '';
		} catch (err) {
			if (el?.type === 'checkbox') el.checked = !!folder.process_recipe?.keep_audio;
			else if (el) el.value = folder.process_recipe?.default_audio ?? '';
			toasts.push(t('settings.libraryFolders.couldntSave'), 'fail', { body: plainMessage(err) });
		} finally {
			busy = false;
		}
	}
</script>

<input id="pd-{folder.id}" class="input mono" dir="ltr" value={folder.process_recipe?.default_audio ?? ''} placeholder="fr" disabled={!canEdit || busy} autocomplete="off" spellcheck="false" aria-describedby="pd-{folder.id}-hint" data-testid="pd-{folder.id}" onchange={(e) => void save({ default_audio: e.currentTarget.value.trim().toLowerCase() }, e.currentTarget)} />
<label class="only"><input type="checkbox" checked={!!folder.process_recipe?.keep_audio} disabled={!canEdit || busy || !folder.new_title_audio?.length} onchange={(e) => void save({ keep_audio: e.currentTarget.checked }, e.currentTarget)} aria-describedby="pd-{folder.id}-hint" data-testid="pk-{folder.id}" /><span>{t('settings.libraryFolders.processKeep', { label: t('settings.libraryFolders.newAudio') })}</span></label>
<p class="hint" id="pd-{folder.id}-hint">{t('settings.libraryFolders.processHint')}{#if canEdit && !folder.new_title_audio?.length}{' '}{t('settings.libraryFolders.processKeepNeeds', { label: t('settings.libraryFolders.newAudio') })}{/if}</p>

<style>
	.only { display: flex; align-items: flex-start; gap: 8px; margin-top: 8px; font: 400 14px/1.4 var(--font-ui); color: var(--text); }
	.only input { margin-top: 3px; flex: none; }
	@media (pointer: coarse) {
		.only { align-items: center; min-height: 44px; margin-top: 4px; }
		.only input { margin-top: 0; }
	}
</style>
