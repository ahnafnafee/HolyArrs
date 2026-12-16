<script lang="ts">
	// Settings home: the same "Finish setup" as the card, folded into one line at the end of the search row.
	// The X hides it until the server restarts.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { to } from '#lib/core/paths.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import { fade } from 'svelte/transition';

	function hide() {
		void session.hideSetupCard().catch(() => {});
	}
</script>

{#if session.s.setupSkipped && session.s.role === 'owner'}
	<div class="fsp" out:fade={{ duration: 180 }} data-testid="finish-setup-pill">
		<a class="go" href={to('/welcome?first=1')} data-testid="finish-setup">
			<span class="ic" aria-hidden="true"><Icon name="sliders" size={15} /></span>
			<span class="tt">{t('welcome.finishSetup')}</span>
		</a>
		<button class="x" type="button" aria-label={t('welcome.finishSetupHide')} title={t('welcome.finishSetupHide')} onclick={hide} data-testid="finish-setup-hide">
			<Icon name="x" size={13} />
		</button>
	</div>
{/if}

<style>
	.fsp {
		flex: none; display: flex; align-items: center; height: 44px; border-radius: var(--r-pill);
		/* Same glass face as the Settings cards, with a faint accent edge. */
		background: var(--surface-1);
		box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.18), 0 0 0 1px color-mix(in srgb, var(--accent) 30%, transparent), 0 8px 20px -14px rgb(0 0 0 / 0.45);
		transition: box-shadow 0.2s var(--ease-out);
	}
	.go { display: flex; align-items: center; gap: 8px; height: 100%; padding-inline: 16px 6px; color: var(--text); text-decoration: none; border-radius: var(--r-pill); white-space: nowrap; outline: none; -webkit-tap-highlight-color: transparent; }
	.go:focus-visible, .x:focus-visible { box-shadow: var(--focus-ring); }
	.ic { display: grid; color: var(--accent-text); }
	.tt { font: 600 14px/1 var(--font-ui); letter-spacing: -0.006em; }
	.x { display: grid; place-items: center; width: 32px; height: 32px; margin-inline-end: 6px; padding: 0; border: 0; border-radius: 50%; background: none; color: var(--text-muted); cursor: pointer; outline: none; -webkit-tap-highlight-color: transparent; }
	@media (hover: hover) and (pointer: fine) {
		.fsp:has(.go:hover) { box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.18), 0 0 0 1px color-mix(in srgb, var(--accent) 55%, transparent), 0 10px 22px -14px color-mix(in srgb, var(--accent) 55%, transparent); }
		.x:hover { color: var(--text); background: color-mix(in srgb, var(--accent) 12%, transparent); }
	}
	@media (forced-colors: active) { .fsp { border: 1px solid CanvasText; } }
</style>
