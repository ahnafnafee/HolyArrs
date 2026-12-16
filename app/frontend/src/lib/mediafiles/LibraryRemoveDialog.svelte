<script lang="ts">
	import Button from '#lib/ui/Button.svelte';
	import { api } from '#lib/core/api.ts';
	import { bytes } from '#lib/core/format.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { t, appLocale } from '#lib/core/i18n/i18n.svelte.ts';
	import { bulkKeptLines, type BulkRemove } from './bulk.ts';

	// Removes the selected titles at once. With "Also delete files" the server first adds up every title's own delete plan
	// (the same rules as the title page), so the confirm states the real total before anything moves.
	let {
		word,
		busy = $bindable(false),
		ondone
	}: { word: string; busy?: boolean; ondone: (r: BulkRemove | null, ids: number[], files: boolean) => void } = $props();

	let dialog = $state<HTMLDialogElement | null>(null);
	let ids = $state<number[]>([]);
	let files = $state(false);
	let neverAdd = $state(false);
	let plan = $state<BulkRemove | null>(null);
	let checking = $state(false);
	let failed = $state('');
	let run = 0;

	export function open(chosen: number[]) {
		ids = chosen;
		files = false;
		neverAdd = false;
		plan = null;
		failed = '';
		dialog?.showModal();
		void preview();
	}
	export function isOpen(): boolean {
		return !!dialog?.open;
	}

	const body = (apply: boolean) => ({ ids, delete_files: files && !session.s.handsOff, never_add: neverAdd, apply });
	async function preview() {
		const mine = ++run;
		checking = true;
		failed = '';
		try {
			const p = await api.post<BulkRemove>('/titles/delete', body(false));
			if (mine === run) plan = p;
		} catch (e) {
			if (mine === run) failed = e instanceof Error ? e.message : String(e);
		} finally {
			if (mine === run) checking = false;
		}
	}
	async function confirm() {
		busy = true;
		let out: BulkRemove | null = null;
		try {
			out = await api.post<BulkRemove>('/titles/delete', body(true));
		} catch {
			out = null;
		}
		busy = false;
		dialog?.close();
		ondone(out, ids, files);
	}

	const n = (v: number) => v.toLocaleString(appLocale());
	const toGo = $derived(plan ? plan.plans.length - plan.protected.length : 0);
	const kept = $derived(plan ? bulkKeptLines(plan.kept) : []);
	const keptTotal = $derived(kept.reduce((a, k) => a + k.n, 0));
</script>

<dialog bind:this={dialog} aria-labelledby="bulk-delete-title" class="modal" data-testid="bulk-delete">
	<h2 id="bulk-delete-title" class="h2">{t('mediafiles.dialogs.remove', { word })}</h2>
	<p class="small muted">{ids.length === 1 ? t('mediafiles.dialogs.leavesOne') : t('mediafiles.dialogs.leavesMany', { n: n(ids.length) })}</p>
	<div class="ticks">
		{#if !session.s.handsOff}
			<label class="tick"><input type="checkbox" bind:checked={files} onchange={preview} disabled={busy} data-testid="bulk-delete-files" /> <span>{t('mediafiles.bulk.alsoFiles')}<small class="muted">{t('mediafiles.bulk.alsoFilesHint')}</small></span></label>
		{/if}
		<label class="tick"><input type="checkbox" bind:checked={neverAdd} disabled={busy} data-testid="bulk-delete-never" /> <span>{t('mediafiles.bulk.neverAdd')}</span></label>
	</div>
	<div class="sum" aria-live="polite" data-testid="bulk-delete-sum">
		{#if checking && !plan}
			<p class="small muted">{t('mediafiles.bulk.checking')}</p>
		{:else if failed}
			<p class="small warn">{failed}</p>
		{:else if plan}
			{#if files && !plan.hands_off}
				{#if plan.delete_at_once}
					<p class="small warn strong" data-testid="bulk-delete-now">{t('mediafiles.bulk.goingNow', { n: n(plan.files), size: bytes(plan.bytes) })}</p>
				{:else if plan.holding_days === 0}
					<p class="small strong">{t('mediafiles.bulk.goingKeep', { n: n(plan.files), size: bytes(plan.bytes) })}</p>
				{:else}
					<p class="small strong">{t('mediafiles.bulk.goingDays', { n: n(plan.files), size: bytes(plan.bytes), days: n(plan.holding_days) })}</p>
				{/if}
				{#if plan.subtitles}<p class="small muted">{t('mediafiles.bulk.subs', { n: n(plan.subtitles) })}</p>{/if}
				{#if keptTotal}
					<p class="small muted">{t('mediafiles.bulk.kept', { n: n(keptTotal) })}</p>
					<ul class="small muted reasons">{#each kept as k (k.key)}<li>{t(k.key)}: {n(k.n)}</li>{/each}</ul>
				{/if}
			{/if}
			{#if plan.protected.length}<p class="small" data-testid="bulk-delete-protected">{t('mediafiles.bulk.protected', { names: plan.protected.join(', ') })}</p>{/if}
			{#if plan.active_downloads}<p class="small muted">{t('mediafiles.bulk.downloads', { n: n(plan.active_downloads) })}</p>{/if}
			{#if plan.failed.length}<p class="small warn">{t('mediafiles.bulk.failed', { names: plan.failed.map((f) => f.name || `#${f.title_id}`).join(', ') })}</p>{/if}
		{/if}
	</div>
	<div class="modal-actions">
		<Button onclick={() => dialog?.close()} disabled={busy}>{t('mediafiles.dialogs.cancel')}</Button>
		<Button variant="destructive" icon="trash" {busy} disabled={busy || checking || !plan || toGo === 0} onclick={confirm} data-testid="bulk-delete-confirm">{files && !session.s.handsOff ? t('mediafiles.bulk.confirmFiles', { n: n(toGo) }) : t(toGo === 1 ? 'mediafiles.dialogs.removeOne' : 'mediafiles.dialogs.removeMany', { n: n(toGo) })}</Button>
	</div>
</dialog>

<style>
	.modal { width: min(520px, calc(100vw - 32px)); max-height: calc(100dvh - 32px); overflow: auto; padding: var(--s-6); border: 0; border-radius: var(--r-modal); background: var(--surface-1); color: var(--text); box-shadow: var(--shadow-modal); }
	.modal::backdrop { background: var(--scrim); }
	.ticks { display: grid; gap: 10px; margin: 16px 0; }
	.tick { display: flex; align-items: flex-start; gap: 10px; min-height: 44px; cursor: pointer; }
	.tick input { margin-top: 3px; flex: none; }
	.tick span { display: grid; gap: 2px; }
	.tick small { font-size: 13px; }
	.sum { display: grid; gap: 6px; min-height: 22px; }
	.sum p { margin: 0; }
	.strong { font-weight: 600; }
	.warn { color: var(--fail-text); }
	.reasons { margin: 0; padding-inline-start: 18px; }
	.modal-actions { display: flex; justify-content: flex-end; flex-wrap: wrap; gap: 8px; margin-top: var(--s-6); }
</style>
