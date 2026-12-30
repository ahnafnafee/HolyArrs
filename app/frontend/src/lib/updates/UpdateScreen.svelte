<!-- The screen while HolyArrs updates or goes back: the Orbit, the real steps, and how it ended when it did not work. When it worked, the page reloads on the new version. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import OrbitMark from '#lib/ui/OrbitMark.svelte';
	import ProgressBar from '#lib/ui/ProgressBar.svelte';
	import { canHide, flow, hide, retry, wayOut } from './flow.svelte.ts';
	import { stepList, type StepId } from './steps.ts';
	import { plainVersion } from './update-notice.ts';

	const SLOW_MS = 90_000;
	let dialog = $state<HTMLDialogElement>();
	let head = $state<HTMLElement>();
	let now = $state(Date.now());

	const r = $derived(flow.run);
	const open = $derived(!!r && !r.hidden);
	const list = $derived(r && !r.guest ? stepList(r.step, r.seen, r.back) : []);
	const pct = $derived(r && r.size > 0 ? Math.min(99, Math.floor((r.got / r.size) * 100)) : null);
	// Away for long, and not because it gets the data ready (that says so itself).
	const slow = $derived(!!r?.awayAt && r.away !== 'updating' && now - r.awayAt > SLOW_MS);
	const title = $derived.by(() => {
		if (!r) return '';
		if (r.end) return t(r.back ? 'updates.inApp.goBackFailed' : 'updates.inApp.updateFailed');
		const version = plainVersion(r.to);
		return version ? t(r.back ? 'updates.flow.goingBack' : 'updates.flow.updating', { version }) : t('updates.flow.someone');
	});

	function says(id: StepId): string {
		const version = plainVersion(r?.to ?? '');
		switch (id) {
			case 'downloading': return t('updates.inApp.downloading', { version });
			case 'checking': return t('updates.inApp.checking', { version });
			case 'waiting': return t('updates.inApp.waiting', { what: serverWords(r?.what ?? '') });
			case 'copying': return t(r?.back ? 'updates.inApp.goingBack' : 'updates.inApp.copying');
			case 'restarting': return t('updates.inApp.restarting');
			case 'data': return t('updates.flow.data');
		}
	}

	$effect(() => {
		if (!dialog) return;
		if (open && !dialog.open) {
			dialog.showModal();
			head?.focus();
		} else if (!open && dialog.open) dialog.close();
	});
	$effect(() => {
		if (!open) return;
		const id = setInterval(() => (now = Date.now()), 5000);
		return () => clearInterval(id);
	});
	// Escape closes it only when the Close button is there too.
	function cancel(e: Event) {
		e.preventDefault();
		hide();
	}
	// A browser lets Escape or Back through the second time; the screen then follows it, or opens again.
	function closed() {
		if (!open || dialog?.open) return;
		if (r && canHide(r)) hide();
		else dialog?.showModal();
	}
</script>

