<script lang="ts">
	// "Search names" of one season: other names releases give it, each with the
	// number the season starts at when an arc runs on from the season before.
	import { tick } from 'svelte';
	import Button from '#lib/ui/Button.svelte';
	import { api, ApiError, message } from '#lib/core/api.ts';
	import type { SeasonName } from '#lib/core/types.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';

	let { titleId, season, names, onsaved }: { titleId: number; season: number; names: SeasonName[]; onsaved?: () => Promise<void> | void } = $props();

	const id = $props.id();
	let root: HTMLElement | undefined = $state();
	let editing = $state(false);
	let busy = $state(false);
	let error = $state('');
	let values = $state<{ name: string; first?: number | null }[]>([]);

	const said = $derived(names.map((n) => (n.first ? t('shows.tools.nameFrom', { name: n.name, n: n.first }) : n.name)).join(' · '));

	// The button pressed is gone once the form opens or closes.
	const focus = (what: string) => void tick().then(() => root?.querySelector<HTMLElement>(what)?.focus());

	function start() {
		values = [0, 1, 2].map((i) => ({ name: names[i]?.name ?? '', first: names[i]?.first }));
		error = '';
		editing = true;
		focus('input');
	}

	function stop() {
		editing = false;
		focus('.sn-head button');
	}

	function keys(e: KeyboardEvent) {
		if (e.key !== 'Escape' || e.isComposing) return;
		e.preventDefault(); // the season's sheet stays open
		e.stopPropagation();
		if (!busy) stop();
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		busy = true;
		try {
			await api.put(`/titles/${titleId}/seasons/${season}`, { other_names: values.filter((v) => v.name.trim()).map((v) => ({ name: v.name.trim(), first: v.first || undefined })) });
			await onsaved?.();
			stop();
		} catch (err) {
			error = err instanceof ApiError && err.status === 400 ? t('shows.tools.namesBad') : message(err);
			focus('input');
		} finally {
			busy = false;
		}
	}
</script>

<div class="sn" bind:this={root} data-testid="season-names">
	<div class="sn-head">
		<span class="sn-text"><b>{t('mediafiles.searchWords.label')}</b>{#if names.length && !editing}<small dir="auto">{said}</small>{/if}</span>
		{#if !editing}<Button size="sm" onclick={start}>{t('mediafiles.ownTitle.change')}</Button>{/if}
	</div>
	{#if editing}
		<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
		<form onsubmit={save} onkeydown={keys}>
			<div class="sn-grid">
				<span></span><span class="hint" aria-hidden="true">{t('shows.tools.namesFirst')}</span>
				{#each values, i (i)}
					<input class="input" bind:value={values[i].name} required={!!values[i].first} minlength="3" maxlength="120" autocomplete="off" dir="auto" aria-label="{t('mediafiles.searchWords.label')} {i + 1}" aria-describedby="{id}-hint{error ? ` ${id}-error` : ''}" />
					<input class="input" type="number" inputmode="numeric" min="1" max="999" placeholder="1" bind:value={values[i].first} aria-label="{t('shows.tools.namesFirst')} {i + 1}" aria-describedby="{id}-hint" />
				{/each}
			</div>
			<span class="hint" id="{id}-hint">{t('shows.tools.namesHint')}</span>
			{#if error}<p class="form-error" id="{id}-error" role="alert">{error}</p>{/if}
			<div class="sn-actions">
				<Button variant="plain" onclick={stop} disabled={busy}>{t('mediafiles.dialogs.cancel')}</Button>
				<Button variant="primary" type="submit" {busy}>{t('mediafiles.dialogs.save')}</Button>
			</div>
		</form>
	{/if}
</div>

<style>
	.sn { display: grid; gap: 12px; padding: 12px 14px; border-radius: var(--r-card); background: var(--surface-2); }
	.sn-head { display: flex; align-items: center; justify-content: space-between; gap: 14px; }
	.sn-head :global(.ui-btn.secondary) { background: var(--surface-3); }
	.sn-text { display: grid; gap: 3px; min-width: 0; }
	.sn-text b { font: 600 13.5px/1.35 var(--font-ui); }
	.sn-text small { color: var(--text-muted); font: 500 12.5px/1.35 var(--font-ui); overflow-wrap: anywhere; }
	form { display: flex; flex-direction: column; gap: 8px; }
	.sn-grid { display: grid; grid-template-columns: minmax(0, 1fr) minmax(96px, max-content); gap: 8px; align-items: end; }
	.sn-grid .input { width: 100%; min-width: 0; }
	.sn-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; margin-top: 4px; }
</style>
