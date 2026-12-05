<!-- Points a Version at the folder its title was renamed to on disk. -->
<script lang="ts">
	import Button from '#lib/ui/Button.svelte';
	import { shortFolder } from '#lib/ui/TitleHero.svelte';
	import { api, message } from '../core/api.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { VersionView } from '../core/types.ts';

	let { titleId, onchange }: { titleId: number; onchange: () => void | Promise<void> } = $props();
	let dialog: HTMLDialogElement | undefined = $state();
	let version = $state<VersionView | null>(null);
	let folder = $state('');
	let error = $state('');
	let busy = $state(false);
	// Folders the server found that hold this Version's missing files.
	let found = $state<{ folder: string; found: number }[]>([]);
	let missing = $state(0);

	export function open(v: VersionView) {
		version = v;
		folder = '';
		error = '';
		found = [];
		missing = 0;
		dialog?.showModal();
		api.get<{ folders: { folder: string; found: number }[]; missing: number }>(`/titles/${titleId}/versions/${v.id}/relink`)
			.then((r) => {
				if (version !== v) return;
				found = r.folders ?? [];
				missing = r.missing ?? 0;
				if (!folder && found[0]?.found) folder = found[0].folder;
			})
			.catch(() => { /* typing the name still works */ });
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!version || busy) return;
		busy = true;
		error = '';
		try {
			await api.post(`/titles/${titleId}/versions/${version.id}/relink`, { folder: folder.trim() });
			dialog?.close();
			toasts.push(t('mediafiles.copy.relinked'), 'ok');
			try { await onchange(); } catch { /* saved; the page catches up on its next reload */ }
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}
</script>

<dialog bind:this={dialog} aria-labelledby="relink-title" class="modal">
	<form onsubmit={save}>
		<h2 id="relink-title" class="h2">{t('mediafiles.copy.relink')}</h2>
		<p class="small muted">{t('mediafiles.copy.relinkNote', { folder: shortFolder(version?.folder_path) })}</p>
		{#if found.length}
			<fieldset class="found">
				<legend class="small">{t('mediafiles.copy.relinkFound')}</legend>
				{#each found as f (f.folder)}
					<label class="checkline">
						<input type="radio" name="relink-found" value={f.folder} bind:group={folder} />
						<span dir="ltr" class="name">{f.folder}</span>
						{#if missing}<span class="small muted">{f.found}/{missing}</span>{/if}
					</label>
				{/each}
			</fieldset>
		{/if}
		<div class="field" style="margin-top: var(--s-5)">
			<label for="relink-folder">{t('mediafiles.copy.relinkFolder')}</label>
			<input id="relink-folder" class="input" dir="ltr" bind:value={folder} maxlength="300" required />
		</div>
		{#if error}<p class="form-error" role="alert">{error}</p>{/if}
		<div class="row modal-actions">
			<Button variant="plain" onclick={() => dialog?.close()}>{t('movies.versions.cancel')}</Button>
			<Button variant="primary" type="submit" disabled={busy || !folder.trim()} {busy}>{t('mediafiles.copy.relinkGo')}</Button>
		</div>
	</form>
</dialog>

<style>
	.found {
		border: 0;
		padding: 0;
		margin: var(--s-5) 0 0;
		display: grid;
		gap: var(--s-2);
	}
	.found .name {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.found .muted {
		margin-inline-start: auto;
		white-space: nowrap;
	}
</style>