<dialog bind:this={dialog} class="upd" aria-labelledby="upd-t" oncancel={cancel} onclose={closed} data-testid="update-screen">
	{#if r}
		<div class="in" class:ended={!!r.end}>
			<div class="orbit"><OrbitMark still={!!r.end} /></div>
			<h2 id="upd-t" tabindex="-1" bind:this={head}>{title}</h2>
			{#if r.end}
				<p class="why" role="alert" data-testid="update-end">{r.end}</p>
				<p class="mu">{t('health.sx.youHave', { version: plainVersion(r.from) })}</p>
			{:else}
				{#if list.length}
					<ol data-testid="update-steps">
						{#each list as s (s.id)}
							<li class={s.is} aria-current={s.is === 'now' ? 'step' : undefined} data-step={s.id}>
								<i aria-hidden="true">{#if s.is === 'done'}<Icon name="check" size={13} />{/if}</i>
								<div>
									<span>{says(s.id)}</span>
									{#if s.id === 'downloading' && s.is === 'now' && pct !== null}<ProgressBar value={pct} label={says('downloading')} showValue size="sm" />{/if}
								</div>
							</li>
						{/each}
					</ol>
				{:else}
					<p class="mu">{t(r.step === 'data' ? 'updates.flow.data' : 'updates.inApp.restarting')}</p>
				{/if}
				{#if r.why}<p class="mu" data-testid="update-why">{r.why}</p>{:else if slow}<p class="mu">{t('ui.pageLoader.stillWorkingTheServer')}</p>{:else if canHide(r)}<p class="mu">{t('updates.flow.leave')}</p>{/if}
			{/if}
			<p class="sr" aria-live="polite">{r.end || !open ? '' : says(r.step)}</p>
			{#if slow && r.away !== 'failed' && r.away !== 'starting'}
				<!-- Reloading also brings up a proxy's own sign-in, which this page can't show. -->
				<div class="acts"><Button variant="secondary" onclick={() => void wayOut()} data-testid="update-reload">{t('ui.pageLoader.tryAgain')}</Button></div>
			{:else if canHide(r)}
				<div class="acts">
					<Button variant="secondary" onclick={hide} data-testid="update-close">{t('ui.sheet.close')}</Button>
					{#if r.end && !r.back}<Button variant="primary" onclick={() => void retry()} data-testid="update-retry">{t('ui.pageLoader.tryAgain')}</Button>{/if}
				</div>
			{/if}
		</div>
	{/if}
</dialog>

<style>
	.upd { width: 100vw; height: 100dvh; max-width: none; max-height: none; margin: 0; padding: 0; border: 0; background: var(--bg); color: var(--text); overflow: auto; }
	.upd[open] { display: grid; place-items: center; animation: in var(--dur) var(--ease-out) both; }
	.in { box-sizing: border-box; width: min(420px, 100%); min-height: 440px; /* one height, so nothing jumps between steps */ padding: 32px 24px calc(32px + env(safe-area-inset-bottom)); display: flex; flex-direction: column; align-items: center; gap: 14px; text-align: center; }
	/* As big as the loading screen the page opens with, so the reload looks like one screen. */
	.orbit { width: 104px; height: 104px; display: grid; place-items: center; margin-bottom: 8px; }
	.orbit > :global(.ow) { scale: 1.625; }
	h2 { margin: 0; font: var(--t-title3); letter-spacing: var(--t-title3-track); outline: none; overflow-wrap: anywhere; }
	p { margin: 0; font: var(--t-callout); overflow-wrap: anywhere; }
	.mu { color: var(--text-muted); }
	ol { list-style: none; margin: 6px 0; padding: 0; width: min(300px, 100%); display: flex; flex-direction: column; gap: 12px; text-align: start; }
	li { display: flex; gap: 12px; font: var(--t-callout); color: var(--text-muted); }
	li > div { flex: 1; min-width: 0; display: grid; gap: 8px; overflow-wrap: anywhere; }
	li.now { color: var(--text); }
	li > i { flex: none; box-sizing: border-box; width: 20px; height: 20px; display: grid; place-items: center; border-radius: 50%; border: 1.5px solid color-mix(in srgb, var(--text) 22%, transparent); }
	li.now > i { border-color: var(--text); }
	li.now > i::after { content: ''; width: 8px; height: 8px; border-radius: 50%; background: var(--text); }
	li.done > i { border: 0; background: color-mix(in srgb, var(--ok) 18%, transparent); color: var(--ok-text); }
	.acts { display: flex; flex-wrap: wrap; justify-content: center; gap: 8px; margin-top: 8px; }
	@media (pointer: coarse), (max-width: 600px) { .acts :global(.ui-btn) { min-height: 44px; } }
	.sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
	@keyframes in { from { opacity: 0; } }
	@media (prefers-reduced-motion: reduce) { .upd[open] { animation: none; } }
</style>
