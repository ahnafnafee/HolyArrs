<!-- On a title page: when a clean-up rule picked the title, the day it leaves; for owners and admins also the Keep switch, which no rule ever passes. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api, message } from '#lib/core/api.ts';
	import { date } from '#lib/core/format.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';

	let { titleId }: { titleId: number } = $props();

	let info = $state<{ keep: boolean; leaves_at: string | null } | null>(null);
	let busy = $state(false);
	const canKeep = $derived(session.can('users'));

	$effect(() => {
		const id = titleId;
		let live = true;
		info = null;
		void api.get<{ keep: boolean; leaves_at: string | null }>(`/titles/${id}/keep`).then((r) => live && (info = r), () => {});
		return () => (live = false);
	});

	async function flip(keep: boolean) {
		busy = true;
		try {
			await api.put(`/titles/${titleId}/keep`, { keep });
			info = { keep, leaves_at: keep ? null : (info?.leaves_at ?? null) };
			toasts.push(t(keep ? 'mediafiles.cleanup.kept' : 'mediafiles.cleanup.unkept'), 'ok');
		} catch (e) {
			toasts.push(t('mediafiles.cleanup.saveFailed'), 'fail', { body: message(e) });
		} finally {
			busy = false;
		}
	}
</script>

{#if info && (info.leaves_at || canKeep)}
	<div class="leaving" data-testid="title-leaving">
		{#if info.leaves_at}
			<span class="badge"><Icon name="clock" size={16} /> {t('mediafiles.cleanup.leavesOn', { date: date(info.leaves_at) })}</span>
			{#if !canKeep}<span class="muted xs">{t('mediafiles.cleanup.watchBefore')}</span>{/if}
		{/if}
		{#if canKeep}
			<label class="keep"><input type="checkbox" checked={info.keep} disabled={busy} onchange={(e) => flip(e.currentTarget.checked)} data-testid="title-keep" /> {t('mediafiles.cleanup.keepLabel')}</label>
		{/if}
	</div>
{/if}

<style>
	.leaving { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 16px; margin: 8px 0; min-width: 0; }
	.badge { display: inline-flex; align-items: center; gap: 6px; padding: 4px 10px; border-radius: var(--r-pill); background: color-mix(in srgb, var(--accent) 14%, transparent); color: var(--accent-text); font: 600 13px/1.2 var(--font-ui); }
	.keep { display: inline-flex; align-items: center; gap: 8px; min-height: 44px; cursor: pointer; }
	.keep input { width: 20px; height: 20px; margin: 0; accent-color: var(--accent); }
</style>
