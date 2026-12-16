<script lang="ts">
	// Setup was skipped after the account step: a button beside Search on Home reopens the wizard at its first unfinished
	// step. Phones get an icon that opens a small panel with the parts, Continue and Hide (hidden until the server restarts).
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { to } from '#lib/core/paths.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import Popover from '#lib/ui/Popover.svelte';

	/** What is set up and what is not; empty until Home has read it. */
	let { steps = [] }: { steps?: { label: string; href: string; done: boolean }[] } = $props();

	function hide() {
		void session.hideSetupCard().catch(() => {});
	}
</script>

{#if session.s.setupSkipped && session.s.role === 'owner'}
	<span class="wide" data-testid="finish-setup">
		<Button variant="secondary" icon="sliders" href={to('/welcome?first=1')}>{t('welcome.finishSetup')}</Button>
		<span class="new" aria-hidden="true"></span>
	</span>
	<span class="phone" data-testid="finish-setup-phone">
		<Popover label={t('welcome.finishSetup')} align="end" width={252}>
			{#snippet trigger()}<Icon name="sliders" size={20} /><span class="new" aria-hidden="true"></span>{/snippet}
			{#snippet children()}
				<div class="body">
					<div class="head">
						<span class="tt">{t('welcome.finishSetup')}</span>
						<button class="x" type="button" aria-label={t('welcome.finishSetupHide')} onclick={hide} data-testid="finish-setup-hide"><Icon name="x" size={16} /></button>
					</div>
					{#if steps.length}
						<ul class="steps" data-testid="finish-setup-steps">
							{#each steps as s (s.href)}
								<li>
									<a class:done={s.done} href={to(s.href)}>
										<span class="mark" aria-hidden="true">{#if s.done}<Icon name="check" size={12} stroke={2.6} />{/if}</span>{s.label}<span class="sr-only">{s.done ? t('home.done') : t('home.toDo')}</span>
									</a>
								</li>
							{/each}
						</ul>
					{/if}
					<span class="go" data-testid="finish-setup-go"><Button variant="primary" full href={to('/welcome?first=1')}>{t('welcome.continue')}</Button></span>
				</div>
			{/snippet}
		</Popover>
	</span>
{/if}

<style>
	.wide { position: relative; display: inline-flex; }
	.phone { display: none; }
	.new { position: absolute; top: 0; inset-inline-end: 0; width: 10px; height: 10px; border-radius: 50%; background: var(--wait); box-shadow: 0 0 0 2px var(--bg); pointer-events: none; }
	.phone :global(.trigger) { position: relative; width: 44px; height: 44px; justify-content: center; border-radius: 50%; background: var(--surface-2); color: var(--text); }
	.body { display: grid; gap: 8px; padding: 8px 10px 10px; }
	.head { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
	.tt { font: 600 15px/1.3 var(--font-ui); }
	.x { display: grid; place-items: center; width: 44px; height: 44px; margin: -10px -12px -10px 0; padding: 0; border: 0; border-radius: 50%; background: none; color: var(--text-muted); cursor: pointer; }
	.steps { display: grid; margin: 0; padding: 0; list-style: none; }
	.steps a { display: flex; align-items: center; gap: 10px; min-height: 40px; border-radius: var(--r-btn); color: var(--text); font: var(--t-subhead); font-weight: 600; text-decoration: none; }
	.steps a.done { color: var(--text-muted); font-weight: 500; }
	.steps a:focus-visible, .x:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.mark { flex: none; display: grid; place-items: center; width: 18px; height: 18px; border-radius: 50%; box-shadow: inset 0 0 0 1.5px var(--line-strong); }
	.done .mark { background: var(--ok); color: var(--on-art); box-shadow: none; }
	.go { display: grid; }
	.go :global(a) { justify-content: center; }
	@container home (max-width: 760px) {
		.wide { display: none; }
		.phone { display: inline-flex; }
	}
	@media (forced-colors: active) { .mark, .new { border: 1px solid CanvasText; } }
</style>
