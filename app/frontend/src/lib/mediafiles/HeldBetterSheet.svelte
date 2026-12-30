<script lang="ts">
	// Sheet that puts the file in the Library beside the held Release that would replace it.
	import Sheet from '#lib/ui/Sheet.svelte';
	import ReleaseTags from './ReleaseTags.svelte';
	import { api, message, ApiError } from '#lib/core/api.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { bytes } from '#lib/core/format.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import type { Choice, Reason } from '#lib/core/types.ts';
	import { chosenToast } from './chosen-toast.ts';
	import { withForced } from './releases.ts';
	import { distinct, factOf, factOfFiles, facts, type HeldBetter } from './held-better.ts';

	let { open = $bindable(false), name, held, stepLabel, onchosen }: { open?: boolean; name: string; held: HeldBetter[]; stepLabel: (q: string) => string; onchosen?: () => void } = $props();

	let busyId = $state(0);
	// A Release the rules now refuse needs a second click, as in Choose a release.
	let confirmId = $state(0);
	let forced = $state<Reason[]>([]);
	const only = $derived(held.length === 1 ? held[0] : null);

	$effect(() => {
		if (!open) confirmId = 0;
		else if (!held.length) open = false;
	});

	async function replace(h: HeldBetter) {
		const id = h.release.id;
		busyId = id;
		try {
			const ch = await api.post<Choice>(`/releases/${id}/choose`, { force: confirmId === id, ...(h.slot_id ? { slot_id: h.slot_id } : { slot_ids: h.slot_ids }) });
			chosenToast(ch);
			open = false;
			onchosen?.();
		} catch (e) {
			if (e instanceof ApiError && e.status === 409 && e.body.needs_force) {
				confirmId = id;
				forced = withForced([], e.body.reasons);
			}
			else toasts.push(t('mediafiles.releaseSheet.sendFailed'), 'fail', { body: message(e) });
		} finally {
			busyId = 0;
		}
	}
	const why = (h: HeldBetter) => h.release.reasons.filter((r) => ['hold', 'rank', 'add', 'subtract'].includes(r.effect));
</script>

{#snippet pick(h: HeldBetter)}
	<button type="button" class="hb-replace" class:warn={confirmId === h.release.id} disabled={busyId !== 0} onclick={() => replace(h)} data-testid="held-replace">{confirmId === h.release.id ? t('mediafiles.releaseSheet.pickAnyway') : t('mediafiles.heldBetter.replace')}</button>
{/snippet}

{#snippet foot()}
	<div class="hb-foot">
		<button type="button" class="hb-cancel" onclick={() => (open = false)}>{t('mediafiles.dialogs.cancel')}</button>
		{#if only}{@render pick(only)}{/if}
	</div>
{/snippet}

<Sheet bind:open title={t('mediafiles.heldBetter.title')} description={name} size="md" footer={foot}>
	<div class="hb" data-testid="held-sheet">
		{#each held as h (h.release.id)}
			{@const r = h.release}
			<section class="hb-one" data-testid="held-row">
				{#if h.episode || (h.version && h.version !== 'Main')}<h3>{[h.episode, h.version !== 'Main' ? h.version : ''].filter(Boolean).join(' · ')}</h3>{/if}
				<p class="hb-name" dir="ltr">{r.name}</p>
				<p class="hb-tags"><ReleaseTags release={r} /></p>
				<table>
					<thead><tr><td></td><th scope="col">{t('mediafiles.heldBetter.current')}</th><th scope="col">{t('mediafiles.filter.better')}</th></tr></thead>
					<tbody>
						{#each [
							{ label: t('mediafiles.heldBetter.step'), was: distinct(h.files.map((f) => (f.step ? stepLabel(f.step) : ''))), now: r.step ? stepLabel(r.step) : '' },
							...facts.map((k) => ({ label: t(`mediafiles.heldBetter.fact.${k}`), was: factOfFiles(h.files, k), now: factOf(r.read, k) })),
							{ label: t('mediafiles.col.size'), was: bytes(h.files.reduce((n, f) => n + f.size, 0)), now: bytes(r.size) },
							{ label: t('mediafiles.heldBetter.points'), was: distinct(h.files.map((f) => String(f.points))), now: String(r.points) }
						].filter((x) => x.was || x.now) as row (row.label)}
							<tr class:changed={row.was !== row.now}><th scope="row">{row.label}</th><td>{row.was || '—'}</td><td>{row.now || '—'}</td></tr>
						{/each}
					</tbody>
				</table>
				{#if why(h).length}
					<h4>{t('mediafiles.heldBetter.why')}</h4>
					<ul class="hb-why">{#each why(h) as w, i (i)}<li class={w.effect}>{serverWords(w.text)}</li>{/each}</ul>
				{/if}
				{#if confirmId === r.id}
					<div class="hb-warn" role="alert">
						{#each forced as w, i (i)}<p>{serverWords(w.text)}</p>{/each}
						<p>{t('mediafiles.releaseSheet.anywayWarn')}</p>
					</div>
				{/if}
				{#if !only}<div class="hb-foot">{@render pick(h)}</div>{/if}
			</section>
		{/each}
	</div>
</Sheet>

<style>
	.hb { display: grid; gap: 22px; }
	.hb-one { display: grid; gap: 10px; min-width: 0; }
	h3, h4, p { margin: 0; }
	h3 { font: 700 15px/1.3 var(--font-ui); }
	h4 { font: 700 13px/1.3 var(--font-ui); }
	.hb-name { font: 600 13px/1.4 var(--font-ui); color: var(--text-muted); overflow-wrap: anywhere; text-align: start; }
	.hb-tags { display: flex; flex-wrap: wrap; gap: 5px; }
	table { width: 100%; table-layout: fixed; border-collapse: collapse; font: 500 13px/1.35 var(--font-ui); }
	th, td { padding: 8px 8px 8px 0; text-align: start; vertical-align: top; overflow-wrap: anywhere; border-bottom: 1px solid color-mix(in srgb, var(--text) 10%, transparent); }
	th[scope='row'], thead td { width: 28%; color: var(--text-muted); font-weight: 600; }
	thead th { font-weight: 700; }
	tr.changed td:last-child { color: var(--ok-text); font-weight: 700; }
	.hb-why { display: grid; gap: 4px; margin: 0; padding: 0; list-style: none; color: var(--text-muted); font: 500 12.5px/1.35 var(--font-ui); }
	.hb-why .hold, .hb-warn { color: var(--wait-text); }
	.hb-warn { font: 600 12.5px/1.35 var(--font-ui); }
	.hb-foot { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; }
	.hb-cancel, .hb-replace { height: 40px; padding: 0 18px; border: 0; border-radius: var(--r-btn); font: 600 14px/1 var(--font-ui); cursor: pointer; }
	.hb-cancel { background: color-mix(in srgb, var(--text) 10%, transparent); color: var(--text); }
	.hb-replace { background: var(--text); color: var(--bg); }
	.hb-replace.warn { background: var(--wait); color: #111; }
	.hb-replace:disabled { opacity: var(--disabled-opacity); cursor: not-allowed; }
</style>
