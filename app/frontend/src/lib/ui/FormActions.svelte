<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Button from './Button.svelte';
	import type { Snippet } from 'svelte';

	// The one button row for every edit panel and side panel: extra actions (Test, Remove) on the left, Cancel then the primary button on the right. Without a save label it is just the right-aligned row for the given buttons.
	let {
		save,
		form,
		disabled = false,
		busy = false,
		danger = false,
		saveTestid,
		oncancel,
		cancelLabel,
		start,
		primary,
		children
	}: {
		/** The primary button's words; it submits the surrounding form (or `form`). */
		save?: string;
		form?: string;
		disabled?: boolean;
		busy?: boolean;
		/** The primary action removes or undoes something. */
		danger?: boolean;
		saveTestid?: string;
		oncancel?: () => void;
		cancelLabel?: string;
		/** Extra actions shown on the left. */
		start?: Snippet;
		/** A primary button that does not submit (it goes last, where `save` would). */
		primary?: Snippet;
		/** More buttons placed just before Cancel. */
		children?: Snippet;
	} = $props();
</script>

<div class="ui-actions">
	{#if start}<div class="start">{@render start()}</div>{/if}
	<div class="end">
		{@render children?.()}
		{#if oncancel}<Button variant="secondary" type="button" onclick={oncancel}>{cancelLabel ?? t('ui.confirm.cancel')}</Button>{/if}
		{#if save}<Button variant={danger ? 'destructive' : 'primary'} type="submit" {form} disabled={disabled || busy} {busy} data-testid={saveTestid}>{save}</Button>{/if}
		{@render primary?.()}
	</div>
</div>

<style>
	.ui-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; margin-top: var(--s-5, 20px); }
	.start { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; min-width: 0; }
	.end { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 8px; margin-inline-start: auto; }
	/* Inside a sheet's footer the footer already spaces it. */
	:global(.ui-sheet footer) .ui-actions, :global(dialog footer) .ui-actions { margin-top: 0; width: 100%; }
	/* Phones: the buttons share the row, primary last. */
	@media (max-width: 600px) { .end { width: 100%; } .end > :global(.ui-btn) { flex: 1 1 auto; } }
</style>
