<script lang="ts">
	import Button from '#lib/ui/Button.svelte';
	import { api } from '#lib/core/api.ts';
	import { t, appLocale } from '#lib/core/i18n/i18n.svelte.ts';
	import { relinkKey, relinkLinks, type RelinkCopy, type RelinkResult } from './bulk.ts';

	// Relinks the selected titles whose folders were renamed outside HolyArrs. A row is ticked for the person only when one
	// folder beside the old one holds every missing file and no other chosen title wants it; the rest wait for a pick.
	// Only the saved folder name changes; nothing on disk moves.
	let { busy = $bindable(false), ondone }: { busy?: boolean; ondone: (results: RelinkResult[] | null) => void } = $props();

	let dialog = $state<HTMLDialogElement | null>(null);
	let copies = $state<RelinkCopy[]>([]);
	let fine = $state(0);
	let ticked = $state<Record<string, boolean>>({});
	let chosen = $state<Record<string, string>>({});
	let checking = $state(false);
	let failed = $state('');

	export async function open(ids: number[]) {
		copies = [];
		fine = 0;
		ticked = {};
		chosen = {};
		failed = '';
		checking = true;
		dialog?.showModal();
		try {
			const r = await api.post<{ copies: RelinkCopy[]; fine: number }>('/titles/relink/suggest', { ids });
			copies = r.copies;
			fine = r.fine;
			for (const c of r.copies) {
				ticked[relinkKey(c)] = !!c.pick;
				chosen[relinkKey(c)] = c.pick || '';
			}
		} catch (e) {
			failed = e instanceof Error ? e.message : String(e);
		} finally {
			checking = false;
		}
	}

	const links = $derived(relinkLinks(copies, ticked, chosen));
	const n = (v: number) => v.toLocaleString(appLocale());
	const whyKey = { none: 'mediafiles.bulk.relinkNone', some: 'mediafiles.bulk.relinkSome', several: 'mediafiles.bulk.relinkSeveral', shared: 'mediafiles.bulk.relinkShared' } as const;

	async function apply() {
		busy = true;
		let out: RelinkResult[] | null = null;
		try {
			out = (await api.post<{ results: RelinkResult[] }>('/titles/relink', { links })).results;
		} catch {
			out = null;
		}
		busy = false;
		dialog?.close();
		ondone(out);
	}
</script>

<dialog bind:this={dialog} aria-labelledby="bulk-relink-title" class="modal" data-testid="bulk-relink">
	<h2 id="bulk-relink-title" class="h2">{t('mediafiles.bulk.relinkTitle')}</h2>
	{#if checking}
		<p class="small muted">{t('mediafiles.bulk.checking')}</p>
	{:else if failed}
		<p class="small warn">{failed}</p>
	{:else if !copies.length}
		<p class="small muted" data-testid="bulk-relink-empty">{t('mediafiles.bulk.relinkEmpty')}</p>
	{:else}
		<p class="small muted">{t('mediafiles.bulk.relinkNote')}</p>
		<ul class="rows" data-testid="bulk-relink-rows">
			{#each copies as c (relinkKey(c))}
				{@const k = relinkKey(c)}
				<li class="row">
					<label class="head">
						<input type="checkbox" bind:checked={ticked[k]} disabled={busy || !c.folders.length || !chosen[k]} data-testid="bulk-relink-tick" />
						<span class="name"><b>{c.name}</b>{#if c.label && c.label !== 'Main'}{' '}<span class="muted">· {c.label}</span>{/if}</span>
					</label>
					<p class="xs muted was" dir="ltr">{t('mediafiles.bulk.relinkWas', { n: n(c.missing), folder: c.folder })}</p>
					{#if c.folders.length}
						<select class="input" aria-label={t('mediafiles.bulk.relinkPick')} value={chosen[k]} disabled={busy} onchange={(e) => { chosen[k] = e.currentTarget.value; ticked[k] = !!e.currentTarget.value; }}>
							<option value="">{t('mediafiles.bulk.relinkPick')}</option>
							{#each c.folders as f (f.folder)}<option value={f.folder}>{f.folder} · {t('mediafiles.bulk.relinkFound', { found: n(f.found), n: n(c.missing) })}</option>{/each}
						</select>
					{/if}
					{#if c.why}<p class="xs muted">{t(whyKey[c.why])}</p>{/if}
				</li>
			{/each}
		</ul>
	{/if}
	{#if !checking && fine}<p class="xs muted fine">{t('mediafiles.bulk.relinkFine', { n: n(fine) })}</p>{/if}
	<div class="modal-actions">
		<Button onclick={() => dialog?.close()} disabled={busy}>{t('mediafiles.dialogs.cancel')}</Button>
		<Button variant="primary" icon="folder" {busy} disabled={busy || checking || !links.length} onclick={apply} data-testid="bulk-relink-confirm">{t('mediafiles.bulk.relinkGo', { n: n(links.length) })}</Button>
	</div>
</dialog>

<style>
	.modal { width: min(600px, calc(100vw - 32px)); max-height: calc(100dvh - 32px); overflow: auto; padding: var(--s-6); border: 0; border-radius: var(--r-modal); background: var(--surface-1); color: var(--text); box-shadow: var(--shadow-modal); }
	.modal::backdrop { background: var(--scrim); }
	.rows { list-style: none; margin: 16px 0 0; padding: 0; display: grid; gap: 10px; }
	.row { display: grid; gap: 6px; padding: 12px; border-radius: var(--r-card, 12px); background: var(--surface-2); }
	.head { display: flex; align-items: center; gap: 10px; min-height: 32px; cursor: pointer; }
	.head input { flex: none; }
	.name { min-width: 0; overflow-wrap: anywhere; }
	.was, .row p { margin: 0; overflow-wrap: anywhere; }
	.row select { width: 100%; }
	.warn { color: var(--fail-text); }
	.fine { margin: 12px 0 0; }
	.modal-actions { display: flex; justify-content: flex-end; flex-wrap: wrap; gap: 8px; margin-top: var(--s-6); }
</style>
