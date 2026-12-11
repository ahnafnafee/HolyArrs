<script lang="ts">
	import Button from '#lib/ui/Button.svelte';
	import TagInput from '#lib/ui/TagInput.svelte';
	import { forgetTags, retag, sameTags } from '#lib/ui/tags.ts';
	import { api } from '#lib/core/api.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';

	// Adds tags to the selected titles, takes them off, or sets them, at once. Add and remove keep each title's other tags,
	// and a title the change leaves as it was is not saved. Tagged Sources and Downloaders serve only titles that share a tag.
	type Mode = 'add' | 'remove' | 'replace';
	const word = { add: 'mediafiles.select.addTags', remove: 'mediafiles.select.removeTags', replace: 'mediafiles.select.replaceTags' } as const;
	let {
		titles,
		busy = $bindable(false),
		ondone
	}: { titles: { id: number; tags?: string[] }[]; busy?: boolean; ondone: (mode: Mode, failed: number, total: number) => void } = $props();

	let dialog = $state<HTMLDialogElement | null>(null);
	let mode = $state<Mode>('add');
	let chosen = $state<string[]>([]);

	export function open(m: Mode) {
		mode = m;
		chosen = [];
		dialog?.showModal();
	}

	async function apply(e: SubmitEvent) {
		e.preventDefault();
		// Replace with an empty box takes every tag off.
		if (!chosen.length && mode !== 'replace') return;
		busy = true;
		let failed = 0;
		api.forget();
		for (const ti of titles) {
			try {
				// The title's tags as saved now, not as the list last loaded them.
				const was = (await api.get<{ tags?: string[] }>(`/titles/${ti.id}`)).tags ?? ti.tags ?? [];
				const next = retag(was, chosen, mode);
				if (sameTags(was, next)) continue;
				await api.put(`/titles/${ti.id}`, { tags: next });
			} catch {
				failed++;
			}
		}
		busy = false;
		forgetTags();
		dialog?.close();
		ondone(mode, failed, titles.length);
	}
</script>

<dialog bind:this={dialog} aria-labelledby="bulk-tags-title" class="modal" data-testid="bulk-tags">
	<form method="dialog" onsubmit={apply}>
		<h2 id="bulk-tags-title" class="h2">{t(word[mode])}</h2>
		<p class="small muted count">{t('mediafiles.select.count', { n: titles.length })}</p>
		<label class="small muted" for="bulk-tags-input">{t('mediafiles.select.tags')}</label>
		<div class="box"><TagInput id="bulk-tags-input" bind:value={chosen} testid="bulk-tags-box" /></div>
		{#if mode === 'replace'}<p class="small muted hint" data-testid="bulk-tags-hint">{t('mediafiles.select.replaceHint')}</p>{/if}
		<div class="modal-actions">
			<Button onclick={() => dialog?.close()} disabled={busy}>{t('mediafiles.dialogs.cancel')}</Button>
			<Button variant="primary" type="submit" {busy} disabled={busy || (!chosen.length && mode !== 'replace')} data-testid="bulk-tags-confirm">{t(word[mode])}</Button>
		</div>
	</form>
</dialog>

<style>
	.modal { width: min(480px, calc(100vw - 32px)); max-height: calc(100dvh - 32px); overflow: auto; padding: var(--s-6); border: 0; border-radius: var(--r-modal); background: var(--surface-1); color: var(--text); box-shadow: var(--shadow-modal); }
	.modal::backdrop { background: var(--scrim); }
	.count { margin: 4px 0 16px; }
	.box { margin-top: 6px; }
	.hint { margin: 8px 0 0; }
	.modal-actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: var(--s-6); }
</style>
